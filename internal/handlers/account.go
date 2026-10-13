package handlers

import (
	"net/http"

	"golang.org/x/crypto/bcrypt"

	"github.com/miikese/talentgrid/internal/auth"
)

type changePasswordIn struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// ChangePassword verifies the current password before setting a new one.
// PATCH /api/me/password
func (h *UserHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	var in changePasswordIn
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "new_password must be at least 8 characters")
		return
	}
	if len(in.NewPassword) > 72 {
		writeError(w, http.StatusBadRequest, "new_password must be at most 72 bytes")
		return
	}
	if in.NewPassword == in.CurrentPassword {
		writeError(w, http.StatusBadRequest, "new_password must be different from the current password")
		return
	}

	var currentHash string
	if err := h.DB.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id = $1`, userID).Scan(&currentHash); err != nil {
		writeError(w, http.StatusInternalServerError, "could not verify current password")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(in.CurrentPassword)) != nil {
		writeError(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not process new password")
		return
	}
	if _, err := h.DB.Exec(r.Context(), `UPDATE users SET password_hash = $1, token_version=token_version+1 WHERE id = $2`, string(newHash), userID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not update password")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated"})
}

// DeactivateAccount marks the authenticated user's own account inactive.
// They can no longer log in normally afterwards — see ReactivateAccount.
// POST /api/me/deactivate
func (h *UserHandler) DeactivateAccount(w http.ResponseWriter, r *http.Request) {
	userID, _, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	if _, err := h.DB.Exec(r.Context(), `UPDATE users SET is_active = false, token_version=token_version+1 WHERE id = $1`, userID); err != nil {
		writeError(w, http.StatusInternalServerError, "could not deactivate account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "account deactivated"})
}

// ReactivateAccount verifies email + password (like Login) but, unlike
// Login, succeeds even when the account is currently inactive, and flips
// is_active back on. This is the only way back in after deactivating,
// since a normal Login deliberately refuses inactive accounts.
// POST /api/users/reactivate
func (h *UserHandler) ReactivateAccount(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	var (
		userID       string
		passwordHash string
		role         string
		isActive     bool
		isSuspended  bool
		tokenVersion int
	)
	err := h.DB.QueryRow(r.Context(), `
		SELECT id, password_hash, role, is_active, is_suspended, token_version FROM users WHERE LOWER(email) = LOWER($1)
	`, req.Email).Scan(&userID, &passwordHash, &role, &isActive, &isSuspended, &tokenVersion)

	invalidMsg := "invalid email or password"
	if err != nil || bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, invalidMsg)
		return
	}

	if isSuspended {
		writeError(w, 403, "this account is suspended; contact support")
		return
	}
	if !isActive {
		if _, err := h.DB.Exec(r.Context(), `UPDATE users SET is_active = true WHERE id = $1`, userID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not reactivate account")
			return
		}
	}

	token, err := auth.GenerateToken(userID, role, h.JWTSecret, tokenVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token, "role": role})
}
