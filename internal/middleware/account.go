package middleware

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
)

// RequireActiveAccount checks revocation on every protected request.
func RequireActiveAccount(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, _ := r.Context().Value(UserIDKey).(string)
			version, _ := r.Context().Value(TokenVersionKey).(int)
			var active bool
			err := pool.QueryRow(r.Context(), "SELECT is_active AND token_version=$2 FROM users WHERE id=$1", id, version).Scan(&active)
			if err != nil || !active {
				unauthorized(w, "session expired; please sign in again")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
