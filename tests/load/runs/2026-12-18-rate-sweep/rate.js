// The same request at different request rates. RATES / TARGETS / PHASE from env.
import http from 'k6/http';
const rates = (__ENV.RATES || '5,30,150,500').split(',').map(Number);
const targets = { health: 'http://catalog:8081/health', list: 'http://catalog:8080/catalog/items' };
const which = (__ENV.TARGETS || 'health,list').split(',');
const dur = Number(__ENV.SECS || 45);
const scenarios = {}; const thresholds = {}; let t = 0;
for (const w of which) for (const r of rates) {
  const name = `${w}_${r}`;
  scenarios[name] = { executor: 'constant-arrival-rate', rate: r, timeUnit: '1s', duration: `${dur}s`,
    startTime: `${t}s`, preAllocatedVUs: Math.max(5, r / 10), maxVUs: Math.max(20, r), exec: 'hit',
    env: { URL: targets[w] }, tags: { phase: name } };
  thresholds[`http_req_duration{phase:${name}}`] = ['p(95)<100000'];
  thresholds[`http_req_failed{phase:${name}}`] = ['rate<1'];
  t += dur + 5;
}
export const options = { scenarios, thresholds, summaryTrendStats: ['med', 'p(95)', 'avg'] };
export function hit() { http.get(__ENV.URL); }
export function handleSummary(d) {
  const out = {};
  for (const [k, v] of Object.entries(d.metrics)) {
    const m = k.match(/^http_req_duration\{phase:(.+)\}$/);
    if (m) out[m[1]] = { med: +v.values.med.toFixed(3), p95: +v.values['p(95)'].toFixed(3), avg: +v.values.avg.toFixed(3) };
    const f = k.match(/^http_req_failed\{phase:(.+)\}$/);
    if (f) (out[f[1] + '_failed'] = v.values.rate);
  }
  return { [`/out/${__ENV.OUT || 'result'}.json`]: JSON.stringify(out, null, 1) };
}
