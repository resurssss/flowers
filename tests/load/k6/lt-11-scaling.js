// LT-11 Scaling (Kubernetes, MODE=direct past the gateway): one stress step of the
// model (SCALE, default 2.5×) for DURATION (default 10m). run.sh runs it twice: Order
// and Catalog with 1 replica, then with 2, and compares throughput, p95 and errors.
import { browse, checkout, myOrders, florist, admin, modelScenarios, THRESHOLDS } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

const scale = Number(__ENV.SCALE || 2.5);

export const options = {
  scenarios: modelScenarios([
    { duration: '1m', scale },
    { duration: __ENV.DURATION || '10m', scale },
  ]),
  thresholds: THRESHOLDS,
};
