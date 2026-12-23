-- 009: course Q&A. Questions reuse community_posts (course_tag_id = the
-- course) and answers reuse comments; both tables have existed since 001 but
-- nothing used them.
--
-- Additive only: adds indexes and a permission, changes no data.

-- A course's questions, newest first, and an instructor's inbox.
CREATE INDEX idx_posts_course_created ON community_posts (course_tag_id, id);

-- Answers of a question in order, and the "answered by the instructor" check.
CREATE INDEX idx_comments_post_user ON comments (post_id, user_id, id);

INSERT IGNORE INTO permissions (code, description) VALUES
  ('discussion.moderate', 'Delete any course question or answer');

INSERT IGNORE INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.code IN ('ADMIN', 'SUPER_ADMIN') AND p.code = 'discussion.moderate';
