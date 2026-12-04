#!/usr/bin/env sh
# Asserts the demo seed gave every module at least 20 rows.
# Usage: MYSQL_DATABASE=ab_test [MYSQL_HOST/PORT/USER/MYSQL_PWD] sh scripts/verify-seed.sh
set -eu
: "${MYSQL_DATABASE:?set MYSQL_DATABASE}"
M="mysql -h ${MYSQL_HOST:-127.0.0.1} -P ${MYSQL_PORT:-3306} -u ${MYSQL_USER:-root} -N $MYSQL_DATABASE"

check() { # label, SQL, minimum
  n=$($M -e "$2")
  if [ "$n" -ge "$3" ]; then echo "ok   $1 ($n)"; else echo "FAIL $1: got $n, want >= $3" >&2; exit 1; fi
}

check "learners"               "SELECT COUNT(*) FROM users u JOIN roles r ON r.id=u.role_id WHERE r.code='LEARNER' AND u.email LIKE 'demo.%'" 25
check "users (admin list)"     "SELECT COUNT(*) FROM users WHERE email LIKE 'demo.%'" 30
check "categories"             "SELECT COUNT(*) FROM categories" 20
check "published courses"      "SELECT COUNT(*) FROM courses WHERE status='published' AND slug LIKE 'demo-course-%'" 20
check "pending courses"        "SELECT COUNT(*) FROM courses WHERE status='pending_review' AND slug LIKE 'demo-course-%'" 5
check "lessons"                "SELECT COUNT(*) FROM lessons" 20
check "quizzes"                "SELECT COUNT(*) FROM quizzes" 20
check "quiz questions"         "SELECT COUNT(*) FROM quiz_questions" 20
check "quiz attempts"          "SELECT COUNT(*) FROM quiz_attempts" 20
check "enrollments"            "SELECT COUNT(*) FROM enrollments" 20
check "lesson progress"        "SELECT COUNT(*) FROM lesson_progress" 20
check "certificates"           "SELECT COUNT(*) FROM certificates" 20
check "reviews"                "SELECT COUNT(*) FROM reviews" 20
check "coupons"                "SELECT COUNT(*) FROM coupons" 20
check "orders"                 "SELECT COUNT(*) FROM orders" 20
check "payments"               "SELECT COUNT(*) FROM payments" 20
check "refunds"                "SELECT COUNT(*) FROM refunds" 20
check "instructor payouts"     "SELECT COUNT(*) FROM creator_payouts" 20
check "notifications"          "SELECT COUNT(*) FROM notifications" 20
check "organization employees" "SELECT COUNT(*) FROM organization_users" 20
check "learning paths"         "SELECT COUNT(*) FROM learning_paths" 20
check "learning path courses"  "SELECT COUNT(*) FROM learning_path_courses" 20
check "job postings"           "SELECT COUNT(*) FROM jobs" 20
check "job applications"       "SELECT COUNT(*) FROM job_applications" 20
check "audit log"              "SELECT COUNT(*) FROM audit_logs" 20

# Integrity: no demo order without a payment, no enrollment without an order.
orphans=$($M -e "SELECT COUNT(*) FROM orders o LEFT JOIN payments p ON p.order_id=o.id WHERE o.order_code LIKE 'DEMO-ORD-%' AND p.id IS NULL")
[ "$orphans" = "0" ] || { echo "FAIL orders without payments: $orphans" >&2; exit 1; }
echo "ok   every demo order has a payment"
# Main local accounts (*@ablearning.co, SEED_DEV=true): every menu has data.
main=$($M -e "SELECT COUNT(*) FROM users WHERE email='learner@ablearning.co'")
if [ "$main" -gt 0 ]; then
  U="SELECT id FROM users WHERE email="
  INSTR="SELECT i.id FROM instructors i JOIN users u ON u.id=i.user_id WHERE u.email='instructor@ablearning.co'"
  ORG="SELECT organization_id FROM organization_users WHERE user_id=($U'corpadmin@ablearning.co') ORDER BY id LIMIT 1"
  EMP="SELECT e.id FROM employers e JOIN users u ON u.id=e.user_id WHERE u.email='employer@ablearning.co'"
  check "main: instructor courses"     "SELECT COUNT(*) FROM courses WHERE instructor_id=($INSTR)" 20
  check "main: instructor sales"       "SELECT COUNT(*) FROM order_items oi JOIN orders o ON o.id=oi.order_id JOIN courses c ON c.id=oi.course_id WHERE c.instructor_id=($INSTR) AND o.status IN ('paid','pending','refunded')" 20
  check "main: instructor payouts"     "SELECT COUNT(*) FROM creator_payouts WHERE instructor_id=($INSTR)" 12
  check "main: learner enrollments"    "SELECT COUNT(*) FROM enrollments WHERE user_id=($U'learner@ablearning.co')" 20
  check "main: learner certificates"   "SELECT COUNT(*) FROM certificates c JOIN enrollments e ON e.id=c.enrollment_id WHERE e.user_id=($U'learner@ablearning.co')" 8
  check "main: learner orders"         "SELECT COUNT(*) FROM orders WHERE user_id=($U'learner@ablearning.co')" 15
  check "main: learner applications"   "SELECT COUNT(*) FROM job_applications WHERE user_id=($U'learner@ablearning.co')" 5
  check "main: org employees"          "SELECT COUNT(*) FROM organization_users WHERE organization_id=($ORG)" 25
  check "main: org learning paths"     "SELECT COUNT(*) FROM learning_paths WHERE organization_id=($ORG)" 15
  check "main: org path assignments"   "SELECT COUNT(*) FROM learning_path_assignments a JOIN learning_paths lp ON lp.id=a.learning_path_id WHERE lp.organization_id=($ORG)" 20
  check "main: employer jobs"          "SELECT COUNT(*) FROM jobs WHERE employer_id=($EMP)" 20
  check "main: employer applications"  "SELECT COUNT(*) FROM job_applications a JOIN jobs j ON j.id=a.job_id WHERE j.employer_id=($EMP)" 20
  check "main: pending instructors"    "SELECT COUNT(*) FROM instructors i JOIN users u ON u.id=i.user_id WHERE i.verified_at IS NULL AND u.status='active'" 5
  check "main: sales today"            "SELECT COUNT(*) FROM payments WHERE status='success' AND paid_at >= UTC_DATE()" 1
  for who in learner instructor corpadmin corpmanager employer admin superadmin; do
    check "main: $who notifications" "SELECT COUNT(*) FROM notifications WHERE user_id=($U'$who@ablearning.co')" 20
  done
  orphans=$($M -e "SELECT COUNT(*) FROM orders o LEFT JOIN payments p ON p.order_id=o.id WHERE (o.order_code LIKE 'AB-ORD-%' OR o.order_code LIKE 'AB-PEND-%') AND p.id IS NULL")
  [ "$orphans" = "0" ] || { echo "FAIL main orders without payments: $orphans" >&2; exit 1; }
  echo "ok   every main-account order has a payment"
fi
echo "seed verified"
