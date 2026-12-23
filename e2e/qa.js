// Course Q&A in the browser: a learner asks from the course page, the
// instructor answers from "คำถามจากผู้เรียน", the learner sees the answer and
// its notification, then deletes the question (so reruns start clean).
// Usage: node e2e/qa.js   (screenshots in e2e/out/)
const fs = require('fs');
const path = require('path');
const L = require('./lib');

const API = process.env.E2E_API_URL || 'http://localhost:8080';
const OUT = path.join(__dirname, 'out');
const COURSE = 'Flutter for Beginners'; // dev seed: learner@ is enrolled
let failures = 0;
const check = (cond, msg) => {
  console.log(`${cond ? 'ok' : 'XX'} ${msg}`);
  if (!cond) failures++;
};
const clean = (p, who) => check(p.apiErrors.length === 0 && p.consoleErrors.length === 0,
  `${who}: no API or console errors ${JSON.stringify([p.apiErrors, p.consoleErrors])}`);

async function courseId() {
  const login = await fetch(`${API}/api/v1/auth/login`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ identifier: 'learner@ablearning.co', password: process.env.E2E_PASSWORD || 'Password123!' }),
  }).then((r) => r.json());
  const mine = await fetch(`${API}/api/v1/me/courses`, { headers: { Authorization: `Bearer ${login.access_token}` } }).then((r) => r.json());
  const c = mine.find((x) => x.title === COURSE);
  if (!c) throw new Error(`learner is not enrolled in ${COURSE}`);
  return c.id;
}

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const id = await courseId();
  const title = `ทดสอบ E2E ${Date.now() % 100000}`;
  const browser = await L.open();

  // Learner asks from the course page.
  let p = await L.login(browser, 'learner@ablearning.co');
  await p.goto(`${L.BASE}/courses/${id}`);
  await L.settle(p, 3500);
  await L.click(p, 'ถาม-ตอบกับผู้สอน', { smallest: true });
  await L.settle(p, 2500);
  let txt = await L.text(p);
  check(txt.includes('ถาม-ตอบในคอร์ส'), 'learner: course Q&A opens from the course page');
  await L.click(p, 'ถามคำถาม', { smallest: true });
  await L.settle(p, 1200);
  await L.click(p, 'ส่งคำถาม', { smallest: true });
  txt = await L.text(p);
  check(txt.includes('กรุณากรอกหัวข้อ'), 'learner: empty question is refused with a message');
  await L.type(p, 'หัวข้อคำถาม', title);
  await L.type(p, 'รายละเอียด', 'ปุ่มในบทที่ 2 กดแล้วไม่เกิดอะไรขึ้นครับ');
  await L.click(p, 'ส่งคำถาม', { smallest: true });
  await L.settle(p, 3000);
  await p.screenshot({ path: path.join(OUT, 'qa-learner-asked.png') });
  txt = await L.text(p);
  check(txt.includes(title) && txt.includes('ยังไม่มีคำตอบ'), 'learner: lands on the new question');
  clean(p, 'learner');
  await p.context().close();

  // Instructor answers from the inbox.
  p = await L.login(browser, 'instructor@ablearning.co');
  await L.click(p, 'คำถามจากผู้เรียน', { smallest: true });
  await L.settle(p, 2500);
  txt = await L.text(p);
  check(txt.includes(title) && txt.includes('รอคุณตอบ'), 'instructor: the question is in the unanswered inbox');
  await L.click(p, title, { loose: true, smallest: true });
  await L.settle(p, 2500);
  await L.type(p, 'คำตอบของคุณ', 'ลองรีสตาร์ตแอปหลังแก้โค้ดครับ hot reload ไม่โหลด main ใหม่');
  await L.click(p, 'ส่งคำตอบ', { smallest: true });
  await L.settle(p, 2500);
  await p.screenshot({ path: path.join(OUT, 'qa-instructor-answered.png') });
  txt = await L.text(p);
  check(txt.includes('1 คำตอบ') && txt.includes('ผู้สอน'), 'instructor: answer shows with the instructor badge');
  await p.goBack();
  await L.settle(p, 2500);
  check(!(await L.text(p)).includes(title), 'instructor: answered question leaves the unanswered inbox');
  clean(p, 'instructor');
  await p.context().close();

  // Learner sees the answer and the notification, then deletes the question.
  p = await L.login(browser, 'learner@ablearning.co');
  await p.goto(`${L.BASE}/notifications`);
  await L.settle(p, 3000);
  check((await L.text(p)).includes('ผู้สอนตอบคำถามของคุณแล้ว'), 'learner: notified that the instructor answered');
  await p.goto(`${L.BASE}/courses/${id}/questions`);
  await L.settle(p, 3000);
  txt = await L.text(p);
  check(txt.includes(title) && txt.includes('ผู้สอนตอบแล้ว'), 'learner: list marks the question answered');
  await L.click(p, title, { loose: true, smallest: true });
  await L.settle(p, 2500);
  await L.click(p, 'ลบคำถาม', { smallest: true });
  await L.settle(p, 1000);
  await L.click(p, 'ลบ', { smallest: true });
  await L.settle(p, 3000);
  check(!(await L.text(p)).includes(title), 'learner: deleted question is gone from the list');
  clean(p, 'learner (2)');

  await browser.close();
  process.exit(failures ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(1); });
