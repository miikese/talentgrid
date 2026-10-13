package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type contactRequestOut struct {
	ID          string     `json:"id"`
	ClientID    string     `json:"client_id"`
	TalentID    string     `json:"talent_id"`
	OtherName   string     `json:"other_party_name"`
	Message     string     `json:"message"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	RespondedAt *time.Time `json:"responded_at"`
	TalentEmail string     `json:"talent_email,omitempty"`
	TalentPhone string     `json:"talent_phone,omitempty"`
}

type createContactRequestIn struct {
	Message string `json:"message"`
}

// CreateContactRequest lets an authenticated client ask to contact a talent.
// POST /api/talent/{id}/contact-request
func (h *UserHandler) CreateContactRequest(w http.ResponseWriter, r *http.Request) {
	clientID, role, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	if role != "client" {
		writeError(w, http.StatusForbidden, "only client accounts can send contact requests")
		return
	}

	talentID := r.PathValue("id")
	if !isUUID(talentID) {
		writeError(w, http.StatusNotFound, "talent not found")
		return
	}

	var in createContactRequestIn
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Message = strings.TrimSpace(in.Message)
	if utf8.RuneCountInString(in.Message) > 1000 {
		writeError(w, http.StatusBadRequest, "message must be at most 1000 characters")
		return
	}

	// Pre-check so a bad id gives a clean 404 instead of the trigger's raw
	// "talent_id ... is not talent" error.
	var exists bool
	if err := h.DB.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM users WHERE id = $1 AND role = 'talent' AND is_active AND NOT is_suspended)
	`, talentID).Scan(&exists); err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify talent")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "talent not found")
		return
	}
	if talentID == clientID {
		writeError(w, http.StatusBadRequest, "cannot send a request to yourself")
		return
	}

	var out contactRequestOut
	err := h.DB.QueryRow(r.Context(), `
		WITH inserted AS (
			INSERT INTO contact_requests (client_id, talent_id, message)
			VALUES ($1, $2, $3)
			RETURNING id, client_id, talent_id, message, status, created_at, responded_at
		)
		SELECT inserted.id::text, inserted.client_id::text, inserted.talent_id::text,
		       COALESCE(inserted.message, ''), inserted.status::text, inserted.created_at,
		       inserted.responded_at, talent.full_name
		FROM inserted JOIN users talent ON talent.id = inserted.talent_id
	`, clientID, talentID, nullIfEmpty(in.Message)).Scan(
		&out.ID, &out.ClientID, &out.TalentID, &out.Message, &out.Status, &out.CreatedAt, &out.RespondedAt, &out.OtherName)

	if err != nil {
		switch pgCode(err) {
		case "23505": // unique_violation — the partial unique index on pending requests
			writeError(w, http.StatusConflict, "you already have a pending request with this talent")
			return
		case "23503", "23514": // foreign_key / check violation — belt-and-suspenders
			writeError(w, http.StatusBadRequest, "could not create contact request")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not create contact request")
		return
	}

	writeJSON(w, http.StatusCreated, out)
}

// ListMyContactRequests returns the authenticated user's contact requests —
// sent ones for a client, received ones for talent. Optional ?status= filter.
// GET /api/me/contact-requests
func (h *UserHandler) ListMyContactRequests(w http.ResponseWriter, r *http.Request) {
	userID, role, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	status := strings.TrimSpace(r.URL.Query().Get("status"))
	validStatuses := []string{"pending", "approved", "declined"}
	if status != "" && !contains(validStatuses, status) {
		writeError(w, http.StatusBadRequest, "status must be one of: "+strings.Join(validStatuses, ", "))
		return
	}

	var (
		idCol, nameJoinCol, otherNameCol string
	)
	if role == "client" {
		idCol, nameJoinCol, otherNameCol = "client_id", "talent_id", "talent.full_name"
	} else {
		idCol, nameJoinCol, otherNameCol = "talent_id", "client_id", "client.full_name"
	}

	query := `
		SELECT cr.id::text, cr.client_id::text, cr.talent_id::text, COALESCE(cr.message, ''),
		       cr.status::text, cr.created_at, cr.responded_at, ` + otherNameCol + `,
 CASE WHEN cr.status='approved' AND talent.is_active AND NOT talent.is_suspended THEN talent.email ELSE '' END,
 CASE WHEN cr.status='approved' AND talent.is_active AND NOT talent.is_suspended THEN COALESCE(talent.phone,'') ELSE '' END
		FROM contact_requests cr
		JOIN users talent ON talent.id = cr.talent_id
		JOIN users client ON client.id = cr.client_id
		WHERE cr.` + idCol + ` = $1`
	args := []any{userID}
	if status != "" {
		query += " AND cr.status = $2"
		args = append(args, status)
	}
	query += " ORDER BY cr.created_at DESC"
	_ = nameJoinCol // documents intent; join is always both-sided above

	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not fetch contact requests")
		return
	}
	defer rows.Close()

	out := []contactRequestOut{}
	for rows.Next() {
		var c contactRequestOut
		var email, phone string
		if err := rows.Scan(&c.ID, &c.ClientID, &c.TalentID, &c.Message, &c.Status, &c.CreatedAt, &c.RespondedAt, &c.OtherName, &email, &phone); err != nil {
			writeError(w, http.StatusInternalServerError, "could not read contact requests")
			return
		}
		if role == "client" && c.Status == "approved" {
			c.TalentEmail = email
			c.TalentPhone = phone
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "could not read contact requests")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type respondContactRequestIn struct {
	Status string `json:"status"` // "approved" or "declined"
}

// RespondContactRequest lets the talent on a pending request approve or
// decline it. PATCH /api/me/contact-requests/{id}
func (h *UserHandler) RespondContactRequest(w http.ResponseWriter, r *http.Request) {
	talentID, ok := requireTalent(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, "contact request not found")
		return
	}

	var in respondContactRequestIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Status != "approved" && in.Status != "declined" {
		writeError(w, http.StatusBadRequest, `status must be "approved" or "declined"`)
		return
	}

	var out contactRequestOut
	err := h.DB.QueryRow(r.Context(), `
		WITH updated AS (
			UPDATE contact_requests
			SET status = $3::contact_request_status, responded_at = now()
			WHERE id = $1 AND talent_id = $2 AND status = 'pending'
			RETURNING id, client_id, talent_id, message, status, created_at, responded_at
		)
		SELECT updated.id::text, updated.client_id::text, updated.talent_id::text,
		       COALESCE(updated.message, ''), updated.status::text, updated.created_at,
		       updated.responded_at, client.full_name
		FROM updated JOIN users client ON client.id = updated.client_id
	`, id, talentID, in.Status).Scan(
		&out.ID, &out.ClientID, &out.TalentID, &out.Message, &out.Status, &out.CreatedAt, &out.RespondedAt, &out.OtherName)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "no pending contact request found with that id")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not update contact request")
		return
	}
	writeJSON(w, http.StatusOK, out)
}
