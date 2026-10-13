package handlers

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/miikese/talentgrid/internal/auth"
)

type supportMessageIn struct {
	Email   string `json:"email"` // required only if not logged in
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// optionalUser reads and verifies a Bearer token if one is present, without
// requiring it — support messages can come from a logged-in or anonymous
// visitor. Returns "" if there's no valid token.
func (h *UserHandler) optionalUserID(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return ""
	}
	token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	claims, err := auth.ParseToken(token, h.JWTSecret)
	if err != nil {
		return ""
	}
	var active bool
	if err := h.DB.QueryRow(r.Context(), "SELECT is_active AND NOT is_suspended AND token_version=$2 FROM users WHERE id=$1", claims.UserID, claims.TokenVersion).Scan(&active); err != nil || !active {
		return ""
	}
	return claims.UserID
}

var emailRe = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

// SubmitSupportMessage lets anyone contact support, logged in or not.
// POST /api/support
func (h *UserHandler) SubmitSupportMessage(w http.ResponseWriter, r *http.Request) {
	var in supportMessageIn
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	in.Subject = strings.TrimSpace(in.Subject)
	in.Message = strings.TrimSpace(in.Message)

	if in.Subject == "" || utf8.RuneCountInString(in.Subject) > 200 {
		writeError(w, http.StatusBadRequest, "subject is required (max 200 characters)")
		return
	}
	if in.Message == "" || utf8.RuneCountInString(in.Message) > 5000 {
		writeError(w, http.StatusBadRequest, "message is required (max 5000 characters)")
		return
	}

	userID := h.optionalUserID(r)
	if userID == "" {
		if in.Email == "" || !emailRe.MatchString(in.Email) || len(in.Email) > 254 {
			writeError(w, http.StatusBadRequest, "a valid email is required when not logged in")
			return
		}
	}

	var id string
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO support_messages (user_id, email, subject, message)
		VALUES (NULLIF($1, '')::uuid, NULLIF($2, ''), $3, $4)
		RETURNING id::text
	`, userID, in.Email, in.Subject, in.Message).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not submit support message")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]string{
		"id":      id,
		"message": "your message has been saved for support review",
	})
}
