// LT-04 Spike "8 March": target load, then ×3 in 30 seconds for 5 minutes, then back.
// SLO thresholds apply to the whole run; the recovery (p95 back to the LT-02 level
// within 60 s after the drop) is read from Grafana for the last stage.
import { browse, checkout, myOrders, florist, admin, modelScenarios, THRESHOLDS } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

export const options = {
  scenarios: modelScenarios([
    { duration: '2m', scale: 1 },
    { duration: '3m', scale: 1 },
    { duration: '30s', scale: 3 },
    { duration: '5m', scale: 3 },
    { duration: '30s', scale: 1 },
    { duration: '3m', scale: 1 },
  ]),
  thresholds: THRESHOLDS,
};
