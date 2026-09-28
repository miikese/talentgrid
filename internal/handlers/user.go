package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/miikese/talentgrid/internal/auth"
	"github.com/miikese/talentgrid/internal/middleware"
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)
	req.Role = strings.TrimSpace(strings.ToLower(req.Role))

	// ---- Validation ----
	if req.Email == "" || !strings.Contains(req.Email, "@") {
		writeError(w, http.StatusBadRequest, "a valid email is required")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if req.FullName == "" {
		writeError(w, http.StatusBadRequest, "full_name is required")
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	var (
		userID       string
		passwordHash string
		role         string
		isActive     bool
	)

	err := h.DB.QueryRow(r.Context(), `
		SELECT id, password_hash, role, is_active
		FROM users WHERE LOWER(email) = $1
	`, req.Email).Scan(&userID, &passwordHash, &role, &isActive)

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

	if !isActive {
		writeError(w, http.StatusForbidden, "this account has been deactivated")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		writeError(w, http.StatusUnauthorized, invalidMsg)
		return
	}

	token, err := auth.GenerateToken(userID, role, h.JWTSecret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate token")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"token": token,
		"role":  role,
	})
}

// GetProfile fetches a user by ID (public — no auth required to view a profile).
func (h *UserHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.fetchAndWriteUser(w, r, id)
}

// GetMe returns the profile of the currently authenticated user, identified
// via the JWT the RequireAuth middleware already verified.
func (h *UserHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	h.fetchAndWriteUser(w, r, userID)
}

// setSectorRequest is the expected JSON body for PUT /api/me/sector.
type setSectorRequest struct {
	SectorID    int  `json:"sector_id"`
	SubsectorID *int `json:"subsector_id"` // optional — null if the sector has no subsector chosen
}

// SetSector lets the authenticated user choose (or change) their primary
// sector and, optionally, subsector. Upserts into user_sector since a user
// has at most one sector row (PRIMARY KEY(user_id)).
func (h *UserHandler) SetSector(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	var req setSectorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.SectorID == 0 {
		writeError(w, http.StatusBadRequest, "sector_id is required")
		return
	}

	_, err := h.DB.Exec(r.Context(), `
		INSERT INTO user_sector (user_id, sector_id, subsector_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE
		SET sector_id = EXCLUDED.sector_id, subsector_id = EXCLUDED.subsector_id
	`, userID, req.SectorID, req.SubsectorID)

	if err != nil {
		var pgErr *pgconn.PgError
		// 23503 = foreign_key_violation — covers both "sector_id doesn't
		// exist" and "subsector_id doesn't belong to that sector" (the
		// latter is caught by the composite FK on user_sector).
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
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

func (h *UserHandler) fetchAndWriteUser(w http.ResponseWriter, r *http.Request, id string) {
	var user models.User
	err := h.DB.QueryRow(r.Context(), `
		SELECT id, email, full_name, role, COALESCE(bio, ''), COALESCE(location, ''),
		       availability, profile_completeness, COALESCE(avatar_url, ''), is_active,
		       created_at, updated_at
		FROM users WHERE id = $1
	`, id).Scan(
		&user.ID, &user.Email, &user.FullName, &user.Role, &user.Bio,
		&user.Location, &user.Availability, &user.ProfileCompleteness,
		&user.AvatarURL, &user.IsActive, &user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not fetch user")
		return
	}

	writeJSON(w, http.StatusOK, user)
}
