// LT-09 Real gateway limits from one IP (run.sh starts nginx WITHOUT the loadtest profile):
//   API 10 req/s + burst 20, POST /api/orders 2 req/s + burst 5, login 30/min + burst 10.
// Each scenario sends more than the limit for a minute; the share that passes must be
// close to (limit × 60 + burst) / sent, the rest must be 429, and no 5xx.
import http from 'k6/http';
import { check } from 'k6';
import { Rate } from 'k6/metrics';
import { url } from './lib-config.js';
import { token, idemKey } from './lib-api.js';

http.setResponseCallback(http.expectedStatuses({ min: 200, max: 299 }, 400, 401, 429));

const apiPassed = new Rate('api_passed');
const ordersPassed = new Rate('orders_passed');
const loginPassed = new Rate('login_passed');

export const options = {
  scenarios: {
    api: { executor: 'constant-arrival-rate', rate: 30, timeUnit: '1s', duration: '1m', preAllocatedVUs: 20, maxVUs: 60, exec: 'api' },
    orders: { executor: 'constant-arrival-rate', rate: 5, timeUnit: '1s', duration: '1m', preAllocatedVUs: 5, maxVUs: 20, exec: 'orders', startTime: '1m30s' },
    login: { executor: 'constant-arrival-rate', rate: 60, timeUnit: '1m', duration: '1m', preAllocatedVUs: 2, maxVUs: 10, exec: 'loginFlood', startTime: '3m' },
  },
  thresholds: {
    // expected: (10×60+20)/1800 = 0.34; (2×60+5)/300 = 0.42; (30+10)/60 = 0.67; ±10%
    api_passed: ['rate>0.30', 'rate<0.39'],
    orders_passed: ['rate>0.37', 'rate<0.47'],
    login_passed: ['rate>0.60', 'rate<0.74'],
    http_req_failed: ['rate==0'],
  },
};

export function setup() {
  return { t: token(1) }; // one buyer token before the login flood starts
}

export function api() {
  const r = http.get(url('/catalog/items'), { tags: { name: 'flood_api' } });
  apiPassed.add(r.status !== 429);
}

export function orders(data) {
  // an empty order: the service answers 400, only the gateway's reaction matters
  const r = http.post(url('/orders'), '{}', {
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${data.t}`, 'Idempotency-Key': idemKey() },
    tags: { name: 'flood_orders' },
  });
  ordersPassed.add(r.status !== 429);
}

export function loginFlood() {
  const r = http.post(url('/account/login'), JSON.stringify({ email: 'nobody@test.bloomy', password: 'wrong-0' }),
    { headers: { 'Content-Type': 'application/json' }, tags: { name: 'flood_login' } });
  loginPassed.add(r.status !== 429);
  check(r, { 'login 401 or 429': (x) => x.status === 401 || x.status === 429 });
}
