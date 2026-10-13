package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/miikese/talentgrid/internal/auth"
)

type contextKey string

const (
	UserIDKey       contextKey = "user_id"
	RoleKey         contextKey = "role"
	TokenVersionKey contextKey = "token_version"
)

func unauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

// RequireAuth returns middleware that verifies an "Authorization: Bearer <token>"
// header against the given JWT secret, rejecting the request with 401 if it's
// missing or invalid, and otherwise attaching the user ID and role to the
// request context for downstream handlers to read.
func RequireAuth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if !strings.HasPrefix(authHeader, "Bearer ") {
				unauthorized(w, "missing or invalid Authorization header")
				return
			}

			tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			claims, err := auth.ParseToken(tokenString, secret)
			if err != nil || claims.UserID == "" {
				unauthorized(w, "invalid or expired token")
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
			ctx = context.WithValue(ctx, RoleKey, claims.Role)
			ctx = context.WithValue(ctx, TokenVersionKey, claims.TokenVersion)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
