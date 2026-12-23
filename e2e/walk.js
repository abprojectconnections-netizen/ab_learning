// Signs in as every seeded role, opens each menu route and dashboard tab,
// saves a screenshot and fails on API errors or error text on screen.
// Usage: node e2e/walk.js [role]   (screenshots in e2e/out/)
const fs = require('fs');
const path = require('path');
const L = require('./lib');

const OUT = path.join(__dirname, 'out');
// Error states and leaked values. A bare "ไม่สำเร็จ" is also a payment status
// label, so only the error-state phrasings count.
const ERR = [/โหลด\S*ไม่สำเร็จ/, /ดำเนินการไม่สำเร็จ/, 'ไม่พบหน้า', 'Exception', 'Error:', 'null', 'NaN', 'Instance of'];
const roles = {
  learner: { routes: ['/', '/explore', '/search', '/my-learning/courses', '/my-learning/progress', '/my-learning/certificates', '/my-learning/paths', '/profile', '/profile/edit', '/jobs', '/verify'] },
  instructor: { routes: ['/instructor', '/instructor/courses/new', '/instructor/sales', '/instructor/revenue', '/instructor/revenue/history', '/instructor/questions', '/profile'] },
  admin: { routes: ['/admin'], tabs: ['บัญชีผู้ใช้', 'ตรวจสอบคอร์ส', 'ธุรกรรม', 'การชำระเงิน', 'รีวิว', 'หมวดหมู่', 'รายงานเนื้อหา'] },
  superadmin: { routes: ['/super-admin'], tabs: ['บัญชีและบทบาท', 'บันทึกการตรวจสอบ', 'บทบาทและสิทธิ์', 'ตั้งค่าระบบ'] },
  employer: { routes: ['/employer'], tabs: ['ตำแหน่งงาน', 'ผู้สมัคร'] },
  corpadmin: { routes: ['/corporate'], tabs: ['สมาชิก', 'แผนการเรียน', 'รายงาน'] },
  corpmanager: { routes: ['/corporate'], tabs: ['ทีมของฉัน', 'แผนการเรียน', 'ความคืบหน้า'] },
};

(async () => {
  fs.mkdirSync(OUT, { recursive: true });
  const only = process.argv[2];
  const browser = await L.open();
  let failures = 0;
  for (const [role, spec] of Object.entries(roles)) {
    if (only && only !== role) continue;
    const p = await L.login(browser, `${role}@ablearning.co`);
    let i = 0;
    for (const route of spec.routes) {
      await p.goto(L.BASE + route);
      await L.settle(p, 3500);
      for (const tab of spec.tabs || [null]) {
        p.apiErrors.length = 0;
        if (tab) {
          try { await L.click(p, tab, { maxHeight: 80 }); await L.settle(p); } catch (e) { console.log(`XX ${role} ${route} [${tab}] tab not found`); failures++; continue; }
        }
        const name = `${role}-${String(++i).padStart(2, '0')}`;
        await p.screenshot({ path: path.join(OUT, `${name}.png`), fullPage: true });
        const txt = await L.text(p);
        const hits = ERR.filter((e) => (e instanceof RegExp ? e.test(txt) : txt.includes(e))).map(String);
        const bad = hits.length || p.apiErrors.length;
        if (bad) failures++;
        console.log(`${bad ? 'XX' : 'ok'} ${role} ${route}${tab ? ` [${tab}]` : ''} ${bad ? JSON.stringify({ screen: hits, api: p.apiErrors }) : ''}`);
      }
    }
    if (p.consoleErrors.length) console.log(`   [${role}] console errors:`, p.consoleErrors.slice(0, 5));
    await p.context().close();
  }
  await browser.close();
  process.exit(failures ? 1 : 0);
})();
