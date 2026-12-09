-- 007: permissions for the admin payouts and categories tabs, and the
-- payouts.min_amount setting read by instructor payouts.
--
-- Additive only: INSERT IGNORE never overwrites rows an administrator has
-- changed, and no table is altered or dropped. The grants reproduce what the
-- ADMIN role could already do before routes were permission-checked, so
-- nobody loses access by upgrading.

INSERT IGNORE INTO permissions (code, description) VALUES
  ('payout.manage',   'View instructor payout requests and mark them paid'),
  ('category.manage', 'Create, edit and delete course categories');

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.code IN ('ADMIN', 'SUPER_ADMIN') AND p.code IN ('payout.manage', 'category.manage');

INSERT IGNORE INTO app_settings (setting_key, setting_value, description) VALUES
  ('payouts.min_amount', '500', 'Minimum amount an instructor can request as a payout (THB)');
