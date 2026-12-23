package employer

import (
	"context"
	"database/sql"
	"errors"
	"github.com/ablearning/api/internal/notification"
)

var errAlreadyApplied = errors.New("already applied")

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// employerIDByUserID resolves the employers.id row for a logged-in
// EMPLOYER account. Every other query in this repository needs it first.
func (r *Repository) employerIDByUserID(ctx context.Context, userID int64) (int64, string, error) {
	var employerID int64
	var companyName string
	err := r.db.QueryRowContext(ctx, `
		SELECT id, company_name FROM employers WHERE user_id = ?
	`, userID).Scan(&employerID, &companyName)
	return employerID, companyName, err
}

// DashboardByUserID aggregates this employer's job postings and the
// applications against them. Returns sql.ErrNoRows if the account isn't
// linked to an employer record yet.
func (r *Repository) DashboardByUserID(ctx context.Context, userID int64) (Dashboard, error) {
	employerID, companyName, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return Dashboard{}, err
	}

	d := Dashboard{CompanyName: companyName}
	err = r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM jobs WHERE employer_id = ? AND status = 'open'),
			(SELECT COUNT(*) FROM job_applications ja JOIN jobs j ON j.id = ja.job_id WHERE j.employer_id = ?),
			(SELECT COUNT(*) FROM job_applications ja JOIN jobs j ON j.id = ja.job_id WHERE j.employer_id = ? AND ja.status = 'shortlisted'),
			(SELECT COUNT(*) FROM job_applications ja JOIN jobs j ON j.id = ja.job_id WHERE j.employer_id = ? AND ja.status = 'hired')
	`, employerID, employerID, employerID, employerID).Scan(
		&d.OpenJobs, &d.TotalApplications, &d.ShortlistedCount, &d.HiredCount,
	)
	return d, err
}

// TopApplicants returns the highest match-score candidates across this
// employer's jobs — screen 39's "Recommended Talent" rail.
func (r *Repository) TopApplicants(ctx context.Context, userID int64, limit int) ([]TopApplicant, error) {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT ja.user_id, COALESCE(p.first_name, u.email, ''), COALESCE(pf.headline, ''), ja.match_score, j.title
		FROM job_applications ja
		JOIN jobs j ON j.id = ja.job_id
		JOIN users u ON u.id = ja.user_id
		LEFT JOIN profiles p ON p.user_id = u.id
		LEFT JOIN portfolios pf ON pf.id = ja.portfolio_id
		WHERE j.employer_id = ?
		ORDER BY ja.match_score DESC
		LIMIT ?
	`, employerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TopApplicant
	for rows.Next() {
		var t TopApplicant
		var score sql.NullFloat64
		if err := rows.Scan(&t.UserID, &t.Name, &t.Headline, &score, &t.JobTitle); err != nil {
			return nil, err
		}
		if score.Valid {
			t.MatchScore = score.Float64
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Repository) JobsByUserID(ctx context.Context, userID int64) ([]Job, error) {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, title, COALESCE(description,''), COALESCE(location,''), status, created_at
		FROM jobs WHERE employer_id = ? ORDER BY created_at DESC, id DESC`, employerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Job{}
	for rows.Next() {
		var item Job
		if err := rows.Scan(&item.ID, &item.Title, &item.Description, &item.Location, &item.Status, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) CreateJob(ctx context.Context, userID int64, in CreateJobInput) (Job, error) {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return Job{}, err
	}
	res, err := r.db.ExecContext(ctx, `INSERT INTO jobs (employer_id, title, description, location, status)
		VALUES (?, ?, ?, ?, 'open')`, employerID, in.Title, in.Description, in.Location)
	if err != nil {
		return Job{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Job{}, err
	}
	var job Job
	err = r.db.QueryRowContext(ctx, `SELECT id, title, COALESCE(description,''), COALESCE(location,''), status, created_at
		FROM jobs WHERE id = ? AND employer_id = ?`, id, employerID).Scan(
		&job.ID, &job.Title, &job.Description, &job.Location, &job.Status, &job.CreatedAt)
	return job, err
}

func (r *Repository) ApplicationsByUserID(ctx context.Context, userID int64) ([]Application, error) {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT ja.id, ja.job_id, ja.user_id,
		COALESCE(NULLIF(TRIM(CONCAT(COALESCE(p.first_name,''), ' ', COALESCE(p.last_name,''))), ''), u.email),
		u.email, j.title, ja.status, ja.applied_at
		FROM job_applications ja JOIN jobs j ON j.id = ja.job_id
		JOIN users u ON u.id = ja.user_id LEFT JOIN profiles p ON p.user_id = u.id
		WHERE j.employer_id = ? ORDER BY ja.applied_at DESC, ja.id DESC`, employerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Application{}
	for rows.Next() {
		var item Application
		if err := rows.Scan(&item.ID, &item.JobID, &item.UserID, &item.Name, &item.Email, &item.JobTitle, &item.Status, &item.AppliedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) UpdateApplicationStatus(ctx context.Context, userID, applicationID int64, status string) error {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE job_applications ja JOIN jobs j ON j.id = ja.job_id
		SET ja.status = ? WHERE ja.id = ? AND j.employer_id = ?`, status, applicationID, employerID)
	if err != nil {
		return err
	}
	if count, _ := res.RowsAffected(); count == 0 {
		// Unchanged status (no notification) or not this employer's application.
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM job_applications ja JOIN jobs j ON j.id = ja.job_id
			WHERE ja.id = ? AND j.employer_id = ?`, applicationID, employerID).Scan(&exists)
		if err != nil {
			return err
		}
		return tx.Commit()
	}
	if err := notification.ApplicationStatus(ctx, tx, applicationID, status); err != nil {
		return err
	}
	return tx.Commit()
}

// SetJobStatus opens or closes one of the employer's jobs.
func (r *Repository) SetJobStatus(ctx context.Context, userID, jobID int64, status string) error {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return err
	}
	var owner int64
	if err := r.db.QueryRowContext(ctx, `SELECT employer_id FROM jobs WHERE id = ?`, jobID).Scan(&owner); err != nil {
		return err
	}
	if owner != employerID {
		return sql.ErrNoRows // another employer's job looks the same as a missing one
	}
	_, err = r.db.ExecContext(ctx, `UPDATE jobs SET status = ? WHERE id = ?`, status, jobID)
	return err
}

func (r *Repository) UpdateJob(ctx context.Context, userID, jobID int64, in CreateJobInput) error {
	employerID, _, err := r.employerIDByUserID(ctx, userID)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx, `UPDATE jobs SET title = ?, description = ?, location = ?
		WHERE id = ? AND employer_id = ?`, in.Title, in.Description, in.Location, jobID, employerID)
	if err != nil {
		return err
	}
	var exists int
	// Zero rows changed is also what an unchanged save returns: confirm ownership.
	if n, _ := res.RowsAffected(); n == 0 {
		if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs WHERE id = ? AND employer_id = ?`, jobID, employerID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return sql.ErrNoRows
		}
	}
	return nil
}

// OpenJob is a job as learners see it on the job board.
type OpenJob struct {
	ID             int64  `json:"id"`
	Title          string `json:"title"`
	Location       string `json:"location"`
	CompanyName    string `json:"company_name"`
	EmploymentType string `json:"employment_type"`
	IsRemote       bool   `json:"is_remote"`
}

func (r *Repository) OpenJobs(ctx context.Context, limit int) ([]OpenJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT j.id, j.title, COALESCE(j.location,''), e.company_name,
		j.employment_type, j.is_remote
		FROM jobs j JOIN employers e ON e.id = j.employer_id
		WHERE j.status = 'open' ORDER BY j.created_at DESC, j.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OpenJob{}
	for rows.Next() {
		var j OpenJob
		if err := rows.Scan(&j.ID, &j.Title, &j.Location, &j.CompanyName, &j.EmploymentType, &j.IsRemote); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (r *Repository) AppliedJobIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT job_id FROM job_applications WHERE user_id = ? ORDER BY job_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Apply records an application to an open job. The learner's portfolio is
// created empty on first use (applications require one). Returns
// sql.ErrNoRows when the job is missing or closed, and errAlreadyApplied on a
// second application.
func (r *Repository) Apply(ctx context.Context, userID, jobID int64) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM jobs WHERE id = ? FOR UPDATE`, jobID).Scan(&status); err != nil {
		return 0, err
	}
	if status != "open" {
		return 0, sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO portfolios (user_id) VALUES (?)`, userID); err != nil {
		return 0, err
	}
	var portfolioID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM portfolios WHERE user_id = ?`, userID).Scan(&portfolioID); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO job_applications (job_id, user_id, portfolio_id, status) VALUES (?,?,?,'submitted')`,
		jobID, userID, portfolioID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, errAlreadyApplied
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := notification.JobApplied(ctx, tx, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
