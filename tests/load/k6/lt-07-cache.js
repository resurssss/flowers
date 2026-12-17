// LT-07 Catalog cache: the shop window at the target rate for 15 minutes while the
// admin changes a price every 10 s. run.sh stops Redis at REDIS_STOP_AT seconds and
// starts it at REDIS_START_AT. Every request carries the tag "phase":
//   warm      — Redis up (thresholds of NFR 3 apply);
//   no_redis  — Redis down: no errors allowed, latency only recorded;
//   recovery  — first 60 s after Redis is back (not judged);
//   recovered — Redis up again (thresholds apply).
import exec from 'k6/execution';
import * as base from './lib-scenarios.js';

const STOP = Number(__ENV.REDIS_STOP_AT || 300);
const START = Number(__ENV.REDIS_START_AT || 480);

function phase() {
  const t = exec.instance.currentTestRunDuration / 1000;
  if (t < STOP) return 'warm';
  if (t < START) return 'no_redis';
  if (t < START + 60) return 'recovery';
  return 'recovered';
}

const tagged = (fn) => (data) => {
  exec.vu.metrics.tags.phase = phase();
  return fn(data);
};

export const browse = tagged(base.browse);
export const admin = tagged(base.admin);

export const options = {
  scenarios: {
    browse: { executor: 'constant-arrival-rate', rate: 30, timeUnit: '1s', duration: '15m', preAllocatedVUs: 30, maxVUs: 200, exec: 'browse' },
    admin: { executor: 'constant-arrival-rate', rate: 6, timeUnit: '1m', duration: '15m', preAllocatedVUs: 1, maxVUs: 2, exec: 'admin' },
  },
  thresholds: {
    'http_req_duration{name:catalog_list,phase:warm}': ['p(95)<100'],
    'http_req_duration{name:catalog_list,phase:recovered}': ['p(95)<100'],
    'http_req_failed{phase:no_redis}': ['rate==0'],
    http_req_failed: ['rate<0.005'],
    // recorded for the report, not judged
    'http_req_duration{name:catalog_list,phase:no_redis}': ['p(95)<100000'],
  },
};
