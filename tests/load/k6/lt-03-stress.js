// LT-03 Stress: steps of about +25 requests/s (+0.5 of the model) every 3 minutes,
// from 1× to 5×. Stops by itself when 5xx and refused requests pass 1% for a minute.
// The result is a number: the rate where p95 or errors broke (Grafana, k6 metrics
// in Prometheus), and which service hit its limit first (docker stats, p95 by service).
import { browse, checkout, myOrders, florist, admin, modelScenarios, THRESHOLDS } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

// MAX (default 5) is the last step, STEPSIZE (default 0.5) the size of a step: to find
// where the system degrades, go past ×5, e.g. MAX=20 STEPSIZE=1 STEP=25s.
const MAX = Number(__ENV.MAX || 5);
const STEPSIZE = Number(__ENV.STEPSIZE || 0.5);
const steps = [{ duration: '1m', scale: 1 }];
for (let s = 1; s <= MAX + 0.0001; s += STEPSIZE) {
  steps.push({ duration: '20s', scale: s }, { duration: __ENV.STEP || '2m40s', scale: s });
}

export const options = {
  scenarios: modelScenarios(steps),
  thresholds: Object.assign({}, THRESHOLDS, {
    http_req_failed: [{ threshold: 'rate<0.01', abortOnFail: true, delayAbortEval: '1m' }],
  }),
};
