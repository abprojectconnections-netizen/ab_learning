// Shared helpers for the browser E2E scripts (Playwright + Chromium).
// The Flutter web build must be made with --dart-define=E2E_SEMANTICS=true so
// the semantics tree (labels, buttons, inputs) is in the DOM.
const { chromium } = require('playwright');

const BASE = (process.env.E2E_WEB_URL || 'http://localhost:5050') + '/#';
const API = process.env.E2E_API_URL || 'http://localhost:8080';
const PASSWORD = process.env.E2E_PASSWORD || 'Password123!'; // dev seed only
exports.BASE = BASE;

exports.open = async () => {
  const opts = {};
  // Optional outbound proxy (fonts); local URLs always bypass it.
  if (process.env.HTTPS_PROXY) {
    const px = new URL(process.env.HTTPS_PROXY);
    opts.proxy = {
      server: `${px.protocol}//${px.host}`,
      username: decodeURIComponent(px.username),
      password: decodeURIComponent(px.password),
      bypass: 'localhost,127.0.0.1',
    };
  }
  return chromium.launch(opts);
};

exports.page = async (browser, viewport = { width: 1600, height: 1000 }) => {
  const ctx = await browser.newContext({ viewport, ignoreHTTPSErrors: true });
  const p = await ctx.newPage();
  p.apiErrors = [];
  p.consoleErrors = [];
  // Serve CanvasKit from the build instead of the CDN when E2E_CANVASKIT_DIR is set.
  if (process.env.E2E_CANVASKIT_DIR) {
    await p.route(/gstatic\.com\/flutter-canvaskit\/[^/]+\/(.*)$/, (route) => {
      const m = route.request().url().match(/flutter-canvaskit\/[^/]+\/(.*)$/);
      route.fulfill({ path: `${process.env.E2E_CANVASKIT_DIR}/${m[1]}` });
    });
  }
  p.on('response', (r) => {
    if (r.url().startsWith(API) && r.status() >= 400) {
      p.apiErrors.push(`${r.request().method()} ${r.url().replace(API, '')} -> ${r.status()}`);
    }
  });
  p.on('console', (m) => {
    if (m.type() === 'error' && !m.text().includes('Failed to load resource')) p.consoleErrors.push(m.text().slice(0, 300));
  });
  return p;
};

// All semantics labels and text on screen, joined with " | ". Plain Text
// widgets are rendered as <span>s inside the semantics nodes, so the host's
// innerText is included too (aria-labels alone miss error and empty states).
exports.text = (p) => p.evaluate(() => {
  const host = document.querySelector('flt-semantics-host');
  const labels = Array.from(document.querySelectorAll('flt-semantics'))
    .map((e) => (e.getAttribute('aria-label') || '') + ' ' + Array.from(e.childNodes).filter((n) => n.nodeType === 3).map((n) => n.textContent).join(' '));
  return labels.concat(host ? host.innerText.split('\n') : []).join(' | ');
});

exports.settle = (p, ms = 2500) => p.waitForTimeout(ms);

// Flutter text fields drop characters on fill(); click and type slowly instead.
exports.type = async (p, label, text) => {
  await p.click(`input[aria-label="${label}"], textarea[aria-label="${label}"]`);
  await p.waitForTimeout(300);
  await p.keyboard.press('Control+A');
  await p.keyboard.press('Backspace');
  await p.keyboard.type(text, { delay: 25 });
  await p.waitForTimeout(300);
};

// Clicks a semantics node by exact label (or substring when loose), choosing
// the topmost match, or the smallest when smallest is set.
exports.click = async (p, label, { loose = false, smallest = false, maxHeight = 0 } = {}) => {
  const box = await p.evaluate(([label, loose, smallest, maxHeight]) => {
    const t = (e) => ((e.getAttribute('aria-label') || '') + ' ' + Array.from(e.childNodes).filter((n) => n.nodeType === 3).map((n) => n.textContent).join(' ')).trim();
    const c = Array.from(document.querySelectorAll('flt-semantics'))
      .filter((e) => (loose ? t(e).includes(label) : t(e) === label))
      .map((e) => e.getBoundingClientRect())
      .filter((r) => r.width > 0 && r.height > 0 && (!maxHeight || r.height < maxHeight));
    c.sort(smallest ? (a, b) => a.width * a.height - b.width * b.height : (a, b) => a.y - b.y);
    return c[0] ? { x: c[0].x + c[0].width / 2, y: c[0].y + c[0].height / 2 } : null;
  }, [label, loose, smallest, maxHeight]);
  if (!box) throw new Error(`not found on screen: ${label}`);
  await p.mouse.click(box.x, box.y);
  await p.waitForTimeout(1500);
};

exports.login = async (browser, email) => {
  const p = await exports.page(browser);
  await p.goto(BASE + '/login');
  await exports.settle(p, 4000);
  await exports.type(p, 'อีเมล', email);
  await exports.type(p, 'รหัสผ่าน', PASSWORD);
  await p.locator('flt-semantics[role="button"]:has-text("เข้าสู่ระบบ")').last().click();
  await exports.settle(p, 3500);
  return p;
};
