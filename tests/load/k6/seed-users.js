// Creates the buyers of the load tests once: load-0001 … load-NNNN@test.bloomy
// (USERS + 40 for sseprobe). A buyer that can already log in is skipped, so the
// script can be run again. The code comes from the Mailpit API.
//
//   tests/load/run.sh seed
import http from 'k6/http';
import { check, sleep } from 'k6';
import exec from 'k6/execution';
import { url, MAILPIT_URL, USERS, PASSWORD, userEmail, userPhone } from './lib-config.js';
import { login } from './lib-api.js';

const TOTAL = USERS + Number(__ENV.PROBE_USERS || 40);
const VUS = 10;

export const options = {
  scenarios: {
    seed: { executor: 'shared-iterations', vus: VUS, iterations: TOTAL, maxDuration: '30m' },
  },
  thresholds: { checks: ['rate==1'] },
};

const JSON_HEADERS = { 'Content-Type': 'application/json' };

function mailCode(email) {
  for (let i = 0; i < 30; i++) {
    const q = http.get(`${MAILPIT_URL}/api/v1/search?limit=1&query=${encodeURIComponent(`to:"${email}"`)}`, { tags: { name: 'mailpit' } });
    const msgs = q.status === 200 ? q.json('messages') || [] : [];
    if (msgs.length > 0) {
      const m = http.get(`${MAILPIT_URL}/api/v1/message/${msgs[0].ID}`, { tags: { name: 'mailpit' } });
      const found = /\b(\d{6})\b/.exec(m.json('Text') || '');
      if (found) return found[1];
    }
    sleep(0.5);
  }
  return null;
}

export default function () {
  const n = exec.scenario.iterationInTest + 1;
  const email = userEmail(n);
  if (login(email, PASSWORD)) {
    check(true, { 'buyer ready': (x) => x });
    return;
  }
  const reg = http.post(url('/account/register'),
    JSON.stringify({ name: `Нагрузка ${n}`, phone: userPhone(n), email, password: PASSWORD }),
    { headers: JSON_HEADERS, tags: { name: 'register' } });
  if (reg.status !== 202) {
    console.error(`register ${email}: ${reg.status} ${reg.body}`);
    check(false, { 'buyer ready': (x) => x });
    return;
  }
  const code = mailCode(email);
  const conf = code && http.post(url('/account/register/confirm'), JSON.stringify({ email, code }),
    { headers: JSON_HEADERS, tags: { name: 'register_confirm' } });
  check(conf, { 'buyer ready': (r) => r && r.status === 200 });
}
