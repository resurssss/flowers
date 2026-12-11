// What each kind of user does (section 8 of the plan). The lt-*.js files only
// choose rates and durations and import these functions.
import { check, sleep } from 'k6';
import exec from 'k6/execution';
import { Counter } from 'k6/metrics';
import { call, randomOrder, placeAndPay } from './lib-api.js';
import { USERS, FLOWERS, RECIPIENT } from './lib-config.js';

export const counters = {
  paid: new Counter('orders_paid'),
  outOfStock: new Counter('orders_out_of_stock'),
};

const pick = (a) => a[Math.floor(Math.random() * a.length)];
const think = (min, max) => sleep(min + Math.random() * (max - min));

// Each VU acts as one seeded buyer for the whole test.
export function buyerOfVU() {
  return ((exec.vu.idInTest - 1) % USERS) + 1;
}

// One iteration = one visit. The pause between visits is set by the arrival rate
// (open model), so browse and myOrders do not sleep.

// Guest browsing the shop window: anonymous, cached by Catalog in Redis.
export function browse() {
  const r = Math.random();
  let res;
  if (r < 0.5) res = call('GET', '/catalog/items', null, null, 'catalog_list');
  else if (r < 0.8) res = call('GET', `/catalog/items?type=${pick(['flower', 'wrapping', 'ribbon', 'addon'])}`, null, null, 'catalog_list');
  else res = call('GET', `/catalog/items/${pick(FLOWERS)}`, null, null, 'catalog_item');
  check(res, { 'catalog 200': (x) => x.status === 200 });
}

// Buyer: slots, promo check, order, SBP payment, order card.
export function checkout() {
  const me = buyerOfVU();
  const body = randomOrder();
  const slots = call('GET', `/orders/slots?date=${body.delivery_date}`, me, null, 'slots');
  check(slots, { 'slots 200': (x) => x && x.status === 200 });
  if (body.promo_code) {
    const p = call('POST', '/orders/promo/check', me, { code: body.promo_code }, 'promo_check');
    check(p, { 'promo 200': (x) => x && x.status === 200 });
  }
  const placed = placeAndPay(me, body, counters);
  if (placed && placed.order) {
    const o = call('GET', `/orders/${placed.order.id}`, me, null, 'order_get');
    check(o, { 'order card 200': (x) => x && x.status === 200 });
  }
  think(1, 3);
}

// Buyer looking at "My orders".
export function myOrders() {
  const me = buyerOfVU();
  const list = call('GET', '/orders?limit=20', me, null, 'orders_list');
  check(list, { 'orders 200': (x) => x && x.status === 200 });
  if (list && list.status === 200 && Math.random() < 0.5) {
    const orders = list.json();
    if (orders.length > 0) {
      const o = call('GET', `/orders/${orders[0].id}`, me, null, 'order_get');
      check(o, { 'order card 200': (x) => x && x.status === 200 });
    }
  }
}

const NEXT = ['paid', 'assembling', 'assembled', 'handed_over'];

// Florist: moves k6 orders one step (orders of sseprobe are left alone).
export function florist() {
  const status = pick(NEXT);
  const list = call('GET', `/orders?status=${status}&limit=20`, 'florist', null, 'orders_list_staff');
  if (list && list.status === 200) {
    const mine = list.json().filter((o) => o.recipient_name === RECIPIENT);
    if (mine.length > 0) {
      const res = call('POST', `/orders/${pick(mine).id}/advance`, 'florist', null, 'advance');
      // 409: another florist VU moved it first, or it reached the end
      check(res, { 'advance 200/409': (x) => x && (x.status === 200 || x.status === 409) });
    }
  }
  sleep(1);
}

// Admin changes a price back and forth: drops the Catalog cache under load.
export function admin() {
  const list = call('GET', '/catalog/admin/items?type=flower', 'admin', null, 'admin_list');
  if (!list || list.status !== 200) return;
  const it = pick(list.json());
  const price = it.price % 200 === 0 ? it.price + 100 : it.price - 100;
  const res = call('PUT', `/catalog/items/${it.id}`, 'admin',
    { type: it.type, name: it.name, description: it.description, price, attributes: it.attributes }, 'admin_update');
  check(res, { 'admin update 200': (x) => x && x.status === 200 });
}

// Thresholds of NFR 3 and section 8 of the plan.
export const THRESHOLDS = {
  'http_req_duration{name:catalog_list}': ['p(95)<100'],
  'http_req_duration{name:catalog_item}': ['p(95)<100'],
  'http_req_duration{name:order_create}': ['p(95)<2000'],
  'http_req_duration{name:pay_confirm}': ['p(95)<500'],
  'http_req_duration{name:orders_list}': ['p(95)<300'],
  'http_req_duration{name:order_get}': ['p(95)<300'],
  http_req_failed: ['rate<0.005'],
  checks: ['rate>0.99'],
};

export function toSeconds(d) {
  let total = 0;
  for (const [, n, u] of String(d).matchAll(/(\d+)(h|m|s)/g)) total += Number(n) * { h: 3600, m: 60, s: 1 }[u];
  return total;
}

// The five scenarios of the target load model (section 8 of the plan).
// stages: [{ duration: '2m', scale: 1 }, ...] — every arrival rate moves linearly
// to (target rate × scale) over the stage. Rates are per minute for fine steps.
export function modelScenarios(stages, startScale = 0.2) {
  const total = `${stages.reduce((s, st) => s + toSeconds(st.duration), 0)}s`;
  const peak = Math.max(startScale, ...stages.map((st) => st.scale));
  const arrival = (perMinute, secondsPerIteration, exec) => ({
    executor: 'ramping-arrival-rate',
    exec,
    timeUnit: '1m',
    startRate: Math.max(1, Math.round(perMinute * startScale)),
    stages: stages.map((st) => ({ duration: st.duration, target: Math.max(1, Math.round(perMinute * st.scale)) })),
    preAllocatedVUs: Math.max(2, Math.ceil((perMinute / 60) * peak * secondsPerIteration)),
    maxVUs: Math.max(10, Math.ceil((perMinute / 60) * peak * secondsPerIteration * 4)),
  });
  return {
    browse: arrival(RATE_PER_MINUTE.browse, 0.5, 'browse'),
    checkout: arrival(RATE_PER_MINUTE.checkout, 5, 'checkout'),
    my_orders: arrival(RATE_PER_MINUTE.myOrders, 0.5, 'myOrders'),
    florist: { executor: 'constant-vus', vus: 1, duration: total, exec: 'florist' },
    admin: { executor: 'constant-arrival-rate', rate: 2, timeUnit: '1m', duration: total, preAllocatedVUs: 1, maxVUs: 2, exec: 'admin' },
  };
}

// Section 8 of the plan: about 48 requests/s at scale 1.
export const RATE_PER_MINUTE = { browse: 30 * 60, checkout: 1 * 60, myOrders: 8 * 60 };
