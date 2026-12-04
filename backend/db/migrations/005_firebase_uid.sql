-- 005: link API accounts to Firebase Authentication users.
-- Additive only: existing rows keep firebase_uid NULL and still log in with a
-- password. A Firebase user is linked to at most one account (UNIQUE).
ALTER TABLE users
  ADD COLUMN firebase_uid VARCHAR(128) NULL AFTER phone,
  ADD UNIQUE INDEX uq_users_firebase_uid (firebase_uid);
