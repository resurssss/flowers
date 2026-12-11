// HTTP helpers: login with a per-VU token cache, tagged requests, the order body.
import http from 'k6/http';
import { check } from 'k6';
import { url, PASSWORD, userEmail, FLORIST, ADMIN, FLOWERS, WRAPPINGS, RIBBONS, ADDONS, RECIPIENT } from './lib-config.js';

const JSON_HEADERS = { 'Content-Type': 'application/json' };

// 409 is an answer, not a failure: out_of_stock (counted separately and caught by
// checks) or a florist advancing an order another VU already moved.
http.setResponseCallback(http.expectedStatuses({ min: 200, max: 299 }, 409));

export function login(email, password, tag = 'login') {
  const res = http.post(url('/account/login'), JSON.stringify({ email, password }), { headers: JSON_HEADERS, tags: { name: tag } });
  if (res.status !== 200) return null;
  return res.json('token');
}

// One token per VU and role; a 401 drops it so the next call logs in again
// (tokens live 1 hour, the soak test runs 2).
const tokens = {};
export function token(who) {
  if (!tokens[who]) {
    if (who === 'florist') tokens[who] = login(FLORIST.email, FLORIST.password, 'login_staff');
    else if (who === 'admin') tokens[who] = login(ADMIN.email, ADMIN.password, 'login_staff');
    else tokens[who] = login(userEmail(who), PASSWORD);
  }
  return tokens[who];
}

// who: null (guest), a buyer number, 'florist', 'admin' or {token: '...'}.
export function call(method, path, who, body, name, extraHeaders = {}, extraTags = {}) {
  const headers = Object.assign({}, extraHeaders);
  if (body !== null && body !== undefined) headers['Content-Type'] = 'application/json';
  const t = who && who.token ? who.token : who ? token(who) : null;
  if (who && !t) return null;
  if (t) headers.Authorization = `Bearer ${t}`;
  const payload = body === null || body === undefined ? null : JSON.stringify(body);
  const res = http.request(method, url(path), payload, { headers, tags: Object.assign({ name }, extraTags) });
  if (res.status === 401 && who && !who.token) delete tokens[who];
  return res;
}

// Date in the shop time zone (Europe/Moscow, UTC+3 all year), days from today.
export function shopDate(days) {
  return new Date(Date.now() + 3 * 3600e3 + days * 86400e3).toISOString().slice(0, 10);
}

const pick = (a) => a[Math.floor(Math.random() * a.length)];

// A random bouquet like the site sends: 3–15 flowers, size S wrapping, a ribbon,
// sometimes an addition and LOVE10; half delivery, half pickup; tomorrow.
export function randomOrder(flowerIds = FLOWERS) {
  const qty = 3 + Math.floor(Math.random() * 13);
  const delivery = Math.random() < 0.5;
  const body = {
    flowers: [{ item_id: pick(flowerIds), qty }],
    wrapping: { item_id: pick(WRAPPINGS), size: 'S' },
    ribbon: { item_id: pick(RIBBONS) },
    addons: Math.random() < 0.3 ? [{ item_id: pick(ADDONS), qty: 1 }] : [],
    card_text: 'С праздником!',
    fulfillment: delivery ? 'delivery' : 'pickup',
    address_text: delivery ? 'Санкт-Петербург, Невский пр., 28' : '',
    recipient_name: RECIPIENT,
    recipient_phone: '+79990000000',
    delivery_date: shopDate(1),
    slot: pick(['10-13', '13-16', '16-19', '19-22']),
  };
  if (Math.random() < 0.3) body.promo_code = 'LOVE10';
  return body;
}

export function idemKey() {
  return `k6-${__VU}-${__ITER}-${Date.now()}-${Math.floor(Math.random() * 1e9)}`;
}

// Places an order and pays it on the SBP page when it waits for payment.
// Returns {res, order} or null when the order was refused.
export function placeAndPay(who, body, counters, tags = {}) {
  const res = call('POST', '/orders', who, body, 'order_create', { 'Idempotency-Key': idemKey() }, tags);
  if (!res) return null;
  check(res, { 'order accepted (201/202)': (r) => r.status === 201 || r.status === 202 });
  if (res.status === 409) counters && counters.outOfStock.add(1);
  if (res.status !== 201 && res.status !== 202) return { res, order: null };
  let order = res.json();
  if (order.status === 'awaiting_payment') {
    const pay = call('POST', `/orders/${order.id}/pay/confirm`, who, null, 'pay_confirm', {}, tags);
    check(pay, { 'payment confirmed (200)': (r) => r && r.status === 200 });
    if (pay && pay.status === 200) order = pay.json();
  }
  if (counters && order.status === 'paid') counters.paid.add(1);
  return { res, order };
}
