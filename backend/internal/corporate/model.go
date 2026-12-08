// Package corporate implements screens 36-38: the corporate dashboard,
// employee management and learning paths, scoped to the caller's organization.
package corporate

import "time"

type KPI struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type DeptPerformance struct {
	Department  string  `json:"department"`
	Employees   int     `json:"employees"`
	AvgProgress float64 `json:"avg_progress"` // 0..100
}

type Dashboard struct {
	Organization string            `json:"organization"`
	KPIs         []KPI             `json:"kpis"`
	Departments  []DeptPerformance `json:"departments"`
}

type Employee struct {
	ID              int64   `json:"id"` // organization_users.id
	UserID          int64   `json:"user_id"`
	Name            string  `json:"name"`
	Email           string  `json:"email"`
	Department      string  `json:"department"`
	RoleInOrg       string  `json:"role_in_org"`
	Status          string  `json:"status"`
	CoursesEnrolled int     `json:"courses_enrolled"`
	CoursesComplete int     `json:"courses_completed"`
	AvgProgress     float64 `json:"avg_progress"`
}

type EmployeeFilter struct {
	Query, Department, Status string
	Limit, Offset             int
}

type AddEmployeeInput struct {
	Email      string `json:"email"`
	Department string `json:"department"`
	RoleInOrg  string `json:"role_in_org"`
}

type UpdateEmployeeInput struct {
	Department *string `json:"department"`
	Status     *string `json:"status"`
}

type PathCourse struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type LearningPath struct {
	ID        int64        `json:"id"`
	Name      string       `json:"name"`
	Goal      string       `json:"goal"`
	Deadline  *string      `json:"deadline"`
	Status    string       `json:"status"`
	Courses   []PathCourse `json:"courses"`
	CreatedAt time.Time    `json:"created_at"`
}

type CreatePathInput struct {
	Name      string  `json:"name"`
	Goal      string  `json:"goal"`
	Deadline  *string `json:"deadline"` // YYYY-MM-DD
	CourseIDs []int64 `json:"course_ids"`
	// Status is "active" (default) or "draft"; a draft may have no courses yet.
	Status string `json:"status"`
}

// UpdatePathInput edits a path's details; CourseIDs, when present, replaces
// the path's course list.
type UpdatePathInput struct {
	Name      string   `json:"name"`
	Goal      string   `json:"goal"`
	Deadline  *string  `json:"deadline"`
	CourseIDs *[]int64 `json:"course_ids"`
}

// Membership is the caller's own organization membership.
type Membership struct {
	OrganizationID int64  `json:"organization_id"`
	Organization   string `json:"organization"`
	RoleInOrg      string `json:"role_in_org"`
	Status         string `json:"status"`
}

// MyPath is a learning path as an employee sees it.
type MyPath struct {
	ID             int64        `json:"id"`
	OrganizationID int64        `json:"organization_id"`
	Name           string       `json:"name"`
	Goal           string       `json:"goal"`
	Deadline       *string      `json:"deadline"`
	Courses        []PathCourse `json:"courses"`
}
