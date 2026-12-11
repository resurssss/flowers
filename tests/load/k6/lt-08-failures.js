// LT-08 Failures under load: the target load for 20 minutes; run.sh stops Catalog
// from CATALOG_STOP_AT for 60 s and Payment from PAYMENT_STOP_AT for 60 s.
// Every request carries the tag "phase": normal, catalog_down, payment_down, or
// recovery (60 s after a service is back). In "normal" the usual thresholds apply;
// during an outage the expected 503 of checkout must come fast (circuit breaker),
// and "My orders" must keep working.
import exec from 'k6/execution';
import * as base from './lib-scenarios.js';

const C = Number(__ENV.CATALOG_STOP_AT || 300);
const P = Number(__ENV.PAYMENT_STOP_AT || 660);
const OUT = 60;

function phase() {
  const t = exec.instance.currentTestRunDuration / 1000;
  if (t >= C && t < C + OUT) return 'catalog_down';
  if (t >= C + OUT && t < C + OUT + 60) return 'recovery';
  if (t >= P && t < P + OUT) return 'payment_down';
  if (t >= P + OUT && t < P + OUT + 60) return 'recovery';
  return 'normal';
}

const tagged = (fn) => (data) => {
  exec.vu.metrics.tags.phase = phase();
  return fn(data);
};

export const browse = tagged(base.browse);
export const checkout = tagged(base.checkout);
export const myOrders = tagged(base.myOrders);
export const florist = tagged(base.florist);
export const admin = tagged(base.admin);

export const options = {
  scenarios: base.modelScenarios([
    { duration: '2m', scale: 1 },
    { duration: __ENV.DURATION || '18m', scale: 1 },
  ]),
  thresholds: {
    'http_req_failed{phase:normal}': ['rate<0.005'],
    'http_req_duration{name:order_create,phase:normal}': ['p(95)<2000'],
    'http_req_duration{name:orders_list,phase:catalog_down}': ['p(95)<300'],
    'http_req_duration{name:orders_list,phase:payment_down}': ['p(95)<300'],
    'http_req_failed{name:orders_list,phase:catalog_down}': ['rate==0'],
    'http_req_failed{name:orders_list,phase:payment_down}': ['rate==0'],
    // the breaker answers fast once open; only the first calls take up to ~7 s
    'http_req_duration{name:order_create,phase:catalog_down}': ['p(90)<1000'],
    'http_req_duration{name:order_create,phase:payment_down}': ['p(90)<1000'],
  },
};
