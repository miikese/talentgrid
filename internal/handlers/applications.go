package handlers

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"time"
)

type applicationInput struct {
	CoverLetter  string `json:"cover_letter"`
	PortfolioURL string `json:"portfolio_url"`
	Consent      bool   `json:"consent"`
}

func (h *UserHandler) ApplyForJob(w http.ResponseWriter, r *http.Request) {
	applicant, ok := requireTalent(w, r)
	if !ok {
		return
	}
	job := r.PathValue("id")
	if !isUUID(job) {
		writeError(w, 404, "job not found")
		return
	}
	var in applicationInput
	if !decodeJSON(w, r, &in) {
		return
	}
	letter, err := boundedText(in.CoverLetter, "cover letter", 20, 5000)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	in.PortfolioURL = strings.TrimSpace(in.PortfolioURL)
	if !publicURL(in.PortfolioURL) || !in.Consent {
		writeError(w, 400, "confirm sharing your profile and contact details and use a valid HTTPS portfolio link")
		return
	}
	var id string
	err = h.inTx(r.Context(), func(tx pgx.Tx) error {
		var open bool
		err := tx.QueryRow(r.Context(), `SELECT j.status='published' AND u.is_active AND NOT u.is_suspended AND (j.deadline IS NULL OR j.deadline >= (now() AT TIME ZONE 'Africa/Lagos')::date) FROM jobs j JOIN users u ON u.id=j.employer_id WHERE j.id=$1 FOR SHARE OF j,u`, job).Scan(&open)
		if err != nil {
			return err
		}
		if !open {
			return errors.New("this job is no longer accepting applications")
		}
		return tx.QueryRow(r.Context(), "INSERT INTO job_applications(job_id,applicant_id,cover_letter,portfolio_url) VALUES($1,$2,$3,$4) RETURNING id::text", job, applicant, letter, in.PortfolioURL).Scan(&id)
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, 404, "job not found")
		case pgCode(err) == "23505":
			writeError(w, 409, "you already applied for this job")
		case pgCode(err) != "":
			writeError(w, 500, "could not submit application")
		default:
			writeError(w, 409, err.Error())
		}
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "applied"})
}

type applicationOut struct {
	ID            string    `json:"id"`
	JobID         string    `json:"job_id"`
	ApplicantID   string    `json:"applicant_id,omitempty"`
	ApplicantName string    `json:"applicant_name,omitempty"`
	Email         string    `json:"email,omitempty"`
	Phone         string    `json:"phone,omitempty"`
	CoverLetter   string    `json:"cover_letter"`
	PortfolioURL  string    `json:"portfolio_url"`
	Status        string    `json:"status"`
	JobTitle      string    `json:"job_title"`
	CompanyName   string    `json:"company_name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (h *UserHandler) ListApplications(w http.ResponseWriter, r *http.Request) {
	user, role, _ := currentUser(r)
	job := r.PathValue("id")
	where := "a.applicant_id=$1"
	args := []any{user}
	employer := job != ""
	if employer {
		if _, ok := requireEmployer(w, r); !ok {
			return
		}
		if !isUUID(job) {
			writeError(w, 404, "job not found")
			return
		}
		var own bool
		if err := h.DB.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM jobs WHERE id=$1 AND employer_id=$2)", job, user).Scan(&own); err != nil {
			writeError(w, 500, "could not read applications")
			return
		}
		if !own {
			writeError(w, 404, "job not found")
			return
		}
		where = "j.employer_id=$1 AND j.id=$2"
		args = append(args, job)
	} else if role != "talent" {
		writeError(w, 403, "a job-seeker account is required")
		return
	}
	rows, err := h.DB.Query(r.Context(), `SELECT a.id::text,a.job_id::text,a.applicant_id::text,u.full_name,u.email,COALESCE(u.phone,''),a.cover_letter,a.portfolio_url,a.status,j.title,e.company_name,a.created_at,a.updated_at,(u.is_active AND NOT u.is_suspended) FROM job_applications a JOIN jobs j ON j.id=a.job_id JOIN employer_profiles e ON e.user_id=j.employer_id JOIN users u ON u.id=a.applicant_id WHERE `+where+` ORDER BY a.created_at DESC LIMIT 500`, args...)
	if err != nil {
		writeError(w, 500, "could not read applications")
		return
	}
	defer rows.Close()
	applications := []applicationOut{}
	for rows.Next() {
		var a applicationOut
		var active bool
		if err := rows.Scan(&a.ID, &a.JobID, &a.ApplicantID, &a.ApplicantName, &a.Email, &a.Phone, &a.CoverLetter, &a.PortfolioURL, &a.Status, &a.JobTitle, &a.CompanyName, &a.CreatedAt, &a.UpdatedAt, &active); err != nil {
			writeError(w, 500, "could not read applications")
			return
		}
		if employer && (a.Status == "withdrawn" || !active) {
			a.CoverLetter = ""
			a.PortfolioURL = ""
		}
		if !employer || a.Status == "withdrawn" || !active {
			a.Email = ""
			a.Phone = ""
		}
		applications = append(applications, a)
	}
	if rows.Err() != nil {
		writeError(w, 500, "could not read applications")
		return
	}
	writeJSON(w, 200, map[string]any{"applications": applications})
}
func applicationTransition(from, to string) bool {
	return contains(map[string][]string{"applied": {"shortlisted", "interview", "rejected"}, "shortlisted": {"interview", "offered", "rejected"}, "interview": {"offered", "rejected"}}[from], to)
}
func (h *UserHandler) UpdateApplication(w http.ResponseWriter, r *http.Request) {
	user, role, _ := currentUser(r)
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, 404, "application not found")
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		var owner, applicant, status string
		if err := tx.QueryRow(r.Context(), "SELECT j.employer_id::text,a.applicant_id::text,a.status FROM job_applications a JOIN jobs j ON j.id=a.job_id WHERE a.id=$1 FOR UPDATE OF a", id).Scan(&owner, &applicant, &status); err != nil {
			return err
		}
		if role == "talent" {
			if applicant != user {
				return pgx.ErrNoRows
			}
			if in.Status != "withdrawn" || contains([]string{"rejected", "withdrawn"}, status) {
				return errors.New("this application cannot be withdrawn")
			}
		} else if role == "client" || role == "admin" {
			if owner != user {
				return pgx.ErrNoRows
			}
			if !applicationTransition(status, in.Status) {
				return errors.New("this application status change is not allowed")
			}
		} else {
			return pgx.ErrNoRows
		}
		_, err := tx.Exec(r.Context(), "UPDATE job_applications SET status=$2,updated_at=now() WHERE id=$1", id, in.Status)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "application not found")
		} else if pgCode(err) != "" {
			writeError(w, 500, "could not update application")
		} else {
			writeError(w, 409, err.Error())
		}
		return
	}
	writeJSON(w, 200, map[string]string{"status": in.Status})
}

// AdminDashboard omits passwords, contact information and application text.
func (h *UserHandler) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	counts := map[string]int{}
	for name, sql := range map[string]string{"users": "SELECT count(*) FROM users WHERE is_active AND NOT is_suspended", "employers": "SELECT count(*) FROM employer_profiles e JOIN users u ON u.id=e.user_id WHERE u.is_active AND NOT u.is_suspended", "pending_jobs": "SELECT count(*) FROM jobs WHERE status='pending'", "published_jobs": "SELECT count(*) FROM jobs WHERE status='published'", "applications": "SELECT count(*) FROM job_applications", "open_support": "SELECT count(*) FROM support_messages WHERE status='open'"} {
		var n int
		if err := h.DB.QueryRow(r.Context(), sql).Scan(&n); err != nil {
			writeError(w, 500, "could not load dashboard")
			return
		}
		counts[name] = n
	}
	writeJSON(w, 200, map[string]any{"counts": counts})
}
func (h *UserHandler) AdminUsers(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	if r.Method == "GET" {
		rows, err := h.DB.Query(r.Context(), "SELECT id::text,full_name,role::text,is_active,is_suspended,created_at FROM users ORDER BY created_at DESC LIMIT 200")
		if err != nil {
			writeError(w, 500, "could not load users")
			return
		}
		defer rows.Close()
		users := []map[string]any{}
		for rows.Next() {
			var id, name, role string
			var active, suspended bool
			var created time.Time
			if err := rows.Scan(&id, &name, &role, &active, &suspended, &created); err != nil {
				writeError(w, 500, "could not read users")
				return
			}
			users = append(users, map[string]any{"id": id, "name": name, "role": role, "active": active && !suspended, "suspended": suspended, "deactivated": !active, "created_at": created})
		}
		if rows.Err() != nil {
			writeError(w, 500, "could not read users")
			return
		}
		writeJSON(w, 200, map[string]any{"users": users})
		return
	}
	id := r.PathValue("id")
	actor, _, _ := currentUser(r)
	if !isUUID(id) {
		writeError(w, 404, "user not found")
		return
	}
	if actor == id {
		writeError(w, 400, "you cannot disable your own administrator account")
		return
	}
	var in struct {
		Active *bool `json:"active"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Active == nil {
		writeError(w, 400, "provide active true or false")
		return
	}
	var updated string
	err := h.DB.QueryRow(r.Context(), "UPDATE users SET is_suspended=NOT $2,token_version=token_version+1 WHERE id=$1 AND role<>'admin' RETURNING id::text", id, *in.Active).Scan(&updated)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "ordinary user not found; administrator accounts require the server management tool")
		} else {
			writeError(w, 500, "could not update user")
		}
		return
	}
	writeJSON(w, 200, map[string]any{"active": *in.Active})
}
