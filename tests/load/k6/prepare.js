// Before a load test: stock of every active item = STOCK (default 100000), payment
// flags off. Florist and admin passwords come from the environment (run.sh reads .env).
//
//   tests/load/run.sh prepare
import { check } from 'k6';
import { call } from './lib-api.js';

export const options = { vus: 1, iterations: 1, thresholds: { checks: ['rate==1'] } };

const STOCK = Number(__ENV.STOCK || 100000);

export default function () {
  const flags = call('PUT', '/payment/flags', 'admin', { payment_fail: false, payment_slow: false }, 'flags');
  check(flags, { 'flags off': (r) => r && r.status === 200 });

  const items = call('GET', '/catalog/admin/items', 'admin', null, 'admin_list');
  check(items, { 'items listed': (r) => r && r.status === 200 });
  if (!items || items.status !== 200) return;
  for (const it of items.json().filter((x) => x.is_active)) {
    const res = call('PUT', `/catalog/items/${it.id}/stock`, 'florist', { stock: STOCK }, 'set_stock');
    check(res, { 'stock set': (r) => r && r.status === 200 });
  }
}
