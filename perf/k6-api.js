// Load test of the Go API's main read paths and checkout, LOCAL ONLY.
// Run against a throwaway database filled with perf/seed-perf.sh.
//   docker run --rm --network host -v "$PWD/perf:/perf" grafana/k6 run /perf/k6-api.js
// Env: API (default http://localhost:8081), VUS (default 50), DURATION (default 2m).
import http from 'k6/http';
import { check, group, sleep } from 'k6';
import { Trend } from 'k6/metrics';

const API = (__ENV.API || 'http://localhost:8081') + '/api/v1';
const PASSWORD = __ENV.PASSWORD || 'Password123!'; // dev seed password only
const VUS = Number(__ENV.VUS || 50);
const DURATION = __ENV.DURATION || '2m';

export const options = {
  scenarios: {
    browse: { executor: 'constant-vus', vus: Math.ceil(VUS * 0.6), duration: DURATION, exec: 'browse' },
    learner: { executor: 'constant-vus', vus: Math.ceil(VUS * 0.3), duration: DURATION, exec: 'learner' },
    staff: { executor: 'constant-vus', vus: Math.max(1, Math.floor(VUS * 0.1)), duration: DURATION, exec: 'staff' },
    checkout: { executor: 'constant-arrival-rate', rate: 5, timeUnit: '1s', duration: DURATION, preAllocatedVUs: 10, exec: 'checkout' },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    'http_req_duration{kind:read}': ['p(95)<300'],
    'http_req_duration{kind:write}': ['p(95)<800'],
  },
  summaryTrendStats: ['avg', 'p(50)', 'p(95)', 'p(99)', 'max'],
};

const login = (email) => {
  const r = http.post(`${API}/auth/login`, JSON.stringify({ identifier: email, password: PASSWORD }),
    { headers: { 'Content-Type': 'application/json' }, tags: { name: 'POST /auth/login', kind: 'write' } });
  check(r, { 'login 200': (x) => x.status === 200 });
  return r.json('access_token');
};

export function setup() {
  const learners = [];
  for (let i = 1; i <= 40; i++) learners.push(login(`perf.learner${i}@example.test`));
  const buyers = [];
  for (let i = 40001; i <= 40020; i++) buyers.push(login(`perf.learner${i}@example.test`));
  return {
    learners, buyers,
    instructor: login('perf.instructor1@example.test'),
    admin: login('admin@ablearning.co'),
    courses: http.get(`${API}/courses?limit=100`).json().map((c) => c.id),
  };
}

const get = (path, name, token) => {
  const r = http.get(`${API}${path}`, { headers: token ? { Authorization: `Bearer ${token}` } : {}, tags: { name, kind: 'read' } });
  check(r, { [`${name} 200`]: (x) => x.status === 200 });
  return r;
};
const pick = (a) => a[Math.floor(Math.random() * a.length)];
const WORDS = ['Go', 'Flutter', 'SQL', 'Design', 'Marketing', 'course 12'];

export function browse(d) {
  const page = 1 + Math.floor(Math.random() * 50);
  get(`/courses?limit=20&page=${page}`, 'GET /courses');
  get(`/courses?category=${pick(['programming', 'design', 'data', 'business', 'marketing'])}&limit=20`, 'GET /courses?category');
  get(`/search?q=${encodeURIComponent(pick(WORDS))}&limit=20`, 'GET /search');
  const id = pick(d.courses);
  get(`/courses/${id}`, 'GET /courses/{id}');
  get(`/courses/${id}/curriculum`, 'GET /courses/{id}/curriculum');
  get(`/courses/${id}/reviews`, 'GET /courses/{id}/reviews');
  get('/categories', 'GET /categories');
  sleep(1);
}

export function learner(d) {
  const t = pick(d.learners);
  get('/home', 'GET /home', t);
  const mine = get('/me/courses', 'GET /me/courses', t).json();
  if (mine && mine.length) {
    const c = pick(mine);
    const cur = get(`/courses/${c.id}/curriculum`, 'GET /courses/{id}/curriculum', t).json();
    const lesson = cur && cur[0] && cur[0].lessons && cur[0].lessons[1];
    if (lesson) get(`/lessons/${lesson.id}`, 'GET /lessons/{id}', t);
    get(`/me/courses/${c.id}/progress`, 'GET /me/courses/{id}/progress', t);
  }
  get('/orders', 'GET /orders', t);
  get('/notifications', 'GET /notifications', t);
  get('/certificates', 'GET /certificates', t);
  sleep(1);
}

export function staff(d) {
  get('/instructor/dashboard', 'GET /instructor/dashboard', d.instructor);
  get('/instructor/revenue/summary', 'GET /instructor/revenue/summary', d.instructor);
  get('/instructor/sales?limit=50', 'GET /instructor/sales', d.instructor);
  get('/admin/dashboard', 'GET /admin/dashboard', d.admin);
  get('/admin/payments', 'GET /admin/payments', d.admin);
  get('/admin/users', 'GET /admin/users', d.admin);
  get('/admin/sales/today', 'GET /admin/sales/today', d.admin);
  sleep(1);
}

// Checkout + sandbox payment for a course the buyer does not own yet.
export function checkout(d) {
  const t = pick(d.buyers);
  const id = pick(d.courses);
  const r = http.post(`${API}/checkout`, JSON.stringify({ course_ids: [id], method: 'card' }), {
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${t}`, 'Idempotency-Key': `perf-${__VU}-${__ITER}-${Date.now()}` },
    tags: { name: 'POST /checkout', kind: 'write' },
    responseCallback: http.expectedStatuses(200, 201, 409),
  });
  check(r, { 'checkout ok or already owned': (x) => [200, 201, 409].includes(x.status) });
  if (r.status === 200 || r.status === 201) {
    const p = http.post(`${API}/sandbox/orders/${r.json('order_id')}/pay`, JSON.stringify({ succeed: true }), {
      headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${t}` },
      tags: { name: 'POST /sandbox/orders/{id}/pay', kind: 'write' },
    });
    check(p, { 'pay 200': (x) => x.status === 200 });
  }
}
