// LT-01 Smoke: every scenario a few times with 1 VU. Checks that the scripts and
// the stand work before a real load test.
import { browse, checkout, myOrders, florist, admin } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

const once = (exec, iterations, startTime = '0s') => ({ executor: 'per-vu-iterations', vus: 1, iterations, exec, startTime, maxDuration: '2m' });

export const options = {
  scenarios: {
    browse: once('browse', 10),
    checkout: once('checkout', 3),
    my_orders: once('myOrders', 3, '20s'),
    florist: once('florist', 5, '20s'),
    admin: once('admin', 1),
  },
  thresholds: {
    checks: ['rate==1'],
    http_req_failed: ['rate==0'],
  },
};
