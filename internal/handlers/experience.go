package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const maxExperiencePerUser = 50

type experienceIn struct {
	CompanyName string  `json:"company_name"`
	RoleTitle   string  `json:"role_title"`
	Location    string  `json:"location"`
	StartDate   string  `json:"start_date"` // YYYY-MM-DD
	EndDate     *string `json:"end_date"`   // YYYY-MM-DD, null/omitted = current role
	Description string  `json:"description"`
}

const dateLayout = "2006-01-02"

// validate trims the input in place and returns a user-facing error message,
// or "" when everything is fine.
func (in *experienceIn) validate() string {
	in.CompanyName = strings.TrimSpace(in.CompanyName)
	in.RoleTitle = strings.TrimSpace(in.RoleTitle)
	in.Location = strings.TrimSpace(in.Location)
	in.Description = strings.TrimSpace(in.Description)
	in.StartDate = strings.TrimSpace(in.StartDate)

	switch {
	case in.CompanyName == "" || utf8.RuneCountInString(in.CompanyName) > 120:
		return "company_name is required (max 120 characters)"
	case in.RoleTitle == "" || utf8.RuneCountInString(in.RoleTitle) > 120:
		return "role_title is required (max 120 characters)"
	case utf8.RuneCountInString(in.Location) > 100:
		return "location must be at most 100 characters"
	case utf8.RuneCountInString(in.Description) > 2000:
		return "description must be at most 2000 characters"
	}

	start, err := time.Parse(dateLayout, in.StartDate)
	if err != nil {
		return "start_date is required in YYYY-MM-DD format"
	}
	if in.EndDate != nil {
		e := strings.TrimSpace(*in.EndDate)
		if e == "" {
			in.EndDate = nil
		} else {
			end, err := time.Parse(dateLayout, e)
			if err != nil {
				return "end_date must be in YYYY-MM-DD format (or null for a current role)"
			}
			if end.Before(start) {
				return "end_date cannot be before start_date"
			}
			in.EndDate = &e
		}
	}
	return ""
}

// nullIfEmpty converts "" to a SQL NULL.
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// AddExperience adds a work-experience entry to the authenticated talent's profile.
func (h *UserHandler) AddExperience(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireTalent(w, r)
	if !ok {
		return
	}
	var in experienceIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	var out experienceOut
	tooMany := false
	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(r.Context(), `SELECT COUNT(*) FROM work_experience WHERE user_id = $1`, userID).Scan(&n); err != nil {
			return err
		}
		if n >= maxExperiencePerUser {
			tooMany = true
			return errors.New("too many experience entries")
		}
		var err error
		out, err = scanExperience(tx.QueryRow(r.Context(), `
			INSERT INTO work_experience (user_id, company_name, role_title, location, start_date, end_date, description)
			VALUES ($1, $2, $3, $4, $5::date, $6::date, $7)
			RETURNING `+experienceCols,
			userID, in.CompanyName, in.RoleTitle, nullIfEmpty(in.Location), in.StartDate, in.EndDate, nullIfEmpty(in.Description)))
		if err != nil {
			return err
		}
		return recomputeCompleteness(r.Context(), tx, userID)
	})
	if err != nil {
		if tooMany {
			writeError(w, http.StatusConflict, "maximum of 50 experience entries reached")
			return
		}
		if pgCode(err) == "23514" {
			writeError(w, http.StatusBadRequest, "end_date cannot be before start_date")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not add experience")
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// UpdateExperience replaces the fields of one of the user's own entries.
func (h *UserHandler) UpdateExperience(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireTalent(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "experience entry not found")
		return
	}
	var in experienceIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if msg := in.validate(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	// The WHERE clause includes user_id so users can only touch their own rows.
	out, err := scanExperience(h.DB.QueryRow(r.Context(), `
		UPDATE work_experience
		SET company_name = $3, role_title = $4, location = $5,
		    start_date = $6::date, end_date = $7::date, description = $8
		WHERE id = $1 AND user_id = $2
		RETURNING `+experienceCols,
		id, userID, in.CompanyName, in.RoleTitle, nullIfEmpty(in.Location), in.StartDate, in.EndDate, nullIfEmpty(in.Description)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "experience entry not found")
			return
		}
		if pgCode(err) == "23514" {
			writeError(w, http.StatusBadRequest, "end_date cannot be before start_date")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not update experience")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// DeleteExperience removes one of the user's own entries.
func (h *UserHandler) DeleteExperience(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireTalent(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "experience entry not found")
		return
	}

	notFound := false
	err := h.inTx(r.Context(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `DELETE FROM work_experience WHERE id = $1 AND user_id = $2`, id, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			notFound = true
			return errors.New("not found")
		}
		return recomputeCompleteness(r.Context(), tx, userID)
	})
	if err != nil {
		if notFound {
			writeError(w, http.StatusNotFound, "experience entry not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not delete experience")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
