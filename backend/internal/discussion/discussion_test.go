package discussion

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/middleware"
	"github.com/ablearning/api/internal/security"
)

const secret = "discussion-test-secret"

type perms map[string]bool

func (p perms) RoleHasPermission(_ context.Context, role, perm string) (bool, error) {
	return p[role+"/"+perm], nil
}

func setup(t *testing.T, checker middleware.PermissionChecker) (*http.ServeMux, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet sql expectations: %v", err)
		}
		db.Close()
	})
	mux := http.NewServeMux()
	Register(mux, middleware.Guard{Secret: secret, Perms: checker}, NewRepository(db))
	return mux, mock
}

// call sends a request as user 7 with the given role ("" = anonymous).
func call(t *testing.T, mux *http.ServeMux, method, path, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		tok, err := security.IssueToken(secret, 7, role, "access", time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// expectAccess answers the access query: the course's instructor user id and
// whether user 7 is enrolled.
func expectAccess(mock sqlmock.Sqlmock, courseID, instructorUser int64, enrolled int) {
	mock.ExpectQuery(`SELECT i.user_id,.*FROM enrollments e.*FROM courses c JOIN instructors i`).
		WithArgs(int64(7), courseID).
		WillReturnRows(sqlmock.NewRows([]string{"u", "e"}).AddRow(instructorUser, enrolled))
}

var questionColumns = []string{"id", "course", "ct", "title", "content", "author", "n", "answered", "mine", "at"}

func questionRow(id int64, mine bool) *sqlmock.Rows {
	return sqlmock.NewRows(questionColumns).AddRow(id, 3, "Go 101", "How?", "Body", "Ann L", 1, true, mine, time.Now())
}

func TestValidation(t *testing.T) {
	long := strings.Repeat("ก", 201)
	for _, in := range []QuestionInput{{Title: " ", Content: "x"}, {Title: long, Content: "x"}, {Title: "t", Content: "  "}, {Title: "t", Content: strings.Repeat("a", 5001)}} {
		if err := in.Validate(); !errors.Is(err, ErrValidation) {
			t.Errorf("%q/%d chars: want validation error, got %v", in.Title, len(in.Content), err)
		}
	}
	ok := QuestionInput{Title: "  ทำไม  ", Content: " เพราะ "}
	if err := ok.Validate(); err != nil || ok.Title != "ทำไม" || ok.Content != "เพราะ" {
		t.Errorf("valid input: %v %+v", err, ok)
	}
	for _, in := range []AnswerInput{{Content: ""}, {Content: strings.Repeat("a", 5001)}} {
		if err := in.Validate(); !errors.Is(err, ErrValidation) {
			t.Errorf("answer %d chars: want validation error, got %v", len(in.Content), err)
		}
	}
}

func TestListRequiresLoginAndEnrollment(t *testing.T) {
	mux, mock := setup(t, nil)
	if rec := call(t, mux, "GET", "/api/v1/courses/3/questions", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
	expectAccess(mock, 3, 99, 0)
	if rec := call(t, mux, "GET", "/api/v1/courses/3/questions", "LEARNER", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("not enrolled: %d %s", rec.Code, rec.Body)
	}
	mock.ExpectQuery(`SELECT i.user_id`).WithArgs(int64(7), int64(4)).WillReturnError(sql.ErrNoRows)
	if rec := call(t, mux, "GET", "/api/v1/courses/4/questions", "LEARNER", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing course: %d", rec.Code)
	}
	if rec := call(t, mux, "GET", "/api/v1/courses/x/questions", "LEARNER", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", rec.Code)
	}
}

func TestListForEnrolledLearner(t *testing.T) {
	mux, mock := setup(t, nil)
	expectAccess(mock, 3, 99, 1)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM community_posts cp .*WHERE cp.course_tag_id = \? AND NOT EXISTS`).
		WithArgs(int64(3)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	mock.ExpectQuery(`SELECT cp.id, cp.course_tag_id.*WHERE cp.course_tag_id = \? AND NOT EXISTS.*ORDER BY cp.id DESC LIMIT \? OFFSET \?`).
		WithArgs(int64(7), int64(3), 10, 10).WillReturnRows(questionRow(5, true))
	rec := call(t, mux, "GET", "/api/v1/courses/3/questions?unanswered=true&limit=10&page=2", "LEARNER", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) ||
		!strings.Contains(rec.Body.String(), `"is_mine":true`) || !strings.Contains(rec.Body.String(), `"answered_by_instructor":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestAdminCanReadWithoutEnrollment(t *testing.T) {
	mux, mock := setup(t, nil)
	expectAccess(mock, 3, 99, 0)
	mock.ExpectQuery(`SELECT COUNT\(\*\)`).WithArgs(int64(3)).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(0))
	mock.ExpectQuery(`SELECT cp.id`).WithArgs(int64(7), int64(3), 20, 0).WillReturnRows(sqlmock.NewRows(questionColumns))
	rec := call(t, mux, "GET", "/api/v1/courses/3/questions", "ADMIN", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestAskNotifiesInTheSameTransaction(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	expectAccess(mock, 3, 99, 1)
	mock.ExpectExec(`INSERT INTO community_posts \(user_id, title, content, course_tag_id\)`).
		WithArgs(int64(7), "How?", "Body", int64(3)).WillReturnResult(sqlmock.NewResult(5, 1))
	mock.ExpectExec(`INSERT INTO notifications .*'มีคำถามใหม่ในคอร์ส'`).WithArgs("question", int64(5)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`SELECT cp.id.*WHERE cp.id = \?`).WithArgs(int64(7), int64(5)).WillReturnRows(questionRow(5, true))
	mock.ExpectCommit()
	rec := call(t, mux, "POST", "/api/v1/courses/3/questions", "LEARNER", `{"title":" How? ","content":"Body"}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"id":5`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestAskRejectsBadInputAndOutsiders(t *testing.T) {
	mux, mock := setup(t, nil)
	if rec := call(t, mux, "POST", "/api/v1/courses/3/questions", "LEARNER", `{"title":"","content":"x"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty title: %d", rec.Code)
	}
	if rec := call(t, mux, "POST", "/api/v1/courses/3/questions", "LEARNER", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", rec.Code)
	}
	mock.ExpectBegin()
	expectAccess(mock, 3, 99, 0)
	mock.ExpectRollback()
	if rec := call(t, mux, "POST", "/api/v1/courses/3/questions", "LEARNER", `{"title":"t","content":"x"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("not enrolled: %d", rec.Code)
	}
}

func TestGetThread(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectQuery(`SELECT course_tag_id, user_id FROM community_posts WHERE id = \? AND course_tag_id IS NOT NULL$`).
		WithArgs(int64(5)).WillReturnRows(sqlmock.NewRows([]string{"c", "u"}).AddRow(3, 8))
	expectAccess(mock, 3, 7, 0) // caller is the instructor
	mock.ExpectQuery(`SELECT cp.id.*WHERE cp.id = \?`).WithArgs(int64(7), int64(5)).WillReturnRows(questionRow(5, false))
	mock.ExpectQuery(`SELECT cm.id, cm.content,.*WHERE cm.post_id = \? ORDER BY cm.id`).WithArgs(int64(7), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "c", "a", "i", "m", "t"}).AddRow(11, "Answer", "Teacher", true, true, time.Now()))
	rec := call(t, mux, "GET", "/api/v1/questions/5", "INSTRUCTOR", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"is_instructor":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	mock.ExpectQuery(`SELECT course_tag_id, user_id FROM community_posts`).WithArgs(int64(6)).WillReturnError(sql.ErrNoRows)
	if rec := call(t, mux, "GET", "/api/v1/questions/6", "LEARNER", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", rec.Code)
	}
}

func TestReplyCountsAndNotifies(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_tag_id, user_id FROM community_posts .* FOR UPDATE`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"c", "u"}).AddRow(3, 8))
	expectAccess(mock, 3, 7, 0)
	mock.ExpectExec(`INSERT INTO comments \(post_id, user_id, content\)`).WithArgs(int64(5), int64(7), "Use a map").
		WillReturnResult(sqlmock.NewResult(11, 1))
	mock.ExpectExec(`UPDATE community_posts SET comment_count = comment_count \+ 1`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO notifications .*ผู้สอนตอบคำถามของคุณแล้ว`).WithArgs("answer", int64(11)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`FROM comments cm\s+LEFT JOIN profiles pr .*WHERE cm.id = \?`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"a", "t"}).AddRow("Teacher", time.Now()))
	mock.ExpectCommit()
	rec := call(t, mux, "POST", "/api/v1/questions/5/answers", "INSTRUCTOR", `{"content":" Use a map "}`)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"is_instructor":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := call(t, mux, "POST", "/api/v1/questions/5/answers", "LEARNER", `{"content":""}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty: %d", rec.Code)
	}
}

func TestDeleteOwnQuestionIsNotAudited(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_tag_id, user_id FROM community_posts .* FOR UPDATE`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"c", "u"}).AddRow(3, 7))
	mock.ExpectExec(`DELETE FROM community_posts WHERE id = \?`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	if rec := call(t, mux, "DELETE", "/api/v1/questions/5", "LEARNER", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestDeleteSomeoneElsesQuestion(t *testing.T) {
	mux, mock := setup(t, nil)
	// Another learner in the course may not.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_tag_id, user_id FROM community_posts`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"c", "u"}).AddRow(3, 8))
	expectAccess(mock, 3, 99, 1)
	mock.ExpectRollback()
	if rec := call(t, mux, "DELETE", "/api/v1/questions/5", "LEARNER", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("learner: %d", rec.Code)
	}
	// The course's instructor may, and it is audit-logged.
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT course_tag_id, user_id FROM community_posts`).WithArgs(int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"c", "u"}).AddRow(3, 8))
	expectAccess(mock, 3, 7, 0)
	mock.ExpectExec(`DELETE FROM community_posts`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(7), "question.delete", "question", int64(5), int64(3)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if rec := call(t, mux, "DELETE", "/api/v1/questions/5", "INSTRUCTOR", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("instructor: %d %s", rec.Code, rec.Body)
	}
}

func TestAdminDeleteNeedsPermission(t *testing.T) {
	mux, mock := setup(t, perms{"ADMIN/discussion.moderate": false})
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT cm.post_id, cp.course_tag_id, cm.user_id FROM comments cm`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"p", "c", "u"}).AddRow(5, 3, 8))
	mock.ExpectRollback()
	if rec := call(t, mux, "DELETE", "/api/v1/answers/11", "ADMIN", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("admin without permission: %d", rec.Code)
	}

	mux, mock = setup(t, perms{"ADMIN/discussion.moderate": true})
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT cm.post_id, cp.course_tag_id, cm.user_id FROM comments cm`).WithArgs(int64(11)).
		WillReturnRows(sqlmock.NewRows([]string{"p", "c", "u"}).AddRow(5, 3, 8))
	mock.ExpectExec(`DELETE FROM comments WHERE id = \?`).WithArgs(int64(11)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE community_posts SET comment_count = GREATEST\(comment_count, 1\) - 1`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO audit_logs`).WithArgs(int64(7), "answer.delete", "answer", int64(11), int64(3)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	if rec := call(t, mux, "DELETE", "/api/v1/answers/11", "ADMIN", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("admin with permission: %d %s", rec.Code, rec.Body)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT cm.post_id`).WithArgs(int64(12)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	if rec := call(t, mux, "DELETE", "/api/v1/answers/12", "ADMIN", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("missing answer: %d", rec.Code)
	}
}

func TestInstructorInbox(t *testing.T) {
	mux, mock := setup(t, nil)
	if rec := call(t, mux, "GET", "/api/v1/instructor/questions", "LEARNER", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("learner: %d", rec.Code)
	}
	mock.ExpectQuery(`SELECT COUNT\(\*\).*WHERE i.user_id = \? AND cp.user_id <> i.user_id AND NOT EXISTS`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
	mock.ExpectQuery(`SELECT cp.id.*WHERE i.user_id = \?`).WithArgs(int64(7), int64(7), 20, 0).WillReturnRows(questionRow(5, false))
	rec := call(t, mux, "GET", "/api/v1/instructor/questions?unanswered=true", "INSTRUCTOR", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"course_title":"Go 101"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestDatabaseErrorsAre500(t *testing.T) {
	mux, mock := setup(t, nil)
	mock.ExpectQuery(`SELECT i.user_id`).WillReturnError(errors.New("boom"))
	if rec := call(t, mux, "GET", "/api/v1/courses/3/questions", "LEARNER", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d", rec.Code)
	}
}

func TestRemoveForModeration(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM community_posts WHERE id = \? AND course_tag_id IS NOT NULL`).WithArgs(int64(5)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT post_id FROM comments WHERE id = \? FOR UPDATE`).WithArgs(int64(11)).WillReturnError(sql.ErrNoRows)
	mock.ExpectCommit()
	tx, _ := db.Begin()
	if gone, err := Remove(ctx, tx, "post", 5); err != nil || !gone {
		t.Fatalf("post: %v %v", gone, err)
	}
	if gone, err := Remove(ctx, tx, "comment", 11); err != nil || gone {
		t.Fatalf("missing comment: %v %v", gone, err)
	}
	if _, err := Remove(ctx, tx, "course", 1); !errors.Is(err, ErrValidation) {
		t.Fatalf("course: %v", err)
	}
	if err := CheckAccess(ctx, tx, 3, middleware.Principal{UserID: 7, Role: "LEARNER"}); err == nil {
		t.Fatal("want error without a matching query")
	}
	_ = tx.Commit()
}
