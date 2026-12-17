// LT-02 Target load: 2 minutes of ramp-up to the model of section 8 (about 48 requests/s,
// 1 order/s), then DURATION (default 15m) at that level. All SLO thresholds apply.
// run.sh starts sseprobe next to it for the SSE latency (200 streams).
import { browse, checkout, myOrders, florist, admin, modelScenarios, THRESHOLDS } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

export const options = {
  scenarios: modelScenarios([
    { duration: '2m', scale: 1 },
    { duration: __ENV.DURATION || '15m', scale: 1 },
  ]),
  thresholds: THRESHOLDS,
};
