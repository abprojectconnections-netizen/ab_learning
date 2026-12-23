# Browser E2E (local)

Drives the Flutter web build in Chromium against the local Go API and MySQL,
signed in as each seeded role. It does not touch Firebase or any live service.

1. Start MySQL and the API with demo data (`APP_ENV=dev`, `SEED_DEV=true`,
   `CORS_ALLOW_ORIGIN=http://localhost:5050`, `PAYMENT_PROVIDER=sandbox`).
2. Build and serve the web app:
   ```sh
   flutter build web --release --dart-define=ENV=dev \
     --dart-define=API_BASE_URL=http://localhost:8080 \
     --dart-define=E2E_SEMANTICS=true -o build/e2e-web
   python3 -m http.server 5050 --bind 127.0.0.1 -d build/e2e-web
   ```
3. Run every role (`cd e2e && npm ci && npx playwright install chromium`):
   ```sh
   node e2e/walk.js            # or: node e2e/walk.js admin
   node e2e/menu.js            # phone menu sheet, sign-out, shared dialog
   node e2e/qa.js              # course Q&A: learner asks, instructor answers
   node e2e/reports.js         # content reports: learner reports, admin removes
   ```
   CI runs both scripts in the `e2e` job on every pull request, against a fresh
   MySQL with the dev seed; screenshots are kept as the `e2e-screenshots` artifact.
   Screenshots go to `e2e/out/`. The run exits 1 when a screen shows error
   text or an API call returns 4xx/5xx.

Optional settings: `E2E_WEB_URL`, `E2E_API_URL`, `E2E_PASSWORD` (dev seed
password by default), `E2E_CANVASKIT_DIR` (serve CanvasKit from the build when
the CDN is unreachable), `HTTPS_PROXY`.
