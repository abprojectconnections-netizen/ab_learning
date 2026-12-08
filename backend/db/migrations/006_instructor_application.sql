-- 006: learners apply to become instructors through the API.
-- Additive only. An application is an instructors row with verified_at NULL;
-- approval (POST /api/v1/admin/instructors/{id}/approve) sets verified_at and
-- gives the user the INSTRUCTOR role.
ALTER TABLE instructors
  ADD COLUMN application_note TEXT NULL AFTER expertise,
  ADD COLUMN applied_at DATETIME NULL AFTER application_note;
