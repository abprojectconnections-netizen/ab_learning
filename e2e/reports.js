// Content reports in the browser: a learner reports an answer from the
// question page, an admin removes it from "รายงานเนื้อหา", and the learner is
// told the outcome. The question and answer are created through the API so
// seeded content is never touched; the question is deleted at the end.
// Usage: node e2e/reports.js   (screenshots in e2e/out/)
const fs = require('fs');
const path = require('path');
const L = require('./lib');

const API = process.env.E2E_API_URL || 'http://localhost:8080';
const PASSWORD = process.env.E2E_PASSWORD || 'Password123!';
const OUT = path.join(__dirname, 'out');
let failures = 0;
const check = (cond, msg) => {
  console.log(`${cond ? 'ok' : 'XX'} ${msg}`);
  if (!cond) failures++;
};
const clean = (p, who) => check(p.apiErrors.length === 0 && p.consoleErrors.length === 0,
  `${who}: no API or console errors ${JSON.stringify([p.apiErrors, p.consoleErrors])}`);

async function api(method, url, token, body) {
  const r = await fetch(API + url, {
    method,
    headers: { 'Content-Type': 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await r.text();
  if (!r.ok) throw new Error(`${method} ${url}: ${r.status} ${text}`);
  return text ? JSON.parse(text) : null;
}
const token = async (email) => (await api('POST', '/api/v1/auth/login', null, { identifier: email, password: PASSWORD })).access_token;

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const learner = await token('learner@ablearning.co');
  const instructor = await token('instructor@ablearning.co');
  const course = (await api('GET', '/api/v1/me/courses', learner)).find((c) => c.title === 'Flutter for Beginners');
  const stamp = Date.now() % 100000;
  const q = await api('POST', `/api/v1/courses/${course.id}/questions`, instructor, { title: `ประกาศ E2E ${stamp}`, content: 'อ่านก่อนเรียน' });
  const answerText = `ข้อความที่ควรถูกรายงาน ${stamp}`;
  await api('POST', `/api/v1/questions/${q.id}/answers`, instructor, { content: answerText });

  const browser = await L.open();
  // Learner reports the answer.
  let p = await L.login(browser, 'learner@ablearning.co');
  await p.goto(`${L.BASE}/questions/${q.id}`);
  await L.settle(p, 3500);
  await L.click(p, 'รายงานคำตอบ', { smallest: true });
  await L.settle(p, 1200);
  await L.click(p, 'ส่งรายงาน', { smallest: true });
  check((await L.text(p)).includes('กรุณาเลือกเหตุผล'), 'learner: a reason is required');
  await L.click(p, 'ถ้อยคำไม่สุภาพหรือคุกคาม', { loose: true, smallest: true });
  await L.click(p, 'ส่งรายงาน', { smallest: true });
  await L.settle(p, 2000);
  await p.screenshot({ path: path.join(OUT, 'reports-learner-sent.png') });
  check((await L.text(p)).includes('ส่งรายงานแล้ว'), 'learner: report sent');
  clean(p, 'learner');
  await p.context().close();

  // Admin removes it from the queue.
  p = await L.login(browser, 'admin@ablearning.co');
  await p.goto(`${L.BASE}/admin`);
  await L.settle(p, 3500);
  await L.click(p, 'รายงานเนื้อหา', { maxHeight: 80 });
  await L.settle(p, 2500);
  let txt = await L.text(p);
  check(txt.includes(answerText) && txt.includes('ถ้อยคำไม่สุภาพหรือคุกคาม'), 'admin: report is in the open queue with its reason');
  await p.screenshot({ path: path.join(OUT, 'reports-admin-queue.png') });
  // The newest report is first, so the first delete button is ours.
  await L.click(p, 'ลบเนื้อหานี้', { smallest: true });
  await L.settle(p, 1200);
  await L.type(p, 'หมายเหตุ (ไม่บังคับ)', 'ถ้อยคำไม่เหมาะสม');
  await L.click(p, 'ลบเนื้อหา', { smallest: true });
  await L.settle(p, 3000);
  txt = await L.text(p);
  check(!txt.includes(answerText), 'admin: closed report leaves the open queue');
  await L.click(p, 'ดำเนินการแล้ว', { maxHeight: 60, smallest: true });
  await L.settle(p, 2500);
  await p.screenshot({ path: path.join(OUT, 'reports-admin-closed.png') });
  check((await L.text(p)).includes('(ถูกลบแล้ว)'), 'admin: closed report shows the content was removed');
  clean(p, 'admin');
  await p.context().close();

  // Learner hears back and the answer is gone.
  p = await L.login(browser, 'learner@ablearning.co');
  await p.goto(`${L.BASE}/notifications`);
  await L.settle(p, 3000);
  check((await L.text(p)).includes('เราตรวจสอบแล้วและนำเนื้อหานั้นออกแล้ว'), 'learner: notified that the content was removed');
  await p.goto(`${L.BASE}/questions/${q.id}`);
  await L.settle(p, 3000);
  txt = await L.text(p);
  check(!txt.includes(answerText) && txt.includes('ยังไม่มีคำตอบ'), 'learner: removed answer is gone from the question');
  clean(p, 'learner (2)');
  await browser.close();

  await api('DELETE', `/api/v1/questions/${q.id}`, instructor);
  process.exit(failures ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(1); });
