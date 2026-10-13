package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type talentSummary struct {
	ID                  string     `json:"id"`
	FullName            string     `json:"full_name"`
	Bio                 string     `json:"bio"`
	Location            string     `json:"location"`
	Availability        string     `json:"availability"`
	RateMin             *float64   `json:"rate_min"`
	RateMax             *float64   `json:"rate_max"`
	RateType            *string    `json:"rate_type"`
	RemotePref          string     `json:"remote_pref"`
	AvatarURL           string     `json:"avatar_url"`
	ProfileCompleteness int        `json:"profile_completeness"`
	Sector              *refOut    `json:"sector"`
	Subsector           *refOut    `json:"subsector"`
	Skills              []skillOut `json:"skills"`
}

const (
	defaultPageSize = 20
	maxPageSize     = 50
	maxPage         = 10000
	bioPreviewRunes = 200
)

// likeEscaper escapes LIKE wildcards so user text is matched literally.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// intParam parses an optional positive-integer query parameter.
func intParam(r *http.Request, name string, def int) (int, error) {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

// ListTalent is the client-facing search: active talent profiles, filterable by
//
//	sector=<slug>  subsector=<slug> (needs sector)  skill=<name> (repeatable or
//	comma-separated; a profile must have ALL of them)  location=<text>
//	availability=open|engaged|unavailable  q=<free text over name and bio>
//	page=<n>  limit=<n, max 50>
func (h *CatalogHandler) ListTalent(w http.ResponseWriter, r *http.Request) {
	qp := r.URL.Query()

	sector := strings.ToLower(strings.TrimSpace(qp.Get("sector")))
	subsector := strings.ToLower(strings.TrimSpace(qp.Get("subsector")))
	location := strings.TrimSpace(qp.Get("location"))
	availability := strings.TrimSpace(qp.Get("availability"))
	text := strings.TrimSpace(qp.Get("q"))
	remote := strings.TrimSpace(qp.Get("remote"))
	order := qp.Get("sort")
	sortSQL := map[string]string{"": "u.profile_completeness DESC, u.created_at DESC, u.id", "profile": "u.profile_completeness DESC, u.created_at DESC, u.id", "recent": "u.created_at DESC, u.id", "name": "LOWER(u.full_name), u.id"}[order]
	if sortSQL == "" {
		writeError(w, 400, "sort must be profile, recent or name")
		return
	}
	if remote != "" && !contains([]string{"remote", "onsite", "hybrid", "any"}, remote) {
		writeError(w, 400, "invalid work preference")
		return
	}

	if subsector != "" && sector == "" {
		writeError(w, http.StatusBadRequest, "subsector requires sector")
		return
	}
	if availability != "" && !contains(availabilityValues, availability) {
		writeError(w, http.StatusBadRequest, "availability must be one of: "+strings.Join(availabilityValues, ", "))
		return
	}
	if utf8.RuneCountInString(location) > 100 || utf8.RuneCountInString(text) > 100 {
		writeError(w, http.StatusBadRequest, "location and q must be at most 100 characters")
		return
	}

	var skillNames []string
	seen := map[string]bool{}
	for _, raw := range qp["skill"] {
		for _, part := range strings.Split(raw, ",") {
			name := strings.ToLower(strings.TrimSpace(part))
			if name != "" && !seen[name] {
				seen[name] = true
				skillNames = append(skillNames, name)
			}
		}
	}
	if len(skillNames) > 10 {
		writeError(w, http.StatusBadRequest, "at most 10 skills can be filtered at once")
		return
	}

	page, err := intParam(r, "page", 1)
	if err == nil && page > maxPage {
		err = fmt.Errorf("page must be at most %d", maxPage)
	}
	var limit int
	if err == nil {
		limit, err = intParam(r, "limit", defaultPageSize)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}

	// Build the WHERE clause with positional args — user input is never
	// concatenated into the SQL text.
	where := []string{"u.role = 'talent'", "u.is_active", "NOT u.is_suspended"}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if sector != "" {
		where = append(where, "sec.slug = "+arg(sector))
	}
	if subsector != "" {
		where = append(where, "sub.slug = "+arg(subsector))
	}
	if location != "" {
		where = append(where, `u.location ILIKE '%' || `+arg(likeEscaper.Replace(location))+` || '%' ESCAPE '\'`)
	}
	if availability != "" {
		where = append(where, "u.availability = "+arg(availability)+"::availability_status")
	}
	if remote != "" {
		where = append(where, "u.remote_pref = "+arg(remote)+"::remote_preference")
	}
	if text != "" {
		where = append(where, "(u.search_vector @@ websearch_to_tsquery('english', "+arg(text)+"::text) OR u.full_name ILIKE "+arg("%"+likeEscaper.Replace(text)+"%")+" ESCAPE '\\' OR EXISTS (SELECT 1 FROM user_skills qs JOIN skills sk ON sk.id=qs.skill_id WHERE qs.user_id=u.id AND sk.name ILIKE "+arg("%"+likeEscaper.Replace(text)+"%")+" ESCAPE '\\'))")
	}
	if len(skillNames) > 0 {
		names := arg(skillNames)
		count := arg(len(skillNames))
		where = append(where, `u.id IN (
			SELECT us2.user_id FROM user_skills us2
			JOIN skills sk ON sk.id = us2.skill_id
			WHERE LOWER(sk.name) = ANY(`+names+`::text[])
			GROUP BY us2.user_id
			HAVING COUNT(DISTINCT sk.id) = `+count+`::int)`)
	}

	fromWhere := `
		FROM users u
		LEFT JOIN user_sector us ON us.user_id = u.id
		LEFT JOIN sectors sec ON sec.id = us.sector_id
		LEFT JOIN subsectors sub ON sub.id = us.subsector_id
		WHERE ` + strings.Join(where, " AND ")

	var total int
	if err := h.DB.QueryRow(r.Context(), "SELECT COUNT(*)"+fromWhere, args...).Scan(&total); err != nil {
		writeError(w, http.StatusInternalServerError, "could not search talent")
		return
	}

	offset := (page - 1) * limit
	rows, err := h.DB.Query(r.Context(), `
		SELECT u.id::text, u.full_name, COALESCE(u.bio, ''), COALESCE(u.location, ''),
		       COALESCE(u.availability::text, ''), u.rate_min, u.rate_max, u.rate_type::text,
		       COALESCE(u.avatar_url, ''), u.profile_completeness, COALESCE(u.remote_pref::text, ''),
		       sec.id, sec.name, sec.slug, sub.id, sub.name, sub.slug`+fromWhere+`
		ORDER BY `+sortSQL+`
		LIMIT `+arg(limit)+` OFFSET `+arg(offset), args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not search talent")
		return
	}
	defer rows.Close()

	data := []*talentSummary{}
	byID := map[string]*talentSummary{}
	ids := []string{}
	for rows.Next() {
		var (
			t                talentSummary
			pc               int16
			secID, subID     *int
			secName, secSlug *string
			subName, subSlug *string
		)
		if err := rows.Scan(&t.ID, &t.FullName, &t.Bio, &t.Location, &t.Availability,
			&t.RateMin, &t.RateMax, &t.RateType, &t.AvatarURL, &pc, &t.RemotePref,
			&secID, &secName, &secSlug, &subID, &subName, &subSlug); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read search results")
			return
		}
		t.ProfileCompleteness = int(pc)
		t.Skills = []skillOut{}
		if runes := []rune(t.Bio); len(runes) > bioPreviewRunes {
			t.Bio = string(runes[:bioPreviewRunes]) + "…"
		}
		if secID != nil {
			t.Sector = &refOut{ID: *secID, Name: *secName, Slug: *secSlug}
		}
		if subID != nil {
			t.Subsector = &refOut{ID: *subID, Name: *subName, Slug: *subSlug}
		}
		data = append(data, &t)
		byID[t.ID] = &t
		ids = append(ids, t.ID)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read search results")
		return
	}
	rows.Close()

	// Attach skills for just this page of results in one extra query.
	if len(ids) > 0 {
		srows, err := h.DB.Query(r.Context(), `
			SELECT us.user_id::text, s.id, s.name
			FROM user_skills us JOIN skills s ON s.id = us.skill_id
			WHERE us.user_id = ANY($1::uuid[]) ORDER BY s.name
		`, ids)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not load skills")
			return
		}
		defer srows.Close()
		for srows.Next() {
			var uid string
			var sk skillOut
			if err := srows.Scan(&uid, &sk.ID, &sk.Name); err != nil {
				writeError(w, http.StatusInternalServerError, "could not read skills")
				return
			}
			if t, ok := byID[uid]; ok {
				t.Skills = append(t.Skills, sk)
			}
		}
		if err := srows.Err(); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read skills")
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data":  data,
		"page":  page,
		"limit": limit,
		"total": total,
	})
}
