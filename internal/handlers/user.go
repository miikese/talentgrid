package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/miikese/talentgrid/internal/auth"
	"github.com/miikese/talentgrid/internal/models"
)

type UserHandler struct {
	DB        *pgxpool.Pool
	JWTSecret string
}

func NewUserHandler(db *pgxpool.Pool, jwtSecret string) *UserHandler {
	return &UserHandler{DB: db, JWTSecret: jwtSecret}
}

// registerRequest is the expected JSON body for POST /api/users/register.
type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Role     string `json:"role"` // "talent" or "client" only — admin accounts aren't self-service
}

// loginRequest is the expected JSON body for POST /api/users/login.
type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// Register creates a new user account.
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Role = strings.TrimSpace(strings.ToLower(req.Role))

	// ---- Validation ----
	if req.Email == "" || !strings.Contains(req.Email, "@") || len(req.Email) > 254 {
		writeError(w, http.StatusBadRequest, "a valid email is required")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	// bcrypt only uses the first 72 bytes and rejects longer input outright.
	if len(req.Password) > 72 {
		writeError(w, http.StatusBadRequest, "password must be at most 72 bytes")
		return
	}
	if req.FullName == "" || utf8.RuneCountInString(req.FullName) > 100 {
		writeError(w, http.StatusBadRequest, "full_name is required (max 100 characters)")
		return
	}
	if req.Role != "talent" && req.Role != "client" {
		writeError(w, http.StatusBadRequest, `role must be "talent" or "client"`)
		return
	}

	// ---- Hash the password (bcrypt handles its own salt) ----
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not process password")
		return
	}

	// ---- Insert into Postgres ----
	var user models.User
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO users (email, password_hash, full_name, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, email, full_name, role, availability, profile_completeness, is_active, created_at, updated_at
	`, req.Email, string(hash), req.FullName, req.Role).Scan(
		&user.ID, &user.Email, &user.FullName, &user.Role,
		&user.Availability, &user.ProfileCompleteness, &user.IsActive,
		&user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			writeError(w, http.StatusConflict, "an account with this email already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not create account")
		return
	}

	writeJSON(w, http.StatusCreated, user)
}

// Login verifies email + password and returns a signed JWT on success.
func (h *UserHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	var (
		userID       string
		passwordHash string
		role         string
		isActive     bool
		isSuspended  bool
		tokenVersion int
	)

	err := h.DB.QueryRow(r.Context(), `
		SELECT id, password_hash, role, is_active, is_suspended, token_version
		FROM users WHERE LOWER(email) = $1
	`, req.Email).Scan(&userID, &passwordHash, &role, &isActive, &isSuspended, &tokenVersion)

	// Deliberately vague error for both "no such user" and "wrong password" —
	// distinguishing them lets an attacker enumerate valid emails.
	invalidMsg := "invalid email or password"

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, invalidMsg)
			return
		}
		writeError(w, http.StatusInternalServerError, "could not process login")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, invalidMsg)
		return
	}

	if isSuspended {
		writeError(w, 403, "this account is suspended; contact support")
		return
	}

	// Checked after the password so a deactivated account's existence isn't
	// revealed to someone who doesn't know its password.
	if !isActive {
		writeError(w, http.StatusForbidden, "this account has been deactivated")
		return
	}

	token, err := auth.GenerateToken(userID, role, h.JWTSecret, tokenVersion)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"token": token,
		"role":  role,
	})
}
