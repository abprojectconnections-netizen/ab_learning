// Creates Firebase Authentication users for the API's local demo accounts
// (backend SEED_DEV: *@ablearning.co, password Password123!) so they can sign
// in with AUTH_PROVIDER=firebase. Only Auth users are written: no custom
// claims and no Firestore documents. Roles stay in MySQL; on first sign-in the
// API links each Firebase user to the MySQL account with the same email,
// which requires a verified email, so these users are created verified.
//
// Targets:
//   * Emulator: set FIREBASE_AUTH_EMULATOR_HOST.
//   * A real project the owner approved:
//       GCLOUD_PROJECT=<id>
//       API_LOGIN_SEED_PROJECT=<same id>
//       API_LOGIN_SEED_CONFIRM=create-public-api-login-accounts-in-<same id>
//     plus Google credentials (GOOGLE_APPLICATION_CREDENTIALS).
//     The password is public in this repository: anyone who has it can sign
//     in to these accounts on that project.
const { initializeApp } = require('firebase-admin/app');
const { getAuth } = require('firebase-admin/auth');

const PASSWORD = process.env.API_LOGIN_SEED_PASSWORD || 'Password123!';
const ACCOUNTS = [
  ['learner@ablearning.co', 'Demo Learner'],
  ['instructor@ablearning.co', 'Demo Instructor'],
  ['corpadmin@ablearning.co', 'Demo Corporate Admin'],
  ['corpmanager@ablearning.co', 'Demo Corporate Manager'],
  ['employer@ablearning.co', 'Demo Employer'],
  ['admin@ablearning.co', 'Demo Admin'],
  ['superadmin@ablearning.co', 'Demo Super Admin'],
];

function checkTarget() {
  if (process.env.FIREBASE_AUTH_EMULATOR_HOST) return process.env.GCLOUD_PROJECT || 'demo-ab-learning';
  const project = process.env.GCLOUD_PROJECT || '';
  if (!project || project !== process.env.API_LOGIN_SEED_PROJECT
    || process.env.API_LOGIN_SEED_CONFIRM !== `create-public-api-login-accounts-in-${project}`) {
    throw new Error('Refusing to create accounts: use the Auth emulator, or set GCLOUD_PROJECT, '
      + 'API_LOGIN_SEED_PROJECT (same id) and API_LOGIN_SEED_CONFIRM=create-public-api-login-accounts-in-<id>.');
  }
  return project;
}

async function main() {
  const projectId = checkTarget();
  initializeApp({ projectId });
  const auth = getAuth();
  for (const [email, displayName] of ACCOUNTS) {
    const existing = await auth.getUserByEmail(email).catch((e) => {
      if (e.code === 'auth/user-not-found') return null;
      throw e;
    });
    if (existing) {
      await auth.updateUser(existing.uid, { password: PASSWORD, emailVerified: true });
      console.log(`updated  ${email}`);
    } else {
      await auth.createUser({ email, password: PASSWORD, displayName, emailVerified: true });
      console.log(`created  ${email}`);
    }
  }
  console.log(`Done: ${ACCOUNTS.length} Firebase users in ${projectId} (password ${PASSWORD}).`);
}

main().catch((e) => {
  console.error(e.message || e);
  process.exit(1);
});
