-- 004: learning paths get a publication status so an organization can draft
-- a path before employees see it, and archive it later. Additive only:
-- existing paths become 'active', which is how they behaved before.
ALTER TABLE learning_paths
  ADD COLUMN status ENUM('draft','active','archived') NOT NULL DEFAULT 'active' AFTER deadline;
