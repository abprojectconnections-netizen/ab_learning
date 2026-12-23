-- 010: content reports. The reports table has existed since 001 but nothing
-- wrote to it or closed it; this records who closed a report, when and why.
--
-- Additive only: adds nullable columns, an index and a permission. Existing
-- reports stay as they are (open).

ALTER TABLE reports
  ADD COLUMN reviewed_by BIGINT UNSIGNED NULL,
  ADD COLUMN reviewed_at DATETIME NULL,
  ADD COLUMN review_note VARCHAR(500) NULL,
  ADD CONSTRAINT fk_reports_reviewed_by FOREIGN KEY (reviewed_by) REFERENCES users(id) ON DELETE SET NULL;

-- The admin queue (open first, newest first) and "already reported?" checks.
CREATE INDEX idx_reports_status ON reports (status, id);
CREATE INDEX idx_reports_target ON reports (target_type, target_id, status);

INSERT IGNORE INTO permissions (code, description) VALUES
  ('report.manage', 'Review content reports and remove reported questions or answers');

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.code IN ('ADMIN', 'SUPER_ADMIN') AND p.code = 'report.manage';
