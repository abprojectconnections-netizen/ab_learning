-- Demo data for the MAIN local accounts (*@ablearning.co, created by SEED_DEV)
-- so every menu of every role has 20-30 rows when you sign in with them.
-- LOCAL and TEST only (applied by `ab-seed` / `go run ./cmd/seed` after
-- demo_data.sql). It reuses the demo.*@example.test learners, courses and
-- companies, and is applied at most once (the tool skips it when the course
-- slug main-course-01 exists). It runs inside one transaction and never
-- deletes or updates rows it did not create, except the counters
-- (student_count, rating, employee_count) of the courses/organization it fills.

START TRANSACTION;
SET @pw = '{{PASSWORD_HASH}}';

CREATE TEMPORARY TABLE IF NOT EXISTS mseq (n INT PRIMARY KEY);
INSERT IGNORE INTO mseq VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10),(11),(12),(13),(14),(15),(16),(17),(18),(19),(20),(21),(22),(23),(24),(25),(26),(27),(28),(29),(30);
CREATE TEMPORARY TABLE IF NOT EXISTS mk (n INT PRIMARY KEY);
INSERT IGNORE INTO mk VALUES (1),(2),(3);

SET @learner  = (SELECT id FROM users WHERE email = 'learner@ablearning.co');
SET @instr_u  = (SELECT id FROM users WHERE email = 'instructor@ablearning.co');
SET @instr    = (SELECT id FROM instructors WHERE user_id = @instr_u);
SET @corp_a   = (SELECT id FROM users WHERE email = 'corpadmin@ablearning.co');
SET @corp_m   = (SELECT id FROM users WHERE email = 'corpmanager@ablearning.co');
SET @emp_u    = (SELECT id FROM users WHERE email = 'employer@ablearning.co');
SET @emp      = (SELECT id FROM employers WHERE user_id = @emp_u);
SET @admin    = (SELECT id FROM users WHERE email = 'admin@ablearning.co');
SET @super    = (SELECT id FROM users WHERE email = 'superadmin@ablearning.co');
SET @org      = (SELECT organization_id FROM organization_users WHERE user_id = @corp_a ORDER BY id LIMIT 1);

-- ============================================ instructor@ablearning.co
-- 24 courses: 18 published, 3 pending review, 3 draft.
INSERT INTO courses (instructor_id, category_id, title, slug, description, level, language,
                     price, duration_minutes, status, published_at, created_at)
SELECT @instr, c.id,
       ELT(s.n, 'Flutter ขั้นสูงสำหรับงานจริง', 'Go Microservices ตั้งแต่ศูนย์', 'MySQL Performance Tuning',
                'Clean Architecture ใน Flutter', 'REST API Design ที่ดี', 'Docker สำหรับนักพัฒนา',
                'Kubernetes เบื้องต้น', 'Firebase Authentication เชิงลึก', 'Testing ใน Go และ Flutter',
                'CI/CD ด้วย GitHub Actions', 'ออกแบบฐานข้อมูลเชิงสัมพันธ์', 'Riverpod State Management',
                'Security พื้นฐานสำหรับ Web API', 'Payment Integration ด้วย Stripe', 'Observability และ Logging',
                'Dart สำหรับมือใหม่', 'UI/UX สำหรับนักพัฒนา', 'System Design สัมภาษณ์งาน',
                'GraphQL กับ Go', 'Redis และ Caching', 'Clean Code ภาษาไทย',
                'Flutter Web Production', 'gRPC เบื้องต้น', 'Cloud Run Deployment'),
       CONCAT('main-course-', LPAD(s.n, 2, '0')),
       'คอร์สตัวอย่างของผู้สอนหลัก พร้อมบทเรียน แบบทดสอบ และใบประกาศนียบัตร',
       ELT((s.n MOD 3) + 1, 'beginner', 'intermediate', 'advanced'), 'th',
       ELT((s.n MOD 6) + 1, 0, 490, 990, 1290, 1590, 1990), 150 + s.n * 10,
       CASE WHEN s.n <= 18 THEN 'published' WHEN s.n <= 21 THEN 'pending_review' ELSE 'draft' END,
       IF(s.n <= 18, NOW() - INTERVAL (120 - s.n) DAY, NULL),
       NOW() - INTERVAL (150 - s.n) DAY
FROM mseq s
JOIN categories c ON c.slug = CONCAT('demo-category-', LPAD(((s.n - 1) MOD 15) + 1, 2, '0'))
WHERE s.n <= 24;

INSERT INTO course_sections (course_id, title, sort_order)
SELECT c.id, ELT(k.n, 'เริ่มต้น', 'ลงมือทำ'), k.n
FROM courses c JOIN mk k ON k.n <= 2
WHERE c.slug LIKE 'main-course-%';

INSERT INTO lessons (section_id, title, type, duration_seconds, sort_order, is_preview)
SELECT sec.id, CONCAT('บทที่ ', sec.sort_order, '.', k.n), 'video', 420 + k.n * 120, k.n,
       IF(sec.sort_order = 1 AND k.n = 1, 1, 0)
FROM course_sections sec
JOIN courses c ON c.id = sec.course_id AND c.slug LIKE 'main-course-%'
JOIN mk k;

INSERT INTO quizzes (course_id, title, pass_score_pct)
SELECT c.id, CONCAT('แบบทดสอบ: ', c.title), 70 FROM courses c
WHERE c.slug LIKE 'main-course-%' AND c.status = 'published';

INSERT INTO quiz_questions (quiz_id, question, choices, correct_choice, skill_tag, sort_order)
SELECT q.id, CONCAT('คำถามข้อ ', k.n, ' ของ ', c.title),
       JSON_ARRAY(JSON_OBJECT('id','a','text','ตัวเลือก ก'), JSON_OBJECT('id','b','text','ตัวเลือก ข'),
                  JSON_OBJECT('id','c','text','ตัวเลือก ค')),
       ELT(k.n, 'a', 'b', 'c'), 'General', k.n
FROM quizzes q JOIN courses c ON c.id = q.course_id AND c.slug LIKE 'main-course-%' JOIN mk k;

-- Demo learners buy two published courses each (sales, students, reviews).
INSERT IGNORE INTO enrollments (user_id, course_id, progress_pct, status, enrolled_at, completed_at)
SELECT u.id, c.id, IF(k.n = 1, 100, 35 + s.n), IF(k.n = 1, 'completed', 'in_progress'),
       NOW() - INTERVAL (s.n * 2 + k.n) DAY, IF(k.n = 1, NOW() - INTERVAL s.n DAY, NULL)
FROM mseq s
JOIN mk k ON k.n <= 2 AND s.n <= 25
JOIN users u ON u.email = CONCAT('demo.learner', LPAD(s.n, 2, '0'), '@example.test')
JOIN courses c ON c.slug = CONCAT('main-course-', LPAD(((s.n + k.n * 7) MOD 18) + 1, 2, '0'));

-- ================================================ learner@ablearning.co
-- 12 of the instructor's courses + 8 demo courses; 8 completed.
INSERT IGNORE INTO enrollments (user_id, course_id, progress_pct, status, enrolled_at, completed_at)
SELECT @learner, c.id, IF(s.n <= 8, 100, 10 + s.n * 4), IF(s.n <= 8, 'completed', 'in_progress'),
       NOW() - INTERVAL (90 - s.n * 3) DAY, IF(s.n <= 8, NOW() - INTERVAL (60 - s.n * 3) DAY, NULL)
FROM mseq s
JOIN courses c ON c.slug = IF(s.n <= 12, CONCAT('main-course-', LPAD(s.n, 2, '0')),
                                         CONCAT('demo-course-', LPAD(s.n - 12, 2, '0')))
WHERE s.n <= 20;

-- Progress: every lesson of completed courses, the first lessons of the rest.
INSERT IGNORE INTO lesson_progress (enrollment_id, lesson_id, status, watched_seconds, completed_at)
SELECT e.id, l.id, 'completed', l.duration_seconds, NOW() - INTERVAL 5 DAY
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND (c.slug LIKE 'main-course-%' OR c.slug LIKE 'demo-course-%')
JOIN course_sections sec ON sec.course_id = c.id
JOIN lessons l ON l.section_id = sec.id
WHERE e.user_id = @learner AND (e.status = 'completed' OR sec.sort_order = 1);

INSERT IGNORE INTO lesson_progress (enrollment_id, lesson_id, status, watched_seconds, completed_at)
SELECT e.id, fl.lid, 'completed', 600, NOW() - INTERVAL 3 DAY
FROM enrollments e
JOIN users u ON u.id = e.user_id AND u.email LIKE 'demo.learner%@example.test'
JOIN courses c ON c.id = e.course_id AND c.slug LIKE 'main-course-%'
JOIN (SELECT sec.course_id, MIN(l.id) AS lid
      FROM lessons l JOIN course_sections sec ON sec.id = l.section_id GROUP BY sec.course_id) fl
  ON fl.course_id = e.course_id;

INSERT IGNORE INTO certificates (enrollment_id, certificate_code, issued_at)
SELECT e.id, CONCAT('AB-CERT-', LPAD(e.id, 6, '0')), COALESCE(e.completed_at, NOW())
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND (c.slug LIKE 'main-course-%' OR c.slug LIKE 'demo-course-%')
WHERE e.status = 'completed'
  AND (e.user_id = @learner OR c.slug LIKE 'main-course-%');

INSERT INTO quiz_attempts (quiz_id, user_id, answers, score_pct, passed, skill_breakdown, attempted_at)
SELECT q.id, e.user_id, JSON_OBJECT('1','a','2','b','3','c'), 70 + (e.id MOD 4) * 10, 1,
       JSON_OBJECT('General', 70 + (e.id MOD 4) * 10), COALESCE(e.completed_at, NOW())
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND (c.slug LIKE 'main-course-%' OR c.slug LIKE 'demo-course-%')
JOIN quizzes q ON q.course_id = e.course_id
WHERE e.status = 'completed' AND (e.user_id = @learner OR c.slug LIKE 'main-course-%');

INSERT IGNORE INTO reviews (course_id, user_id, rating, comment)
SELECT e.course_id, e.user_id, 3 + (e.id MOD 3),
       ELT((e.id MOD 5) + 1, 'เนื้อหาเข้าใจง่าย นำไปใช้ได้จริง', 'ผู้สอนอธิบายดีมาก', 'คุ้มค่ากับราคา',
                             'อยากให้มีแบบฝึกหัดเพิ่ม', 'ตัวอย่างครบถ้วน')
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND (c.slug LIKE 'main-course-%' OR c.slug LIKE 'demo-course-%')
WHERE e.status = 'completed' AND (e.user_id = @learner OR c.slug LIKE 'main-course-%');

-- Orders + SANDBOX payments for every paid enrollment created above. Some are
-- paid today (admin "sales today"); a few are pending or refunded.
INSERT INTO orders (order_code, user_id, subtotal, discount_total, grand_total, status, created_at)
SELECT CONCAT('AB-ORD-', LPAD(e.id, 6, '0')), e.user_id, c.price, 0, c.price,
       CASE WHEN e.id MOD 17 = 0 THEN 'refunded' ELSE 'paid' END,
       IF(e.id MOD 6 = 0, UTC_TIMESTAMP() - INTERVAL 1 MINUTE, e.enrolled_at)
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.price > 0
WHERE (c.slug LIKE 'main-course-%' OR (c.slug LIKE 'demo-course-%' AND e.user_id = @learner))
  AND NOT EXISTS (SELECT 1 FROM order_items oi JOIN orders o2 ON o2.id = oi.order_id
                  WHERE oi.course_id = e.course_id AND o2.user_id = e.user_id);

INSERT INTO order_items (order_id, course_id, price)
SELECT o.id, e.course_id, o.grand_total
FROM orders o JOIN enrollments e ON o.order_code = CONCAT('AB-ORD-', LPAD(e.id, 6, '0'))
WHERE o.order_code LIKE 'AB-ORD-%';

INSERT INTO payments (order_id, method, provider_ref, amount, status, paid_at)
SELECT o.id, ELT((o.id MOD 3) + 1, 'promptpay', 'card', 'stripe'), CONCAT('sandbox_', o.order_code),
       o.grand_total, 'success', o.created_at
FROM orders o WHERE o.order_code LIKE 'AB-ORD-%';

INSERT INTO refunds (payment_id, amount, reason, status, processed_by)
SELECT p.id, p.amount, 'ผู้เรียนขอคืนเงิน (ตัวอย่าง)', 'processed', @admin
FROM payments p JOIN orders o ON o.id = p.order_id
WHERE o.order_code LIKE 'AB-ORD-%' AND o.status = 'refunded';

-- Two open orders waiting for payment (order history / admin payments).
INSERT INTO orders (order_code, user_id, subtotal, discount_total, grand_total, status, created_at)
SELECT CONCAT('AB-PEND-', s.n), @learner, c.price, 0, c.price, 'pending', NOW() - INTERVAL s.n HOUR
FROM mseq s JOIN courses c ON c.slug = CONCAT('main-course-', LPAD(12 + s.n, 2, '0'))
WHERE s.n <= 2 AND c.price > 0;
INSERT INTO order_items (order_id, course_id, price)
SELECT o.id, c.id, o.grand_total
FROM orders o JOIN mseq s ON o.order_code = CONCAT('AB-PEND-', s.n)
JOIN courses c ON c.slug = CONCAT('main-course-', LPAD(12 + s.n, 2, '0'));
INSERT INTO payments (order_id, method, provider_ref, amount, status)
SELECT o.id, 'promptpay', CONCAT('sandbox_', o.order_code), o.grand_total, 'pending'
FROM orders o WHERE o.order_code LIKE 'AB-PEND-%';

-- Payout history for the instructor: 12 more months (4 exist already).
INSERT INTO creator_payouts (instructor_id, period_start, period_end, gross_amount, platform_fee, net_amount, status, paid_at)
SELECT @instr,
       DATE_FORMAT(CURDATE() - INTERVAL (s.n + 4) MONTH, '%Y-%m-01'),
       LAST_DAY(CURDATE() - INTERVAL (s.n + 4) MONTH),
       12000 + s.n * 850, (12000 + s.n * 850) * 0.2, (12000 + s.n * 850) * 0.8,
       IF(s.n <= 2, 'pending', 'paid'),
       IF(s.n <= 2, NULL, LAST_DAY(CURDATE() - INTERVAL (s.n + 4) MONTH) + INTERVAL 5 DAY)
FROM mseq s WHERE s.n <= 12;

UPDATE courses c
SET c.student_count = (SELECT COUNT(*) FROM enrollments e WHERE e.course_id = c.id),
    c.rating_count  = (SELECT COUNT(*) FROM reviews r WHERE r.course_id = c.id),
    c.rating_avg    = COALESCE((SELECT AVG(r.rating) FROM reviews r WHERE r.course_id = c.id), 0)
WHERE c.slug LIKE 'main-course-%' OR c.slug LIKE 'demo-course-%';

-- =========================================== corporate (Acme Co., Ltd.)
-- 25 employees, 15 learning paths with courses, assignments with progress.
INSERT IGNORE INTO organization_users (organization_id, user_id, department, role_in_org, status)
SELECT @org, u.id, ELT((s.n MOD 5) + 1, 'Engineering', 'Sales', 'Operations', 'HR', 'Marketing'),
       'employee', IF(s.n MOD 12 = 0, 'inactive', 'active')
FROM mseq s JOIN users u ON u.email = CONCAT('demo.learner', LPAD(s.n, 2, '0'), '@example.test')
WHERE s.n <= 25 AND @org IS NOT NULL;

INSERT INTO learning_paths (organization_id, name, goal, deadline, status)
SELECT @org,
       ELT(s.n, 'Onboarding นักพัฒนาใหม่', 'Backend ด้วย Go', 'Mobile ด้วย Flutter', 'Data พื้นฐาน',
                'Cloud & DevOps', 'Security Awareness', 'ทักษะผู้นำทีม', 'การขายเชิงที่ปรึกษา',
                'บริการลูกค้า', 'Product Management', 'QA Automation', 'ภาษาอังกฤษเพื่อการทำงาน',
                'ออกแบบ UX', 'API Design', 'ทบทวนประจำปี'),
       'พัฒนาทักษะพนักงานตามแผนประจำไตรมาส', CURDATE() + INTERVAL (15 + s.n * 6) DAY,
       CASE WHEN s.n = 14 THEN 'draft' WHEN s.n = 15 THEN 'archived' ELSE 'active' END
FROM mseq s WHERE s.n <= 15 AND @org IS NOT NULL;

INSERT IGNORE INTO learning_path_courses (learning_path_id, course_id)
SELECT lp.id, c.id
FROM learning_paths lp
JOIN mk k
JOIN courses c ON c.slug = CONCAT('main-course-', LPAD(((lp.id + k.n * 5) MOD 18) + 1, 2, '0'))
WHERE lp.organization_id = @org AND lp.goal = 'พัฒนาทักษะพนักงานตามแผนประจำไตรมาส';

INSERT IGNORE INTO learning_path_assignments (learning_path_id, organization_user_id, progress_pct)
SELECT lp.id, ou.id, (ou.id * 13 + lp.id * 7) MOD 101
FROM learning_paths lp
JOIN organization_users ou ON ou.organization_id = lp.organization_id AND ou.role_in_org = 'employee'
WHERE lp.organization_id = @org AND lp.status = 'active' AND (ou.id + lp.id) MOD 3 = 0;

UPDATE organizations o
SET o.employee_count = (SELECT COUNT(*) FROM organization_users ou WHERE ou.organization_id = o.id)
WHERE o.id = @org;

-- ============================================== employer@ablearning.co
-- 22 jobs and 1-2 applications per open job from demo learners.
INSERT INTO jobs (employer_id, title, description, requirements, skill_tags, location, is_remote,
                  salary_min, salary_max, employment_type, status, created_at)
SELECT @emp,
       ELT(s.n, 'Senior Flutter Developer', 'Go Backend Engineer', 'Data Analyst', 'DevOps Engineer',
                'QA Engineer', 'Product Designer', 'Technical Writer', 'Mobile Tech Lead',
                'Junior Backend Developer', 'Site Reliability Engineer', 'Data Engineer', 'Security Engineer',
                'Frontend Developer', 'Scrum Master', 'Customer Success', 'Sales Engineer',
                'Machine Learning Engineer', 'Database Administrator', 'Cloud Architect', 'IT Support',
                'Business Analyst', 'Intern Software Engineer'),
       'ร่วมทีมพัฒนาแพลตฟอร์มการเรียนรู้ออนไลน์', 'ประสบการณ์ที่เกี่ยวข้อง 1-5 ปี',
       JSON_ARRAY(ELT((s.n MOD 4) + 1, 'Flutter', 'Go', 'SQL', 'Cloud'), 'Git'),
       ELT((s.n MOD 4) + 1, 'กรุงเทพฯ', 'เชียงใหม่', 'ขอนแก่น', 'Remote'), s.n MOD 2,
       25000 + s.n * 1500, 45000 + s.n * 2500,
       ELT((s.n MOD 4) + 1, 'full_time', 'part_time', 'contract', 'internship'),
       IF(s.n MOD 7 = 0, 'closed', 'open'), NOW() - INTERVAL (s.n * 2) DAY
FROM mseq s WHERE s.n <= 22 AND @emp IS NOT NULL;

INSERT IGNORE INTO job_applications (job_id, user_id, portfolio_id, match_score, status, applied_at)
SELECT j.id, u.id, p.id, 55 + ((j.id + s.n) MOD 45),
       ELT(((j.id + s.n) MOD 5) + 1, 'submitted', 'reviewed', 'shortlisted', 'rejected', 'hired'),
       NOW() - INTERVAL ((j.id + s.n) MOD 20) DAY
FROM jobs j
JOIN mseq s ON s.n <= 25 AND (j.id + s.n) MOD 9 IN (0, 4)
JOIN users u ON u.email = CONCAT('demo.learner', LPAD(s.n, 2, '0'), '@example.test')
JOIN portfolios p ON p.user_id = u.id
WHERE j.employer_id = @emp;

-- learner@ablearning.co applies to 8 open jobs (My applications).
INSERT IGNORE INTO job_applications (job_id, user_id, portfolio_id, match_score, status, applied_at)
SELECT j.id, @learner, p.id, 70 + (j.id MOD 25),
       ELT((j.id MOD 4) + 1, 'submitted', 'reviewed', 'shortlisted', 'hired'), NOW() - INTERVAL (j.id MOD 15) DAY
FROM jobs j JOIN portfolios p ON p.user_id = @learner
WHERE j.employer_id = @emp AND j.status = 'open'
ORDER BY j.id LIMIT 8;

-- ============================================================== admin
-- Instructor applications waiting for approval.
INSERT INTO users (role_id, email, password_hash, status, created_at)
SELECT r.id, CONCAT('applicant.instructor', s.n, '@example.test'), @pw, 'active', NOW() - INTERVAL s.n DAY
FROM mseq s JOIN roles r ON r.code = 'INSTRUCTOR'
WHERE s.n <= 8;
INSERT INTO profiles (user_id, first_name, last_name, title, location)
SELECT u.id, CONCAT('ผู้สมัคร', RIGHT(SUBSTRING_INDEX(u.email, '@', 1), 1)), 'ผู้สอน', 'Instructor applicant', 'Bangkok'
FROM users u WHERE u.email LIKE 'applicant.instructor%@example.test';
INSERT INTO instructors (user_id, headline, expertise, verified_at)
SELECT u.id, 'ขอเป็นผู้สอน (รออนุมัติ)', JSON_ARRAY('Flutter', 'Go'), NULL
FROM users u WHERE u.email LIKE 'applicant.instructor%@example.test';

INSERT INTO audit_logs (actor_id, action, target_type, target_id, metadata, created_at)
SELECT IF(s.n MOD 4 = 0, @super, @admin),
       ELT((s.n MOD 6) + 1, 'course.approve', 'course.reject', 'user.suspend', 'user.role_change',
                            'payment.refund', 'payout.approve'),
       ELT((s.n MOD 6) + 1, 'course', 'course', 'user', 'user', 'payment', 'payout'),
       s.n, JSON_OBJECT('demo', TRUE, 'note', 'ตัวอย่างบันทึกการใช้งาน'), NOW() - INTERVAL (s.n * 5) HOUR
FROM mseq s WHERE s.n <= 30;

INSERT INTO reports (reporter_id, target_type, target_id, reason, status)
SELECT u.id, 'course', c.id,
       ELT((s.n MOD 3) + 1, 'เนื้อหาไม่ตรงกับคำอธิบาย', 'วิดีโอเล่นไม่ได้', 'ข้อมูลล้าสมัย'),
       ELT((s.n MOD 3) + 1, 'open', 'reviewed', 'dismissed')
FROM mseq s
JOIN users u ON u.email = CONCAT('demo.learner', LPAD(s.n, 2, '0'), '@example.test')
JOIN courses c ON c.slug = CONCAT('main-course-', LPAD(s.n, 2, '0'))
WHERE s.n <= 10;

-- ====================================== notifications for every account
INSERT INTO notifications (user_id, type, title, body, is_read, created_at)
SELECT a.uid, a.type,
       CONCAT(a.title, ' #', s.n), a.body, IF(s.n > 5, 1, 0), NOW() - INTERVAL (s.n * 7) HOUR
FROM mseq s
JOIN (
  SELECT @learner AS uid, 'course_update' AS type, 'มีบทเรียนใหม่ในคอร์สของคุณ' AS title, 'เข้าไปเรียนต่อได้เลย' AS body
  UNION ALL SELECT @instr_u, 'sale', 'มีผู้ซื้อคอร์สของคุณ', 'ยอดขายใหม่ถูกบันทึกแล้ว'
  UNION ALL SELECT @corp_a, 'org_progress', 'รายงานความคืบหน้าพนักงาน', 'ดูสรุปประจำสัปดาห์ได้ที่แดชบอร์ด'
  UNION ALL SELECT @corp_m, 'team_progress', 'ทีมของคุณมีความคืบหน้า', 'สมาชิกในทีมเรียนจบบทเรียนใหม่'
  UNION ALL SELECT @emp_u, 'application', 'มีผู้สมัครงานใหม่', 'ตรวจสอบใบสมัครได้ที่หน้าผู้สมัคร'
  UNION ALL SELECT @admin, 'admin_task', 'มีรายการรออนุมัติ', 'คอร์สหรือผู้สอนรอการตรวจสอบ'
  UNION ALL SELECT @super, 'admin_task', 'สรุประบบประจำวัน', 'ยอดขายและผู้ใช้ใหม่วันนี้'
) a ON a.uid IS NOT NULL
WHERE s.n <= 20;

COMMIT;
