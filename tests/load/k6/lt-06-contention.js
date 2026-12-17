// LT-06 Contention for stock: 300 buyers order 1 ranunculus at the same moment while
// only 100 are in stock. Exactly 100 must be paid, exactly 200 refused with 409, and
// the stock must end at 0 with nothing reserved (never below zero).
//
// setup() sets the stock to 100 and logs in all 300 buyers first, so that the orders
// start together instead of waiting for bcrypt.
import { check, fail, sleep } from 'k6';
import exec from 'k6/execution';
import { call, login, placeAndPay, shopDate } from './lib-api.js';
import { counters } from './lib-scenarios.js';
import { USERS, PASSWORD, RANUNCULUS, RECIPIENT, userEmail } from './lib-config.js';

const BUYERS = Math.min(300, USERS);
const STOCK = Number(__ENV.STOCK || 100);

export const options = {
  setupTimeout: '10m',
  scenarios: {
    rush: { executor: 'per-vu-iterations', vus: BUYERS, iterations: 1, maxDuration: '3m' },
  },
  thresholds: {
    orders_paid: [`count==${STOCK}`],
    orders_out_of_stock: [`count==${BUYERS - STOCK}`],
    'checks{stockcheck:yes}': ['rate==1'],
  },
};

export function setup() {
  const res = call('PUT', `/catalog/items/${RANUNCULUS}/stock`, 'florist', { stock: STOCK }, 'set_stock');
  if (!res || res.status !== 200) fail(`could not set stock: ${res && res.status} ${res && res.body}`);
  const tokens = [];
  for (let n = 1; n <= BUYERS; n++) {
    const t = login(userEmail(n), PASSWORD);
    if (!t) fail(`buyer ${n} cannot log in: run tests/load/run.sh seed`);
    tokens.push(t);
  }
  return { tokens };
}

export default function (data) {
  const me = { token: data.tokens[exec.vu.idInTest - 1] };
  placeAndPay(me, {
    flowers: [{ item_id: RANUNCULUS, qty: 1 }],
    fulfillment: 'pickup',
    recipient_name: RECIPIENT,
    recipient_phone: '+79990000000',
    delivery_date: shopDate(1),
    slot: '16-19',
  }, counters);
}

// The stock is written off when Catalog gets order.paid from RabbitMQ, a moment after
// the payment: wait up to 30 s for the reservations to turn into sold flowers.
export function teardown() {
  let it = null;
  for (let i = 0; i < 30; i++) {
    const list = call('GET', '/catalog/admin/items?type=flower', 'admin', null, 'admin_list');
    it = list && list.status === 200 ? list.json().find((x) => x.id === RANUNCULUS) : null;
    if (it && it.reserved === 0) break;
    sleep(1);
  }
  console.log(`ranunculus after the rush: ${JSON.stringify(it && { stock: it.stock, reserved: it.reserved })}`);
  check(it, {
    'stock: ends at 0': (x) => x && x.stock === 0,
    'stock: nothing reserved': (x) => x && x.reserved === 0,
  }, { stockcheck: 'yes' });
}
