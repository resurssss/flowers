// LT-05 Soak: 60% of the target load for DURATION (default 2h). Tokens expire after
// an hour: the scripts log in again on 401. run.sh records docker stats and the
// growth of outbox_events and inbox_events.
import { browse, checkout, myOrders, florist, admin, modelScenarios, THRESHOLDS } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

export const options = {
  scenarios: modelScenarios([
    { duration: '2m', scale: 0.6 },
    { duration: __ENV.DURATION || '2h', scale: 0.6 },
  ]),
  thresholds: THRESHOLDS,
};
