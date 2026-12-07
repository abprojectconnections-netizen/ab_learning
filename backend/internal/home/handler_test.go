package home

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"github.com/ablearning/api/internal/platform"
)

type homeVerifier struct{}

func (homeVerifier) Verify(token string) (int64, string, error) {
	if token == "learner" {
		return 7, "LEARNER", nil
	}
	return 0, "", errors.New("bad token")
}

func homeMux(t *testing.T) (*http.ServeMux, sqlmock.Sqlmock) {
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
	NewHandler(NewService(NewRepository(db))).RegisterRoutes(mux, platform.RequireAuth(homeVerifier{}))
	return mux, mock
}

func getHome(mux *http.ServeMux, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/home", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHomeFeedHTTP(t *testing.T) {
	mux, mock := homeMux(t)
	mock.ExpectQuery(`FROM profiles WHERE user_id = \?`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow("Ann"))
	mock.ExpectQuery(`WHERE e.user_id = \? AND e.status = 'in_progress'`).WithArgs(int64(7), 5).
		WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "p"}).AddRow(1, "Go", "Bo", 40.0))
	mock.ExpectQuery(`c.id NOT IN \(SELECT course_id FROM enrollments`).WithArgs(int64(7), 6).
		WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "p", "d", "r"}).
			AddRow(2, "SQL", "Cy", 990.0, 790.0, 4.8).
			AddRow(3, "K8s", "Di", 1290.0, nil, 4.5))
	mock.ExpectQuery(`FROM live_sessions ls`).WithArgs(3).
		WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "s", "st"}).
			AddRow(9, "Q&A", "Bo", time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), "upcoming").
			AddRow(10, "TBA", "Bo", nil, "upcoming"))
	mock.ExpectQuery(`SELECT AVG\(progress_pct\) FROM enrollments`).WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"a"}).AddRow(55.5))

	rec := getHome(mux, "learner")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var feed Feed
	if err := json.Unmarshal(rec.Body.Bytes(), &feed); err != nil {
		t.Fatal(err)
	}
	if feed.GreetingName != "Ann" || len(feed.ContinueLearning) != 1 || len(feed.Recommended) != 2 ||
		len(feed.Live) != 2 || feed.CareerPathProgressPct != 55.5 {
		t.Fatalf("unexpected feed: %+v", feed)
	}
	if feed.Recommended[0].DiscountPrice == nil || feed.Recommended[1].DiscountPrice != nil ||
		feed.Recommended[0].ThumbnailGradient == feed.Recommended[1].ThumbnailGradient {
		t.Errorf("recommended mapping: %+v", feed.Recommended)
	}
	if feed.Live[0].ScheduledAt != "2026-12-05T12:00:00Z" || feed.Live[1].ScheduledAt != "" {
		t.Errorf("live mapping: %+v", feed.Live)
	}
}

func TestHomeFeedNewLearnerGetsEmptyArrays(t *testing.T) {
	mux, mock := homeMux(t)
	mock.ExpectQuery(`FROM profiles`).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`e.status = 'in_progress'`).WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "p"}))
	mock.ExpectQuery(`NOT IN`).WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "p", "d", "r"}))
	mock.ExpectQuery(`FROM live_sessions`).WillReturnRows(sqlmock.NewRows([]string{"id", "t", "i", "s", "st"}))
	mock.ExpectQuery(`SELECT AVG`).WillReturnRows(sqlmock.NewRows([]string{"a"}).AddRow(nil))
	rec := getHome(mux, "learner")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	want := `{"greeting_name":"นักเรียน","continue_learning":[],"recommended":[],"live":[],"career_path_progress_pct":0}`
	if got := rec.Body.String(); got != want+"\n" {
		t.Errorf("body = %s", got)
	}
}

func TestHomeFeedErrors(t *testing.T) {
	if rec := getHome(func() *http.ServeMux { m, _ := homeMux(t); return m }(), ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", rec.Code)
	}
	down := errors.New("down")
	steps := []string{`FROM profiles`, `e.status = 'in_progress'`, `NOT IN`, `FROM live_sessions`, `SELECT AVG`}
	okRows := []func() *sqlmock.Rows{
		func() *sqlmock.Rows { return sqlmock.NewRows([]string{"n"}).AddRow("Ann") },
		func() *sqlmock.Rows { return sqlmock.NewRows([]string{"id", "t", "i", "p"}) },
		func() *sqlmock.Rows { return sqlmock.NewRows([]string{"id", "t", "i", "p", "d", "r"}) },
		func() *sqlmock.Rows { return sqlmock.NewRows([]string{"id", "t", "i", "s", "st"}) },
	}
	for failAt := range steps {
		mux, mock := homeMux(t)
		for i := 0; i < failAt; i++ {
			mock.ExpectQuery(steps[i]).WillReturnRows(okRows[i]())
		}
		mock.ExpectQuery(steps[failAt]).WillReturnError(down)
		if rec := getHome(mux, "learner"); rec.Code != http.StatusInternalServerError {
			t.Errorf("failure at %s: status %d", steps[failAt], rec.Code)
		}
	}
}
