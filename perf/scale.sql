-- Synthetic volume for local performance tests. Run ONLY against a throwaway
-- database (perf/seed-perf.sh refuses any database whose name does not end in
-- _perf). Adds, on top of the dev seed:
--   50,000 learners · 200 instructors · 5,000 courses (4,000 published)
--   15,000 sections · 75,000 lessons · 300,000 enrollments
--   150,000 orders + items + payments · 100,000 reviews
-- Every generated account uses the dev seed's password hash.
SET SESSION cte_max_recursion_depth = 1000000;
SET @pw := (SELECT password_hash FROM users WHERE email = 'learner@ablearning.co');
SET @learner := (SELECT id FROM roles WHERE code = 'LEARNER');
SET @instr := (SELECT id FROM roles WHERE code = 'INSTRUCTOR');

DROP TEMPORARY TABLE IF EXISTS seq;
CREATE TEMPORARY TABLE seq (n INT UNSIGNED PRIMARY KEY);
INSERT INTO seq WITH RECURSIVE s(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM s WHERE n < 300000) SELECT n FROM s;

INSERT INTO users (role_id, email, password_hash, status, email_verified_at)
SELECT @learner, CONCAT('perf.learner', n, '@example.test'), @pw, 'active', NOW() FROM seq WHERE n <= 50000;
INSERT INTO users (role_id, email, password_hash, status, email_verified_at)
SELECT @instr, CONCAT('perf.instructor', n, '@example.test'), @pw, 'active', NOW() FROM seq WHERE n <= 200;
INSERT INTO profiles (user_id, first_name, last_name)
SELECT id, CONCAT('Perf', id), 'Tester' FROM users WHERE email LIKE 'perf.%@example.test';
INSERT INTO instructors (user_id, headline, verified_at)
SELECT id, 'Perf instructor', NOW() FROM users WHERE email LIKE 'perf.instructor%@example.test';

DROP TEMPORARY TABLE IF EXISTS ids;
CREATE TEMPORARY TABLE ids AS
SELECT (SELECT MIN(id) FROM users WHERE email LIKE 'perf.learner%') AS l0,
       (SELECT MIN(id) FROM instructors WHERE headline = 'Perf instructor') AS i0,
       (SELECT COUNT(*) FROM categories) AS ncat, (SELECT MIN(id) FROM categories) AS c0;

INSERT INTO courses (instructor_id, category_id, title, slug, description, level, price, discount_price,
                     rating_avg, rating_count, student_count, status, published_at, created_at)
SELECT i0 + (n % 200), c0 + (n % ncat), CONCAT('Perf course ', n, ' ', ELT(1 + n % 5, 'Go', 'Flutter', 'SQL', 'Design', 'Marketing')),
       CONCAT('perf-course-', n), CONCAT('Synthetic course number ', n, ' for load tests.'),
       ELT(1 + n % 3, 'beginner', 'intermediate', 'advanced'), 190 + (n % 20) * 100, IF(n % 4 = 0, 99 + (n % 10) * 50, NULL),
       3 + (n % 20) / 10, n % 300, n % 2000, IF(n % 5 = 0, 'draft', 'published'),
       IF(n % 5 = 0, NULL, NOW() - INTERVAL (n % 700) DAY), NOW() - INTERVAL (n % 700) DAY
FROM seq, ids WHERE n <= 5000;

DROP TEMPORARY TABLE IF EXISTS pc;
CREATE TEMPORARY TABLE pc (k INT UNSIGNED AUTO_INCREMENT PRIMARY KEY, id BIGINT UNSIGNED, price DECIMAL(10,2))
SELECT NULL AS k, id, COALESCE(discount_price, price) AS price FROM courses WHERE slug LIKE 'perf-course-%' AND status = 'published';
SET @npc := (SELECT COUNT(*) FROM pc);

INSERT INTO course_sections (course_id, title, sort_order)
SELECT c.id, CONCAT('Section ', s.n), s.n FROM courses c JOIN seq s ON s.n <= 3 WHERE c.slug LIKE 'perf-course-%';
INSERT INTO lessons (section_id, title, type, video_url, duration_seconds, sort_order, is_preview)
SELECT cs.id, CONCAT('Lesson ', s.n), 'video', '/uploads/videos/perf.mp4', 300, s.n, s.n = 1 AND cs.sort_order = 1
FROM course_sections cs JOIN courses c ON c.id = cs.course_id JOIN seq s ON s.n <= 5 WHERE c.slug LIKE 'perf-course-%';

-- 300k enrollments: learner n gets 6 distinct published courses.
INSERT IGNORE INTO enrollments (user_id, course_id, progress_pct, status, enrolled_at)
SELECT ids.l0 + (s.n - 1) % 50000, pc.id, (s.n * 7) % 101, IF((s.n * 7) % 101 = 100, 'completed', 'in_progress'),
       NOW() - INTERVAL (s.n % 365) DAY
FROM seq s, ids, pc WHERE pc.k = 1 + ((FLOOR((s.n - 1) / 50000) * 997 + (s.n - 1) % 50000) % @npc);

-- 150k paid orders, one course each (first 3 enrollments of every learner).
INSERT INTO orders (order_code, user_id, subtotal, grand_total, status, created_at)
SELECT CONCAT('PERF-', s.n), ids.l0 + (s.n - 1) % 50000, pc.price, pc.price, IF(s.n % 50 = 0, 'refunded', 'paid'),
       NOW() - INTERVAL (s.n % 365) DAY
FROM seq s, ids, pc WHERE s.n <= 150000 AND pc.k = 1 + ((FLOOR((s.n - 1) / 50000) * 997 + (s.n - 1) % 50000) % @npc);
INSERT INTO order_items (order_id, course_id, price)
SELECT o.id, pc.id, o.grand_total FROM orders o
JOIN seq s ON o.order_code = CONCAT('PERF-', s.n), ids, pc
WHERE pc.k = 1 + ((FLOOR((s.n - 1) / 50000) * 997 + (s.n - 1) % 50000) % @npc);
INSERT INTO payments (order_id, method, amount, status, paid_at)
SELECT id, ELT(1 + id % 3, 'card', 'promptpay', 'stripe'), grand_total, 'success', created_at FROM orders WHERE order_code LIKE 'PERF-%';

INSERT IGNORE INTO reviews (course_id, user_id, rating, comment, created_at)
SELECT e.course_id, e.user_id, 1 + e.id % 5, 'Synthetic review', e.enrolled_at FROM enrollments e
JOIN users u ON u.id = e.user_id WHERE u.email LIKE 'perf.learner%' AND e.id % 3 = 0;

UPDATE courses c JOIN (SELECT course_id, COUNT(*) n, AVG(rating) a FROM reviews GROUP BY course_id) r ON r.course_id = c.id
SET c.rating_count = r.n, c.rating_avg = r.a WHERE c.slug LIKE 'perf-course-%';
UPDATE courses c JOIN (SELECT course_id, COUNT(*) n FROM enrollments GROUP BY course_id) e ON e.course_id = c.id
SET c.student_count = e.n WHERE c.slug LIKE 'perf-course-%';

ANALYZE TABLE users, courses, course_sections, lessons, enrollments, orders, order_items, payments, reviews;
SELECT (SELECT COUNT(*) FROM users) users, (SELECT COUNT(*) FROM courses) courses, (SELECT COUNT(*) FROM lessons) lessons,
       (SELECT COUNT(*) FROM enrollments) enrollments, (SELECT COUNT(*) FROM orders) orders, (SELECT COUNT(*) FROM reviews) reviews;
