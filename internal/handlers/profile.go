package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// ---------- Output types ----------

type refOut struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type experienceOut struct {
	ID          string  `json:"id"`
	CompanyName string  `json:"company_name"`
	RoleTitle   string  `json:"role_title"`
	Location    string  `json:"location"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date"` // null = current role
	Description string  `json:"description"`
}

// profileOut is the full profile. Email and Phone are only ever filled in for
// the owner (GET /api/me); the public view leaves them empty and omitted.
type profileOut struct {
	ID                  string          `json:"id"`
	FullName            string          `json:"full_name"`
	Role                string          `json:"role"`
	Email               string          `json:"email,omitempty"`
	Phone               string          `json:"phone,omitempty"`
	Bio                 string          `json:"bio"`
	Location            string          `json:"location"`
	RemotePref          string          `json:"remote_pref"`
	Availability        string          `json:"availability"`
	RateMin             *float64        `json:"rate_min"`
	RateMax             *float64        `json:"rate_max"`
	RateType            *string         `json:"rate_type"`
	AvatarURL           string          `json:"avatar_url"`
	ProfileCompleteness int             `json:"profile_completeness"`
	Sector              *refOut         `json:"sector"`
	Subsector           *refOut         `json:"subsector"`
	Skills              []skillOut      `json:"skills"`
	Experience          []experienceOut `json:"experience"`
	CreatedAt           time.Time       `json:"created_at"`
}

const experienceCols = `id::text, company_name, role_title, COALESCE(location, ''),
	to_char(start_date, 'YYYY-MM-DD'), to_char(end_date, 'YYYY-MM-DD'), COALESCE(description, '')`

func scanExperience(row pgx.Row) (experienceOut, error) {
	var e experienceOut
	err := row.Scan(&e.ID, &e.CompanyName, &e.RoleTitle, &e.Location, &e.StartDate, &e.EndDate, &e.Description)
	return e, err
}

// loadProfile assembles a user's full profile. With owner=false it behaves as
// the public view: only active talent accounts are visible (anything else is
// pgx.ErrNoRows) and email/phone are never included.
func (h *UserHandler) loadProfile(ctx context.Context, id string, owner bool) (*profileOut, error) {
	if !isUUID(id) {
		return nil, pgx.ErrNoRows
	}

	var (
		p        profileOut
		email    string
		phone    string
		isActive bool
		pc       int16
	)
	err := h.DB.QueryRow(ctx, `
		SELECT id::text, email, COALESCE(phone, ''), full_name, role::text,
		       COALESCE(bio, ''), COALESCE(location, ''), COALESCE(remote_pref::text, ''),
		       COALESCE(availability::text, ''), rate_min, rate_max, rate_type::text,
		       COALESCE(avatar_url, ''), profile_completeness, is_active, created_at
		FROM users WHERE id = $1
	`, id).Scan(&p.ID, &email, &phone, &p.FullName, &p.Role,
		&p.Bio, &p.Location, &p.RemotePref,
		&p.Availability, &p.RateMin, &p.RateMax, &p.RateType,
		&p.AvatarURL, &pc, &isActive, &p.CreatedAt)
	if err != nil {
		return nil, err
	}
	p.ProfileCompleteness = int(pc)

	if !owner {
		if p.Role != "talent" || !isActive {
			return nil, pgx.ErrNoRows
		}
	} else {
		p.Email = email
		p.Phone = phone
	}

	// Sector + optional subsector
	var (
		secID          int
		secName        string
		secSlug        string
		subID          *int
		subName, subSl *string
	)
	err = h.DB.QueryRow(ctx, `
		SELECT s.id, s.name, s.slug, ss.id, ss.name, ss.slug
		FROM user_sector us
		JOIN sectors s ON s.id = us.sector_id
		LEFT JOIN subsectors ss ON ss.id = us.subsector_id
		WHERE us.user_id = $1
	`, id).Scan(&secID, &secName, &secSlug, &subID, &subName, &subSl)
	switch {
	case err == nil:
		p.Sector = &refOut{ID: secID, Name: secName, Slug: secSlug}
		if subID != nil {
			p.Subsector = &refOut{ID: *subID, Name: *subName, Slug: *subSl}
		}
	case errors.Is(err, pgx.ErrNoRows):
		// no sector chosen yet
	default:
		return nil, err
	}

	// Skills
	p.Skills = []skillOut{}
	rows, err := h.DB.Query(ctx, `
		SELECT s.id, s.name FROM user_skills us
		JOIN skills s ON s.id = us.skill_id
		WHERE us.user_id = $1 ORDER BY s.name
	`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var sk skillOut
		if err := rows.Scan(&sk.ID, &sk.Name); err != nil {
			rows.Close()
			return nil, err
		}
		p.Skills = append(p.Skills, sk)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Work experience, newest first
	p.Experience = []experienceOut{}
	erows, err := h.DB.Query(ctx, `
		SELECT `+experienceCols+` FROM work_experience
		WHERE user_id = $1 ORDER BY start_date DESC, created_at DESC
	`, id)
	if err != nil {
		return nil, err
	}
	for erows.Next() {
		e, err := scanExperience(erows)
		if err != nil {
			erows.Close()
			return nil, err
		}
		p.Experience = append(p.Experience, e)
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return nil, err
	}

	return &p, nil
}

// GetProfile is the public view of a talent profile (no auth required).
func (h *UserHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	p, err := h.loadProfile(r.Context(), r.PathValue("id"), false)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not fetch user")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// GetMe returns the authenticated user's own full profile, including email
// and phone.
func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	p, err := h.loadProfile(r.Context(), userID, true)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not fetch user")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ---------- PATCH /api/me ----------

var phoneRe = regexp.MustCompile(`^\+?[0-9 ()\-]{7,25}$`)

func validPhone(s string) string {
	if !phoneRe.MatchString(s) {
		return "phone may only contain digits, spaces, + ( ) -"
	}
	digits := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits < 7 || digits > 15 {
		return "phone must contain between 7 and 15 digits"
	}
	return ""
}

func validAvatar(s string) string {
	if !strings.HasPrefix(s, "https://") || strings.ContainsAny(s, " \t\r\n") {
		return "avatar_url must be an https:// URL without spaces"
	}
	return ""
}

type stringField struct {
	key      string
	col      string
	max      int
	nullable bool // empty/null clears the column
	oneOf    []string
	validate func(string) string
}

var (
	remotePrefValues   = []string{"remote", "onsite", "hybrid", "any"}
	availabilityValues = []string{"open", "engaged", "unavailable"}
	rateTypeValues     = []string{"hourly", "project", "monthly"}
)

var profileStringFields = []stringField{
	{key: "full_name", col: "full_name", max: 100},
	{key: "bio", col: "bio", max: 2000, nullable: true},
	{key: "location", col: "location", max: 100, nullable: true},
	{key: "phone", col: "phone", max: 25, nullable: true, validate: validPhone},
	{key: "avatar_url", col: "avatar_url", max: 500, nullable: true, validate: validAvatar},
	{key: "remote_pref", col: "remote_pref", max: 20, nullable: true, oneOf: remotePrefValues},
	{key: "availability", col: "availability", max: 20, oneOf: availabilityValues},
	{key: "rate_type", col: "rate_type", max: 20, nullable: true, oneOf: rateTypeValues},
}

const maxRate = 99999999.99 // NUMERIC(10,2)

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// UpdateProfile applies a partial update: only the keys present in the JSON
// body are changed, and sending null (or "") for a nullable field clears it.
func (h *UserHandler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil || raw == nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: expected a JSON object")
		return
	}
	if len(raw) == 0 {
		writeError(w, http.StatusBadRequest, "no fields to update")
		return
	}

	// Reject unknown keys up front so typos don't silently do nothing.
	known := map[string]bool{"rate_min": true, "rate_max": true}
	for _, f := range profileStringFields {
		known[f.key] = true
	}
	for key := range raw {
		if !known[key] {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("unknown field %q", key))
			return
		}
	}

	var (
		sets []string
		args []any
	)
	add := func(col string, val any) {
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	for _, f := range profileStringFields {
		rawVal, present := raw[f.key]
		if !present {
			continue
		}
		var sp *string
		if err := json.Unmarshal(rawVal, &sp); err != nil {
			writeError(w, http.StatusBadRequest, f.key+" must be a string")
			return
		}
		if sp == nil || strings.TrimSpace(*sp) == "" {
			if !f.nullable {
				writeError(w, http.StatusBadRequest, f.key+" cannot be empty")
				return
			}
			add(f.col, nil)
			continue
		}
		s := strings.TrimSpace(*sp)
		if utf8.RuneCountInString(s) > f.max {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be at most %d characters", f.key, f.max))
			return
		}
		if len(f.oneOf) > 0 && !contains(f.oneOf, s) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be one of: %s", f.key, strings.Join(f.oneOf, ", ")))
			return
		}
		if f.validate != nil {
			if msg := f.validate(s); msg != "" {
				writeError(w, http.StatusBadRequest, msg)
				return
			}
		}
		add(f.col, s)
	}

	var minV, maxV *float64
	for _, rf := range []struct {
		key string
		dst **float64
	}{{"rate_min", &minV}, {"rate_max", &maxV}} {
		rawVal, present := raw[rf.key]
		if !present {
			continue
		}
		var fp *float64
		if err := json.Unmarshal(rawVal, &fp); err != nil {
			writeError(w, http.StatusBadRequest, rf.key+" must be a number")
			return
		}
		if fp != nil && (*fp < 0 || *fp > maxRate) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("%s must be between 0 and %.2f", rf.key, maxRate))
			return
		}
		*rf.dst = fp
		if fp == nil {
			add(rf.key, nil)
		} else {
			add(rf.key, *fp)
		}
	}
	if minV != nil && maxV != nil && *minV > *maxV {
		writeError(w, http.StatusBadRequest, "rate_min cannot be greater than rate_max")
		return
	}

	args = append(args, userID)
	query := fmt.Sprintf("UPDATE users SET %s WHERE id = $%d", strings.Join(sets, ", "), len(args))

	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), query, args...); err != nil {
			return err
		}
		return recomputeCompleteness(r.Context(), tx, userID)
	})
	if err != nil {
		// 23514 = check_violation: e.g. the new rate_min exceeds the stored rate_max.
		if pgCode(err) == "23514" {
			writeError(w, http.StatusBadRequest, "rate_min cannot be greater than rate_max")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not update profile")
		return
	}

	p, err := h.loadProfile(r.Context(), userID, true)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "profile updated but could not be reloaded")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ---------- PUT /api/me/sector ----------

type setSectorRequest struct {
	SectorID    int  `json:"sector_id"`
	SubsectorID *int `json:"subsector_id"` // optional — null if no subsector chosen
}

// SetSector lets a talent user choose (or change) their primary sector and,
// optionally, subsector. Upserts into user_sector (one row per user).
func (h *UserHandler) SetSector(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireTalent(w, r)
	if !ok {
		return
	}

	var req setSectorRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.SectorID <= 0 {
		writeError(w, http.StatusBadRequest, "sector_id is required")
		return
	}

	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO user_sector (user_id, sector_id, subsector_id)
			VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE
			SET sector_id = EXCLUDED.sector_id, subsector_id = EXCLUDED.subsector_id
		`, userID, req.SectorID, req.SubsectorID); err != nil {
			return err
		}
		return recomputeCompleteness(r.Context(), tx, userID)
	})
	if err != nil {
		// 23503 = foreign_key_violation: unknown sector, or a subsector that
		// doesn't belong to that sector (caught by the composite FK).
		if pgCode(err) == "23503" {
			writeError(w, http.StatusBadRequest, "invalid sector or subsector")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not update sector")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sector_id":    req.SectorID,
		"subsector_id": req.SubsectorID,
	})
}

// ---------- PUT /api/me/skills ----------

const maxSkillsPerUser = 30

type setSkillsRequest struct {
	SkillIDs *[]int `json:"skill_ids"` // pointer so a missing field is distinguishable from []
}

// SetSkills replaces the user's whole skill list with the given ids
// (send [] to clear it). All-or-nothing: an unknown id changes nothing.
func (h *UserHandler) SetSkills(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireTalent(w, r)
	if !ok {
		return
	}

	var req setSkillsRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.SkillIDs == nil {
		writeError(w, http.StatusBadRequest, "skill_ids is required (use [] to clear)")
		return
	}

	seen := map[int]bool{}
	ids := []int{}
	for _, id := range *req.SkillIDs {
		if id <= 0 {
			writeError(w, http.StatusBadRequest, "skill_ids must be positive integers")
			return
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > maxSkillsPerUser {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("at most %d skills allowed", maxSkillsPerUser))
		return
	}

	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `DELETE FROM user_skills WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err := tx.Exec(r.Context(), `
				INSERT INTO user_skills (user_id, skill_id)
				SELECT $1::uuid, unnest($2::int[])
			`, userID, ids); err != nil {
				return err
			}
		}
		return recomputeCompleteness(r.Context(), tx, userID)
	})
	if err != nil {
		if pgCode(err) == "23503" {
			writeError(w, http.StatusBadRequest, "one or more skill ids do not exist")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not update skills")
		return
	}

	skills := []skillOut{}
	rows, err := h.DB.Query(r.Context(), `
		SELECT s.id, s.name FROM user_skills us
		JOIN skills s ON s.id = us.skill_id
		WHERE us.user_id = $1 ORDER BY s.name
	`, userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "skills updated but could not be reloaded")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var sk skillOut
		if err := rows.Scan(&sk.ID, &sk.Name); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read skills")
			return
		}
		skills = append(skills, sk)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read skills")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}
