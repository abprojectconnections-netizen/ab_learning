#!/usr/bin/env sh
# End-to-end check of notifications, orders, reviews and the admin audit log
# against a running API seeded with demo data (local/test only).
# Usage: BASE_URL=... COURSE_A=<id of demo-course-01> COURSE_B=<id of demo-course-02> \
#        COURSE_X=<id of a course demo.learner01 is NOT enrolled in> sh scripts/api-flow.sh
set -eu

BASE_URL="${BASE_URL:-http://127.0.0.1:8080/api/v1}"
COURSE_A="${COURSE_A:?set COURSE_A}"
COURSE_B="${COURSE_B:?set COURSE_B}"
COURSE_X="${COURSE_X:?set COURSE_X}"
PW="${DEMO_PASSWORD:-Password123!}"
BODY="$(mktemp)"

# call METHOD PATH [TOKEN] [JSON]  -> prints the HTTP status; body in $BODY
call() {
  if [ -n "${4:-}" ]; then
    curl -sS -o "$BODY" -w '%{http_code}' -X "$1" "$BASE_URL$2" -H 'Content-Type: application/json' ${3:+-H "Authorization: Bearer $3"} -d "$4"
  else
    curl -sS -o "$BODY" -w '%{http_code}' -X "$1" "$BASE_URL$2" ${3:+-H "Authorization: Bearer $3"}
  fi
}
jq_() { python3 -c 'import sys,json; d=json.load(open(sys.argv[1])); print(eval(sys.argv[2]))' "$BODY" "$1"; }
expect() { [ "$2" = "$3" ] && echo "ok   $1 ($2)" || { echo "FAIL $1: got '$2', want '$3'" >&2; cat "$BODY" >&2; exit 1; }; }
atleast() { [ "$2" -ge "$3" ] && echo "ok   $1 ($2)" || { echo "FAIL $1: got $2, want >= $3" >&2; cat "$BODY" >&2; exit 1; }; }
login() { call POST /auth/login "" "{\"identifier\":\"$1\",\"password\":\"$PW\"}" >/dev/null; jq_ "d['access_token']"; }

L1=$(login demo.learner01@example.test)
L2=$(login demo.learner02@example.test)
ADM=$(login demo.admin@example.test)

echo "notifications..."
expect "unauthenticated list" "$(call GET /notifications)" 401
expect "list" "$(call GET /notifications "$L1")" 200
UNREAD=$(jq_ "d['unread_count']"); atleast "has unread" "$UNREAD" 1
NID=$(jq_ "d['items'][0]['id']")
expect "mark read" "$(call POST /notifications/$NID/read "$L1")" 204
expect "mark read again (idempotent)" "$(call POST /notifications/$NID/read "$L1")" 204
expect "other user's notification is 404" "$(call POST /notifications/$NID/read "$L2")" 404
expect "unknown notification is 404" "$(call POST /notifications/999999999/read "$L1")" 404
expect "read-all" "$(call POST /notifications/read-all "$L1")" 204
call GET "/notifications?unread=true" "$L1" >/dev/null; expect "no unread left" "$(jq_ "d['unread_count']")" 0

echo "orders..."
expect "orders require login" "$(call GET /orders)" 401
expect "list orders" "$(call GET /orders "$L1")" 200
atleast "learner01 orders" "$(jq_ 'len(d)')" 2
OID=$(jq_ "d[0]['id']")
expect "order detail" "$(call GET /orders/$OID "$L1")" 200
atleast "order items" "$(jq_ "len(d['items'])")" 1
expect "payment recorded" "$(jq_ "d['payment']['status']")" success
expect "other user's order is 404" "$(call GET /orders/$OID "$L2")" 404
expect "bad status filter" "$(call GET '/orders?status=bogus' "$L1")" 422
expect "status filter" "$(call GET '/orders?status=paid' "$L1")" 200

echo "reviews..."
expect "public review list" "$(call GET /courses/$COURSE_A/reviews)" 200
atleast "course has reviews" "$(jq_ "d['rating_count']")" 1
expect "review requires login" "$(call PUT /courses/$COURSE_A/reviews/me "" '{"rating":5}')" 401
expect "rating out of range" "$(call PUT /courses/$COURSE_A/reviews/me "$L1" '{"rating":9}')" 422
expect "not enrolled cannot review" "$(call PUT /courses/$COURSE_X/reviews/me "$L1" '{"rating":5,"comment":"x"}')" 403
expect "enrolled learner reviews" "$(call PUT /courses/$COURSE_A/reviews/me "$L1" '{"rating":5,"comment":"e2e review"}')" 204
call GET /courses/$COURSE_A/reviews >/dev/null
expect "review visible" "$(jq_ "any(r['comment']=='e2e review' for r in d['items'])")" True
expect "delete own review" "$(call DELETE /courses/$COURSE_A/reviews/me "$L1")" 204
expect "delete again is 404" "$(call DELETE /courses/$COURSE_A/reviews/me "$L1")" 404
expect "unknown course reviews" "$(call GET /courses/999999999/reviews)" 404

echo "admin audit log and moderation..."
expect "learner cannot read audit log" "$(call GET /admin/audit-logs "$L1")" 403
expect "admin reads audit log" "$(call GET /admin/audit-logs "$ADM")" 200
atleast "audit entries" "$(jq_ 'len(d)')" 20
expect "audit filter" "$(call GET '/admin/audit-logs?action=course.approve' "$ADM")" 200
call GET /courses/$COURSE_B/reviews >/dev/null
RID=$(jq_ "d['items'][0]['id']")
expect "learner cannot moderate" "$(call DELETE /admin/reviews/$RID "$L1")" 403
expect "admin deletes review" "$(call DELETE /admin/reviews/$RID "$ADM")" 204
expect "moderating again is 404" "$(call DELETE /admin/reviews/$RID "$ADM")" 404
call GET '/admin/audit-logs?action=review.delete' "$ADM" >/dev/null
atleast "moderation was audited" "$(jq_ 'len(d)')" 1

echo "payment reconciliation..."
expect "learner cannot reconcile" "$(call GET /admin/payments/reconciliation "$L1")" 403
expect "admin reconciles" "$(call GET /admin/payments/reconciliation "$ADM")" 200
expect "report has an issues list" "$(jq_ "isinstance(d['issues'], list) and d['total'] == len(d['issues'])")" True

echo "profile..."
expect "bio can be updated" "$(call PUT /me "$L1" '{"first_name":"Demo","last_name":"Learner","bio":"I like Go"}')" 200
expect "bio is returned" "$(jq_ "d['bio']")" "I like Go"
expect "external avatar url is refused" "$(call PUT /me "$L1" '{"first_name":"Demo","last_name":"Learner","avatar_url":"https://evil.example/a.png"}')" 422
expect "avatar upload needs a file" "$(call POST /me/avatar "$L1")" 400
echo "certificate verification..."
expect "unknown certificate code is 404" "$(call GET /certificate-verifications/AB-NOT-A-REAL-CODE)" 404

echo "media protection..."
ROOT_URL="${BASE_URL%/api/v1}"
expect "unsigned lesson video is forbidden" "$(curl -sS -o "$BODY" -w '%{http_code}' "$ROOT_URL/uploads/videos/any.mp4")" 403
expect "forged signature is forbidden" "$(curl -sS -o "$BODY" -w '%{http_code}' "$ROOT_URL/uploads/videos/any.mp4?exp=9999999999&sig=00")" 403
expect "images stay public (missing file is 404, not 403)" "$(curl -sS -o "$BODY" -w '%{http_code}' "$ROOT_URL/uploads/images/missing.png")" 404

echo "instructor revenue..."
INS=$(login demo.instructor1@example.test)
expect "learner cannot see revenue" "$(call GET /instructor/revenue/summary "$L1")" 403
expect "instructor revenue summary" "$(call GET /instructor/revenue/summary "$INS")" 200
expect "balance is never negative" "$(jq_ "d['balance'] >= 0 and d['earned'] <= d['gross']")" True
expect "instructor sales list" "$(call GET /instructor/sales "$INS")" 200
expect "payout above balance is refused" "$(call POST /instructor/payouts "$INS" '{"amount":9999999}')" 422

echo "admin privileges..."
call GET /me "$L1" >/dev/null
L1_ID=$(jq_ "d['id']")
expect "admin cannot change roles" "$(call PUT /admin/users/$L1_ID "$ADM" '{"role":"ADMIN"}')" 403
expect "admin can change a learner's status" "$(call PUT /admin/users/$L1_ID "$ADM" '{"status":"active"}')" 200
expect "sales today" "$(call GET /admin/sales/today "$ADM")" 200
expect "learner cannot read sales" "$(call GET /admin/sales/today "$L1")" 403
echo "job board..."
expect "open jobs are public" "$(call GET /jobs)" 200
JOB=$(jq_ "d[0]['id'] if d else ''")
if [ -n "$JOB" ]; then
  expect "applying needs login" "$(call POST /jobs/$JOB/apply)" 401
  first=$(call POST /jobs/$JOB/apply "$L2")
  case "$first" in 201|409) echo "ok   apply ($first)";; *) echo "FAIL apply: $first" >&2; cat "$BODY" >&2; exit 1;; esac
  expect "second application is refused" "$(call POST /jobs/$JOB/apply "$L2")" 409
  expect "my applications include it" "$(call GET /me/job-applications "$L2")" 200
  expect "applied job is listed" "$(jq_ "$JOB in d['job_ids']")" True
fi
EMP=$(login demo.employer1@example.test)
expect "learner cannot close jobs" "$(call PUT /employer/jobs/1 "$L1" '{"status":"closed"}')" 403
expect "invalid job status is refused" "$(call PUT /employer/jobs/1 "$EMP" '{"status":"archived"}')" 400

echo "super admin and payouts..."
SA=$(login superadmin@ablearning.co)
call GET /me "$SA" >/dev/null
expect "dev super admin exists" "$(jq_ "d['role']")" SUPER_ADMIN
expect "super admin can change roles" "$(call PUT /admin/users/$L1_ID "$SA" '{"role":"INSTRUCTOR"}')" 200
expect "and change them back" "$(call PUT /admin/users/$L1_ID "$SA" '{"role":"LEARNER"}')" 200
expect "learner cannot list payouts" "$(call GET /admin/payouts "$L1")" 403
expect "admin lists pending payouts" "$(call GET /admin/payouts?status=pending "$ADM")" 200
PAYOUT=$(jq_ "d[0]['id'] if d else ''")
if [ -n "$PAYOUT" ]; then
  expect "a reference is required" "$(call POST /admin/payouts/$PAYOUT/paid "$ADM" '{}')" 422
  expect "mark payout paid" "$(call POST /admin/payouts/$PAYOUT/paid "$ADM" '{"reference":"TRX-FLOW-1"}')" 200
  expect "paying twice is refused" "$(call POST /admin/payouts/$PAYOUT/paid "$ADM" '{"reference":"TRX-FLOW-2"}')" 409
fi
echo "corporate workspace..."
CA=$(login demo.corpadmin@example.test)
expect "learner is not corporate staff" "$(call GET /corporate/me "$L1")" 403
expect "corporate admin membership" "$(call GET /corporate/me "$CA")" 200
expect "membership role" "$(jq_ "d['role_in_org']")" admin
expect "draft path without courses" "$(call POST /corporate/learning-paths "$CA" '{"name":"Flow draft path","goal":"test","course_ids":[],"status":"draft"}')" 201
PATH_ID=$(jq_ "d['id']")
expect "active path needs courses" "$(call POST /corporate/learning-paths "$CA" '{"name":"No courses","course_ids":[]}')" 422
expect "archive the draft" "$(call PUT /corporate/learning-paths/$PATH_ID "$CA" '{"status":"archived"}')" 200
expect "invalid path status" "$(call PUT /corporate/learning-paths/$PATH_ID "$CA" '{"status":"published"}')" 422
expect "employee paths" "$(call GET /me/learning-paths "$L1")" 200
expect "archived path is hidden from employees" "$(jq_ "all(p['id'] != $PATH_ID for p in d)")" True

echo "public curriculum..."
expect "curriculum is public" "$(call GET /courses/$COURSE_A/curriculum)" 200
expect "paid lessons do not leak video urls" "$(jq_ "all(l['is_preview'] or not l['video_url'] for s in d for l in s['lessons'])")" True

rm -f "$BODY"
echo "api flow OK"
