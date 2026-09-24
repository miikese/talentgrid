package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

type UserHandler struct {
	DB *pgxpool.Pool
}

func NewUserHandler(db *pgxpool.Pool) *UserHandler {
	return &UserHandler{DB: db}
}

// Register is a stub — next step is to:
//  1. Decode + validate the incoming JSON (email, password, full_name, role)
//  2. Hash the password (bcrypt or argon2)
//  3. Insert into `users`
//  4. Return the created user (never the password hash)
func (h *UserHandler) Register(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotImplemented)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "register endpoint — not yet implemented",
	})
}

// GetProfile is a stub — next step is to fetch a user by ID from Postgres
// (join in sector, skills, work_experience) and return it, excluding
// password_hash and raw phone (phone stays behind the contact-request flow).
func (h *UserHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotImplemented)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "get profile endpoint — not yet implemented",
		"id":      id,
	})
}
