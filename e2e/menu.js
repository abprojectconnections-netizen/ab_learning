// Menu and dialog checks: the phone "เมนู" sheet, sign-out from the sheet and
// from the desktop side menu, and the shared dialog layout.
// Usage: node e2e/menu.js   (screenshots in e2e/out/)
const fs = require('fs');
const path = require('path');
const L = require('./lib');

const OUT = path.join(__dirname, 'out');
let failures = 0;
const check = (cond, msg) => {
  console.log(`${cond ? 'ok' : 'XX'} ${msg}`);
  if (!cond) failures++;
};
const clean = (p, who) => check(p.apiErrors.length === 0 && p.consoleErrors.length === 0,
  `${who}: no API or console errors ${JSON.stringify([p.apiErrors, p.consoleErrors])}`);

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const browser = await L.open();

  // Phone: at most five tabs, the rest and sign-out live in the "เมนู" sheet.
  let p = await L.login(browser, 'learner@ablearning.co');
  await p.setViewportSize({ width: 390, height: 844 });
  await p.goto(L.BASE + '/');
  await L.settle(p, 3000);
  check(!(await L.text(p)).includes('ออกจากระบบ'), 'phone: sign-out is not a tab');
  await L.click(p, 'เมนู', { smallest: true });
  await L.settle(p, 1500);
  await p.screenshot({ path: path.join(OUT, 'menu-phone-sheet.png') });
  let txt = await L.text(p);
  for (const label of ['แผนการเรียน', 'ตำแหน่งงาน', 'โปรไฟล์', 'ออกจากระบบ', 'ผู้เรียน']) {
    check(txt.includes(label), `phone sheet shows ${label}`);
  }
  await L.click(p, 'ตำแหน่งงาน', { loose: true, smallest: true });
  await L.settle(p, 2500);
  check(p.url().endsWith('/jobs'), `phone sheet item opens /jobs (${p.url()})`);
  await L.click(p, 'เมนู', { smallest: true });
  await L.settle(p, 1500);
  await L.click(p, 'ออกจากระบบ', { loose: true, smallest: true });
  await L.settle(p, 3000);
  txt = await L.text(p);
  check(txt.includes('เข้าสู่ระบบ') && !txt.includes('การแจ้งเตือน'), 'phone: signed out to the guest menu');
  clean(p, 'phone');
  await p.context().close();

  // Desktop: shared dialog, account card and sign-out in the side menu.
  p = await L.login(browser, 'employer@ablearning.co');
  await p.goto(L.BASE + '/employer');
  await L.settle(p, 3500);
  await L.click(p, 'เพิ่มตำแหน่ง', { loose: true });
  await L.settle(p, 1200);
  await p.screenshot({ path: path.join(OUT, 'menu-desktop-dialog.png') });
  txt = await L.text(p);
  check(txt.includes('สร้างตำแหน่งงาน') && txt.includes('บันทึก'), 'desktop: add-job dialog opens');
  await L.click(p, 'ยกเลิก', { loose: true, smallest: true });
  await L.settle(p, 1000);
  txt = await L.text(p);
  check(!txt.includes('สร้างตำแหน่งงาน'), 'desktop: dialog cancels without saving');
  check(txt.includes('นายจ้าง') && txt.includes('ออกจากระบบ'), 'desktop: side menu shows the account and sign-out');
  await L.click(p, 'ออกจากระบบ', { loose: true, smallest: true });
  await L.settle(p, 3000);
  check((await L.text(p)).includes('เข้าสู่ระบบ'), 'desktop: signed out');
  clean(p, 'desktop');

  await browser.close();
  process.exit(failures ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(1); });
