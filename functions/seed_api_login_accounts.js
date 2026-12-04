// Creates Firebase Authentication users for the API's local demo accounts
// (backend SEED_DEV: *@ablearning.co, password Password123!) so they can sign
// in with AUTH_PROVIDER=firebase. The API reads roles from MySQL; on first
// sign-in it links each Firebase user to the MySQL account with the same
// email, which requires a verified email, so these users are created verified.
// The same role is also set as a custom claim and in users/{uid} (merge), so
// these accounts keep their role in the Firebase-only web app (web.app) too.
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
const { FieldValue, getFirestore } = require('firebase-admin/firestore');

const PASSWORD = process.env.API_LOGIN_SEED_PASSWORD || 'Password123!';
// [email, display name, role] — the role matches the MySQL dev seed.
const ACCOUNTS = [
  ['learner@ablearning.co', 'Demo Learner', 'learner'],
  ['instructor@ablearning.co', 'Demo Instructor', 'instructor'],
  ['corpadmin@ablearning.co', 'Demo Corporate Admin', 'corporate_admin'],
  ['corpmanager@ablearning.co', 'Demo Corporate Manager', 'corporate_manager'],
  ['employer@ablearning.co', 'Demo Employer', 'employer'],
  ['admin@ablearning.co', 'Demo Admin', 'admin'],
  ['superadmin@ablearning.co', 'Demo Super Admin', 'super_admin'],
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
  const db = getFirestore();
  for (const [email, displayName, role] of ACCOUNTS) {
    const existing = await auth.getUserByEmail(email).catch((e) => {
      if (e.code === 'auth/user-not-found') return null;
      throw e;
    });
    const user = existing
      ? await auth.updateUser(existing.uid, { password: PASSWORD, emailVerified: true })
      : await auth.createUser({ email, password: PASSWORD, displayName, emailVerified: true });
    await auth.setCustomUserClaims(user.uid, { role });
    await db.collection('users').doc(user.uid).set({
      uid: user.uid, email, displayName, role, status: 'active', updatedAt: FieldValue.serverTimestamp(),
    }, { merge: true });
    console.log(`${existing ? 'updated' : 'created'}  ${email}  (${role})`);
  }
  console.log(`Done: ${ACCOUNTS.length} Firebase users in ${projectId} (password ${PASSWORD}).`);
}

main().catch((e) => {
  console.error(e.message || e);
  process.exit(1);
});
