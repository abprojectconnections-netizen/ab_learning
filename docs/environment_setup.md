# Environment setup

## Run locally (Firebase emulators)

Prerequisites: Flutter SDK, Node 22, JDK 21 and `npm install -g firebase-tools`.

```powershell
powershell -ExecutionPolicy Bypass -File scripts/dev-local.ps1
```

The script starts the Auth/Firestore/Functions/Storage emulators in a second window, seeds demo accounts and 20-30 records per menu on the first start (data is kept in `.emulator-data`; use `-Reseed` to reset), then runs `flutter run -d chrome --dart-define-from-file=env/emulator.json`. The Emulator UI is at http://localhost:4000. All demo accounts (`learner@demo.test`, `instructor@demo.test`, `corpadmin@demo.test`, `corpmanager@demo.test`, `employer@demo.test`, `admin@demo.test`, `superadmin@demo.test`) use the password `Demo#12345`.

Run `flutter analyze --no-pub` and `flutter test --no-pub` before committing.

## Firebase DEV

1. Create a dedicated Firebase development project and register Web/Android/iOS apps.
2. Run `firebase login` using the project owner's Google account, then `firebase projects:list`. Select the intended DEV project explicitly; do not create/deploy against an assumed project.
3. Run `flutterfire configure --project <dev-project-id>` for Web, Android, and iOS. Read the generated `firebase_options.dart` values for the public identifiers used by the build flags below. Never add service-account credentials.
4. Run the Rules suite with `firebase emulators:exec --only firestore,storage --project demo-ab-learning "npm test --prefix rules-tests"`. To seed local data, run `firebase emulators:exec --only firestore --project demo-ab-learning "npm run seed:dev --prefix functions"`. To run Auth/Firestore/Functions for the app, start `firebase emulators:start --only auth,firestore,functions,storage --project demo-ab-learning`. Firestore uses port 8180 here to avoid the existing service on 8080.
5. Run Web against emulators with `--dart-define=ENV=dev --dart-define=USE_FIREBASE_EMULATORS=true` plus `FIREBASE_API_KEY`, `FIREBASE_PROJECT_ID`, `FIREBASE_MESSAGING_SENDER_ID`, `FIREBASE_APP_ID_WEB`, and `FIREBASE_AUTH_DOMAIN` values from FlutterFire. Android emulator also needs `--dart-define=FIREBASE_EMULATOR_HOST=10.0.2.2`.
6. For the real DEV project, use the same flags without `USE_FIREBASE_EMULATORS`; Deploy `firestore.rules`, indexes, and Functions only after emulator tests pass.
7. Keep Beta and Production as separate Firebase projects and require an explicit release workflow to select them.

`ENV=beta` and `ENV=production` use Firebase and fail closed if configuration is missing. Cloud Functions require a Blaze plan for deployment; local emulators can be used without connecting payment services. Firebase identifiers are public client config, but service-account credentials are never appropriate in Flutter or source control.

## Payments (Stripe Checkout)

Production payments use hosted Stripe Checkout. The client never marks a
payment as paid: the signature-verified `stripeWebhook` function is the only
path that activates a paid enrollment (`confirmMockPayment` is refused outside
DEV projects).

1. Store secrets (never in the app or repo):
   `firebase functions:secrets:set STRIPE_SECRET_KEY` and
   `firebase functions:secrets:set STRIPE_WEBHOOK_SECRET`.
2. Allow the web origins Stripe may return to, e.g. in `functions/.env.<project>`:
   `CHECKOUT_RETURN_ORIGINS=https://app.example.com`.
3. In the Stripe dashboard add a webhook endpoint pointing at the deployed
   `stripeWebhook` URL with events `checkout.session.completed`,
   `checkout.session.async_payment_succeeded` and `checkout.session.expired`.
4. Mobile builds open the hosted page in the browser and return to
   `--dart-define=WEB_APP_URL=https://app.example.com`.
5. Test with Stripe test keys and `stripe listen --forward-to <emulator URL>`
   before using live keys.

Other production prerequisites: `platform_config/revenue` must exist,
signed video URLs need the functions service account to hold
`roles/iam.serviceAccountTokenCreator`, and Storage rules are in `storage.rules`.


## Connecting to a real DEV Firebase project

1. Create a Firebase project whose ID ends in `-dev` (e.g. `absmart-dev`), enable Authentication (Email/Password), Firestore, Storage, and the Blaze plan (needed for Functions).
2. Register a Web app and copy `env/dev.example.json` to `env/dev.json`, filling the values (this file is git-ignored).
3. `firebase use --add` and give the project the alias `dev`.
4. Deploy the backend and seed sample data: `powershell -File scripts/dev-deploy.ps1 -Project absmart-dev -Seed` (the script refuses non-`-dev` project IDs).
5. Run the app: `flutter run -d chrome --dart-define-from-file=env/dev.json` (no `USE_FIREBASE_EMULATORS`).
6. Create accounts by signing up in the app, then grant the first Super Admin with `functions/bootstrap_superadmin.js` using `GCLOUD_PROJECT=absmart-dev` and Application Default Credentials (`gcloud auth application-default login`).


## Demo data for testing every menu

With the Auth and Firestore emulators running:

```powershell
$env:FIREBASE_AUTH_EMULATOR_HOST="127.0.0.1:9099"
$env:FIRESTORE_EMULATOR_HOST="127.0.0.1:8180"
$env:GCLOUD_PROJECT="demo-ab-learning"
npm run seed:demo --prefix functions
```

Creates about 40 records per menu for every role (about 2,000 documents). Each main role account also gets its own data:

| Account | Its own data |
|---|---|
| `learner@demo.test` | 40 enrolled courses (20 completed, with certificates), payments, reviews, 5 job applications, 40 notifications |
| `instructor@demo.test` | 22 courses, about 50 sales, 40 payouts, 40 notifications |
| `corpadmin@demo.test`, `corpmanager@demo.test` | Demo Company: 43 members, 40 learning paths, 40 notifications each |
| `employer@demo.test` | 40 job postings, about 55 applications, 40 notifications |
| `admin@demo.test`, `superadmin@demo.test` | 6 courses pending review, 40 instructor applications, 50 payouts, 40 audit log entries, 40 notifications each |

It also adds 40 learners (`learner01..40@demo.test`), 4 more instructors and 2 more employers. All demo accounts use the password `Demo#12345`.

Re-running is safe: IDs are deterministic (`demo-*`) and the script only merges, never deletes.

The script refuses to run unless the emulator hosts are set, or unless a real project is confirmed (next section).

## Test deployment to a real Firebase project (owner-approved)

`absmart-350e5` was approved on 2026-12-03 as the test project. One command builds the web app, deploys hosting, rules, indexes, storage and functions, then seeds the demo data:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/deploy-test.ps1 -Project absmart-350e5 -Seed -ServiceAccountKey C:\keys\absmart-sa.json
```

- **Before the first run:**
  - `firebase login`.
  - Enable Email/Password sign-in.
  - Register a Web app in the project.
  - Download a service account key (Project settings → Service accounts) to a folder outside the repo.
- **Options:**
  - `-SkipFunctions` if the project is not on the Blaze plan.
  - `-SeedOnly` to reseed without rebuilding.
  - `-WebAppId` if the project has more than one Web app.
- **Stripe secrets:** if the deploy asks for them, enter Stripe test values only.
- **Payments:** the mock payment works only in `-dev` projects. On this project, buying a course needs Stripe test mode. The seed already contains purchased courses.
- **Shared rules:** Firestore and Storage rules apply to every app in the project.
- **Public password:** the demo password is public in this repository. Anyone who has it can sign in to the demo accounts, including admin and super admin. Never seed a production project.
