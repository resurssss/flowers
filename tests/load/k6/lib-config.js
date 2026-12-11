// Settings of the load scripts. Everything can be changed with -e NAME=value.
//
// Two ways to reach the services:
//   gateway (default): BASE_URL + /api/<service>/...  — as the site does;
//   direct (MODE=direct, Kubernetes LT-11): ACCOUNT_URL, CATALOG_URL, ORDER_URL, PAYMENT_URL
//   + /<service>/...  — past the gateway, to load the services themselves.

export const MODE = __ENV.MODE || 'gateway';
export const BASE_URL = __ENV.BASE_URL || 'http://nginx';
export const MAILPIT_URL = __ENV.MAILPIT_URL || 'http://mailpit:8025';

const DIRECT = {
  account: __ENV.ACCOUNT_URL || 'http://account:8080',
  catalog: __ENV.CATALOG_URL || 'http://catalog:8080',
  orders: __ENV.ORDER_URL || 'http://order:8080',
  payment: __ENV.PAYMENT_URL || 'http://payment:8080',
};

// url('/catalog/items') -> http://nginx/api/catalog/items or http://catalog:8080/catalog/items
export function url(path) {
  if (MODE === 'direct') {
    const svc = path.split('/')[1];
    return DIRECT[svc] + path;
  }
  return BASE_URL + '/api' + path;
}

// Seeded buyers: load-0001@test.bloomy ... (tests/load/k6/seed-users.js)
export const USERS = Number(__ENV.USERS || 300);
export const PASSWORD = __ENV.LOAD_PASSWORD || 'Load2026x';
export const userEmail = (n) => `load-${String(n).padStart(4, '0')}@test.bloomy`;
export const userPhone = (n) => `+7901${String(n).padStart(7, '0')}`;

export const FLORIST = { email: __ENV.FLORIST_EMAIL || 'florist@bloomy.local', password: __ENV.FLORIST_PASSWORD || '' };
export const ADMIN = { email: __ENV.ADMIN_EMAIL || 'admin@bloomy.local', password: __ENV.ADMIN_PASSWORD || '' };

// Items of the seed migration (services/catalog/migrations/0002_seed_items).
const id = (n) => `0b0e0000-0000-4000-8000-000000000${n}`;
export const FLOWERS = [101, 102, 103, 104, 105, 106, 107, 108].map(id);
export const WRAPPINGS = [201, 202, 203, 204].map(id);
export const RIBBONS = [301, 302, 303, 304, 305, 306].map(id);
export const ADDONS = [401, 402, 403, 404, 405, 406].map(id);
export const TULIP = id(108);
export const RANUNCULUS = id(105);

// The k6 florist moves only orders with this recipient; sseprobe uses its own.
export const RECIPIENT = 'k6';
