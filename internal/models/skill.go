package models

import "time"

type Skill struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// WorkExperience mirrors the `work_experience` table.
// EndDate is nil for a current role.
type WorkExperience struct {
	ID          string     `json:"id"`
	UserID      string     `json:"user_id"`
	CompanyName string     `json:"company_name"`
	RoleTitle   string     `json:"role_title"`
	Location    string     `json:"location,omitempty"`
	StartDate   time.Time  `json:"start_date"`
	EndDate     *time.Time `json:"end_date,omitempty"`
	Description string     `json:"description,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}
