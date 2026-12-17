// LT-12 Replicas: the same load on every step of tests/load/scale.sh, where every
// service runs 1, 5, 10, 30 … copies (docker compose --scale). Answers the defence
// question "start it N times and see whether it breaks": each step must keep the
// SLO thresholds, and the business invariants are checked after it.
//
//   -e SCALE=3      load: the target model (section 8 of the plan) × SCALE
//   -e HOLD=3m      how long to hold it after a 30 s ramp
import { browse, checkout, myOrders, florist, admin, modelScenarios, THRESHOLDS } from './lib-scenarios.js';

export { browse, checkout, myOrders, florist, admin };

const scale = Number(__ENV.SCALE || 3);

export const options = {
  scenarios: modelScenarios([
    { duration: '30s', scale },
    { duration: __ENV.HOLD || '3m', scale },
  ]),
  thresholds: THRESHOLDS,
};
