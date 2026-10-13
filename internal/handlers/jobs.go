package handlers

import (
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type employerProfile struct {
	CompanyName string `json:"company_name"`
	Website     string `json:"website"`
	Description string `json:"description"`
	Location    string `json:"location"`
}

func boundedText(value, name string, min, max int) (string, error) {
	value = strings.TrimSpace(value)
	n := utf8.RuneCountInString(value)
	if n < min || n > max {
		return "", fmt.Errorf("%s must be %d–%d characters", name, min, max)
	}
	return value, nil
}
func publicURL(value string) bool {
	if value == "" {
		return true
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(value, "\r\n\t ") && len(value) <= 500
}
func requireEmployer(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, role, ok := currentUser(r)
	if !ok {
		writeError(w, 401, "sign in to continue")
		return "", false
	}
	if role != "client" && role != "admin" {
		writeError(w, 403, "an employer account is required")
		return "", false
	}
	return id, true
}
func requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	_, role, ok := currentUser(r)
	if !ok || role != "admin" {
		writeError(w, 403, "administrator access required")
		return false
	}
	return true
}
func (h *UserHandler) EmployerProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := requireEmployer(w, r)
	if !ok {
		return
	}
	if r.Method == "GET" {
		var p employerProfile
		err := h.DB.QueryRow(r.Context(), "SELECT company_name,website,description,location FROM employer_profiles WHERE user_id=$1", id).Scan(&p.CompanyName, &p.Website, &p.Description, &p.Location)
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, 200, map[string]any{"profile": nil})
			return
		}
		if err != nil {
			writeError(w, 500, "could not load company profile")
			return
		}
		writeJSON(w, 200, map[string]any{"profile": p})
		return
	}
	var p employerProfile
	if !decodeJSON(w, r, &p) {
		return
	}
	name, err := boundedText(p.CompanyName, "company name", 2, 120)
	if err != nil {
		writeError(w, 400, err.Error())
		return
	}
	p.CompanyName = name
	p.Website = strings.TrimSpace(p.Website)
	if !publicURL(p.Website) || utf8.RuneCountInString(p.Description) > 2000 || utf8.RuneCountInString(p.Location) > 150 {
		writeError(w, 400, "use a valid HTTPS website, a company description under 2,000 characters and location under 150 characters")
		return
	}
	err = h.inTx(r.Context(), func(tx pgx.Tx) error {
		var changed bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM employer_profiles WHERE user_id=$1 AND (company_name<>$2 OR website<>$3 OR description<>$4 OR location<>$5))", id, p.CompanyName, p.Website, strings.TrimSpace(p.Description), strings.TrimSpace(p.Location)).Scan(&changed); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `INSERT INTO employer_profiles(user_id,company_name,website,description,location) VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id) DO UPDATE SET company_name=excluded.company_name,website=excluded.website,description=excluded.description,location=excluded.location,updated_at=now()`, id, p.CompanyName, p.Website, strings.TrimSpace(p.Description), strings.TrimSpace(p.Location))
		if err != nil {
			return err
		}
		if changed {
			_, err = tx.Exec(r.Context(), "UPDATE jobs SET status='pending',review_note='Company details changed; awaiting a new platform review',updated_at=now() WHERE employer_id=$1 AND status='published'", id)
		}
		return err
	})
	if err != nil {
		writeError(w, 500, "could not save company profile")
		return
	}
	writeJSON(w, 200, map[string]any{"profile": p})
}

type jobInput struct {
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Responsibilities string   `json:"responsibilities"`
	Requirements     string   `json:"requirements"`
	Benefits         string   `json:"benefits"`
	Location         string   `json:"location"`
	WorkStyle        string   `json:"work_style"`
	EmploymentType   string   `json:"employment_type"`
	ExperienceLevel  string   `json:"experience_level"`
	SectorID         int      `json:"sector_id"`
	SalaryMin        *float64 `json:"salary_min"`
	SalaryMax        *float64 `json:"salary_max"`
	SalaryCurrency   string   `json:"salary_currency"`
	SalaryPeriod     string   `json:"salary_period"`
	Deadline         string   `json:"deadline"`
}

func (p *jobInput) validate(now time.Time) error {
	for _, field := range []struct {
		value    *string
		name     string
		min, max int
	}{{&p.Title, "job title", 3, 140}, {&p.Description, "job description", 30, 8000}, {&p.Responsibilities, "responsibilities", 10, 5000}, {&p.Requirements, "requirements", 10, 5000}, {&p.Benefits, "benefits", 0, 3000}, {&p.Location, "location", 2, 150}} {
		value, err := boundedText(*field.value, field.name, field.min, field.max)
		if err != nil {
			return err
		}
		*field.value = value
	}
	if !contains([]string{"remote", "onsite", "hybrid"}, p.WorkStyle) || !contains([]string{"full-time", "part-time", "contract", "internship", "temporary"}, p.EmploymentType) || !contains([]string{"entry", "mid", "senior", "lead", "any"}, p.ExperienceLevel) {
		return errors.New("choose a valid work style, employment type and experience level")
	}
	if p.SectorID < 1 {
		return errors.New("choose a sector")
	}
	if !contains([]string{"NGN", "USD", "EUR", "GBP", "GHS", "KES", "CAD", "ZAR", "XOF"}, p.SalaryCurrency) || !contains([]string{"hourly", "monthly", "yearly", "project"}, p.SalaryPeriod) {
		return errors.New("choose a valid salary currency and period")
	}
	for _, n := range []*float64{p.SalaryMin, p.SalaryMax} {
		if n != nil && (math.IsNaN(*n) || math.IsInf(*n, 0) || *n < 0 || *n > 9999999999.99) {
			return errors.New("salary must be a nonnegative amount under 10 billion")
		}
	}
	if p.SalaryMin != nil && p.SalaryMax != nil && *p.SalaryMin > *p.SalaryMax {
		return errors.New("minimum salary cannot exceed maximum salary")
	}
	if p.Deadline != "" {
		d, err := time.Parse("2006-01-02", p.Deadline)
		lagos, _ := time.LoadLocation("Africa/Lagos")
		if err != nil || d.Format("2006-01-02") < now.In(lagos).Format("2006-01-02") {
			return errors.New("choose an application deadline today or later")
		}
	}
	return nil
}

type jobOut struct {
	ID         string `json:"id"`
	EmployerID string `json:"-"`
	jobInput
	CompanyName        string    `json:"company_name"`
	CompanyWebsite     string    `json:"company_website"`
	CompanyDescription string    `json:"company_description"`
	SectorName         string    `json:"sector_name"`
	Status             string    `json:"status"`
	ReviewNote         string    `json:"review_note,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
	ApplicationCount   int       `json:"application_count,omitempty"`
}

const jobColumns = `j.id::text,j.employer_id::text,j.title,j.description,j.responsibilities,j.requirements,j.benefits,j.location,j.work_style,j.employment_type,j.experience_level,j.sector_id,j.salary_min,j.salary_max,j.salary_currency,j.salary_period,COALESCE(j.deadline::text,''),e.company_name,e.website,e.description,s.name,j.status,j.review_note,j.created_at,j.updated_at`
const jobJoins = ` FROM jobs j JOIN employer_profiles e ON e.user_id=j.employer_id JOIN users u ON u.id=j.employer_id JOIN sectors s ON s.id=j.sector_id `

func scanJob(row pgx.Row) (jobOut, error) {
	var j jobOut
	err := row.Scan(&j.ID, &j.EmployerID, &j.Title, &j.Description, &j.Responsibilities, &j.Requirements, &j.Benefits, &j.Location, &j.WorkStyle, &j.EmploymentType, &j.ExperienceLevel, &j.SectorID, &j.SalaryMin, &j.SalaryMax, &j.SalaryCurrency, &j.SalaryPeriod, &j.Deadline, &j.CompanyName, &j.CompanyWebsite, &j.CompanyDescription, &j.SectorName, &j.Status, &j.ReviewNote, &j.CreatedAt, &j.UpdatedAt)
	return j, err
}
func (h *UserHandler) ListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scope := ""
	if r.URL.Path == "/api/employer/jobs" {
		scope = "mine"
	}
	if r.URL.Path == "/api/admin/jobs" {
		scope = "review"
	}
	where := []string{}
	args := []any{}
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if scope == "mine" {
		id, ok := requireEmployer(w, r)
		if !ok {
			return
		}
		where = append(where, "j.employer_id="+arg(id))
	} else if scope == "review" {
		if !requireAdmin(w, r) {
			return
		}
		status := q.Get("status")
		if status == "" {
			status = "pending"
		}
		if !contains([]string{"draft", "pending", "published", "rejected", "closed"}, status) {
			writeError(w, 400, "invalid job status")
			return
		}
		where = append(where, "j.status="+arg(status))
	} else if scope == "" {
		where = append(where, "j.status='published'", "u.is_active", "NOT u.is_suspended", "(j.deadline IS NULL OR j.deadline >= (now() AT TIME ZONE 'Africa/Lagos')::date)")
	} else {
		writeError(w, 400, "invalid job scope")
		return
	}
	for _, f := range []struct{ key, column string }{{"q", "(j.title || ' ' || j.description || ' ' || j.requirements || ' ' || e.company_name)"}, {"location", "j.location"}} {
		v := strings.TrimSpace(q.Get(f.key))
		if utf8.RuneCountInString(v) > 150 {
			writeError(w, 400, "search text must be under 150 characters")
			return
		}
		if v != "" {
			where = append(where, f.column+" ILIKE "+arg("%"+likeEscaper.Replace(v)+"%")+` ESCAPE '\'`)
		}
	}
	for _, f := range []struct {
		key, column string
		values      []string
	}{{"work_style", "j.work_style", []string{"remote", "onsite", "hybrid"}}, {"employment_type", "j.employment_type", []string{"full-time", "part-time", "contract", "internship", "temporary"}}, {"experience_level", "j.experience_level", []string{"entry", "mid", "senior", "lead", "any"}}} {
		v := q.Get(f.key)
		if v != "" {
			if !contains(f.values, v) {
				writeError(w, 400, "invalid "+f.key)
				return
			}
			where = append(where, f.column+"="+arg(v))
		}
	}
	if v := q.Get("sector"); v != "" {
		sector, err := strconv.Atoi(v)
		if err != nil || sector < 1 {
			writeError(w, 400, "invalid sector")
			return
		}
		where = append(where, "j.sector_id="+arg(sector))
	}
	page, err := intParam(r, "page", 1)
	if err != nil || page > maxPage {
		writeError(w, 400, "invalid page")
		return
	}
	clause := jobJoins + " WHERE " + strings.Join(where, " AND ")
	var total int
	if err = h.DB.QueryRow(r.Context(), "SELECT count(*)"+clause, args...).Scan(&total); err != nil {
		writeError(w, 500, "could not search jobs")
		return
	}
	rows, err := h.DB.Query(r.Context(), "SELECT "+jobColumns+clause+" ORDER BY j.created_at DESC,j.id LIMIT 12 OFFSET "+arg((page-1)*12), args...)
	if err != nil {
		writeError(w, 500, "could not load jobs")
		return
	}
	defer rows.Close()
	jobs := []jobOut{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			writeError(w, 500, "could not read jobs")
			return
		}
		if scope == "" {
			j.ReviewNote = ""
		}
		jobs = append(jobs, j)
	}
	if rows.Err() != nil {
		writeError(w, 500, "could not read jobs")
		return
	}
	writeJSON(w, 200, map[string]any{"data": jobs, "total": total, "page": page, "limit": 12})
}
func (h *UserHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, 404, "job not found")
		return
	}
	viewer := h.optionalUserID(r)
	var admin bool
	if viewer != "" {
		_ = h.DB.QueryRow(r.Context(), "SELECT role='admin' FROM users WHERE id=$1", viewer).Scan(&admin)
	}
	j, err := scanJob(h.DB.QueryRow(r.Context(), "SELECT "+jobColumns+jobJoins+" WHERE j.id=$1 AND ((u.is_active AND NOT u.is_suspended) OR $2)", id, admin))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "job not found")
		} else {
			writeError(w, 500, "could not read job")
		}
		return
	}
	isOwner := viewer == j.EmployerID
	if j.Status != "published" && !isOwner && !admin {
		writeError(w, 404, "job not found")
		return
	}
	if !isOwner && !admin {
		j.ReviewNote = ""
	}
	writeJSON(w, 200, j)
}
func (h *UserHandler) SaveJob(w http.ResponseWriter, r *http.Request) {
	owner, ok := requireEmployer(w, r)
	if !ok {
		return
	}
	var in jobInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.validate(time.Now()); err != nil {
		writeError(w, 400, err.Error())
		return
	}
	id := r.PathValue("id")
	if id != "" && !isUUID(id) {
		writeError(w, 404, "job not found")
		return
	}
	var saved, status string
	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM employer_profiles WHERE user_id=$1)", owner).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return errors.New("save your company profile before posting a job")
		}
		if id != "" {
			var previous string
			if err := tx.QueryRow(r.Context(), "SELECT status FROM jobs WHERE id=$1 AND employer_id=$2 FOR UPDATE", id, owner).Scan(&previous); err != nil {
				return err
			}
			if !contains([]string{"draft", "rejected"}, previous) {
				return errors.New("only drafts and rejected jobs can be edited; close a published job and create a new listing")
			}
		}
		params := []any{owner, in.Title, in.Description, in.Responsibilities, in.Requirements, in.Benefits, in.Location, in.WorkStyle, in.EmploymentType, in.ExperienceLevel, in.SectorID, in.SalaryMin, in.SalaryMax, in.SalaryCurrency, in.SalaryPeriod, nullIfEmpty(in.Deadline)}
		query := `INSERT INTO jobs(employer_id,title,description,responsibilities,requirements,benefits,location,work_style,employment_type,experience_level,sector_id,salary_min,salary_max,salary_currency,salary_period,deadline) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16::date) RETURNING id::text,status`
		if id != "" {
			params = append(params, id)
			query = `UPDATE jobs SET title=$2,description=$3,responsibilities=$4,requirements=$5,benefits=$6,location=$7,work_style=$8,employment_type=$9,experience_level=$10,sector_id=$11,salary_min=$12,salary_max=$13,salary_currency=$14,salary_period=$15,deadline=$16::date,status='draft',review_note='',updated_at=now() WHERE employer_id=$1 AND id=$17 RETURNING id::text,status`
		}
		return tx.QueryRow(r.Context(), query, params...).Scan(&saved, &status)
	})
	if err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, 404, "job not found")
		case pgCode(err) == "23503":
			writeError(w, 400, "choose an existing sector")
		case pgCode(err) != "":
			writeError(w, 500, "could not save job")
		default:
			writeError(w, 400, err.Error())
		}
		return
	}
	code := 201
	if id != "" {
		code = 200
	}
	writeJSON(w, code, map[string]string{"id": saved, "status": status})
}
func (h *UserHandler) JobStatus(w http.ResponseWriter, r *http.Request) {
	actor, role, _ := currentUser(r)
	admin := strings.HasPrefix(r.URL.Path, "/api/admin/")
	if admin {
		if !requireAdmin(w, r) {
			return
		}
	} else if role != "client" && role != "admin" {
		writeError(w, 403, "an employer account is required")
		return
	}
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, 404, "job not found")
		return
	}
	var in struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if admin {
		note, err := boundedText(in.Note, "review note", 10, 1200)
		if err != nil {
			writeError(w, 400, err.Error())
			return
		}
		in.Note = note
	}
	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		var previous, owner string
		var expired, active bool
		if err := tx.QueryRow(r.Context(), "SELECT j.status,j.employer_id::text,COALESCE(j.deadline<(now() AT TIME ZONE 'Africa/Lagos')::date,false),(u.is_active AND NOT u.is_suspended) FROM jobs j JOIN users u ON u.id=j.employer_id WHERE j.id=$1 FOR UPDATE OF j", id).Scan(&previous, &owner, &expired, &active); err != nil {
			return err
		}
		if !admin && owner != actor {
			return pgx.ErrNoRows
		}
		allowed := false
		if admin {
			allowed = (previous == "pending" && (in.Status == "published" || in.Status == "rejected")) || (previous == "published" && in.Status == "closed")
		} else {
			allowed = ((previous == "draft" || previous == "rejected") && in.Status == "pending") || (previous == "published" && in.Status == "closed")
		}
		if in.Status == "published" && !active {
			return errors.New("the employer account must be active before publication")
		}
		if !allowed {
			return errors.New("this job status change is not allowed")
		}
		if expired && (in.Status == "published" || in.Status == "pending") {
			return errors.New("update the expired deadline before submitting")
		}
		note := in.Note
		if !admin {
			note = "Employer submitted for review"
			if in.Status == "closed" {
				note = "Closed by employer"
			}
		}
		if _, err := tx.Exec(r.Context(), "UPDATE jobs SET status=$2,review_note=$3,updated_at=now() WHERE id=$1", id, in.Status, note); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "INSERT INTO job_reviews(job_id,actor_id,status,note) VALUES($1,$2,$3,$4)", id, actor, in.Status, note)
		return err
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "job not found")
		} else if pgCode(err) != "" {
			writeError(w, 500, "could not update job")
		} else {
			writeError(w, 409, err.Error())
		}
		return
	}
	writeJSON(w, 200, map[string]string{"status": in.Status})
}
