package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/miikese/talentgrid/internal/middleware"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isUUID guards path/query values before they reach a uuid column — Postgres
// raises an error for malformed uuids, which would otherwise surface as a 500.
func isUUID(s string) bool { return uuidRe.MatchString(s) }

const maxBodyBytes = 1 << 20 // 1 MB

// decodeJSON reads a size-limited JSON body into dst, rejecting unknown
// fields (so typos like "fullname" fail loudly) and trailing garbage.
// It writes the 400 response itself and returns false on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid JSON body: unexpected data after JSON object")
		return false
	}
	return true
}

// pgCode returns the SQLSTATE code of a Postgres error, or "".
func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// currentUser returns the authenticated user's id and role, as set by the
// RequireAuth middleware.
func currentUser(r *http.Request) (id, role string, ok bool) {
	id, _ = r.Context().Value(middleware.UserIDKey).(string)
	role, _ = r.Context().Value(middleware.RoleKey).(string)
	return id, role, id != ""
}

// requireTalent extracts the authenticated user and insists on a talent
// account, writing the 401/403 response itself when that isn't the case.
func requireTalent(w http.ResponseWriter, r *http.Request) (string, bool) {
	id, role, ok := currentUser(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return "", false
	}
	if role != "talent" {
		writeError(w, http.StatusForbidden, "only talent accounts can do this")
		return "", false
	}
	return id, true
}

// execer is satisfied by both *pgxpool.Pool and pgx.Tx.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// recomputeCompleteness recalculates users.profile_completeness (0-100):
// bio 20, location 10, rate 10, sector 20, at least one skill 20, at least
// one work experience 20.
func recomputeCompleteness(ctx context.Context, db execer, userID string) error {
	_, err := db.Exec(ctx, `
		UPDATE users SET profile_completeness = (
			CASE WHEN COALESCE(bio, '') <> '' THEN 20 ELSE 0 END +
			CASE WHEN COALESCE(location, '') <> '' THEN 10 ELSE 0 END +
			CASE WHEN rate_min IS NOT NULL OR rate_max IS NOT NULL THEN 10 ELSE 0 END +
			CASE WHEN EXISTS (SELECT 1 FROM user_sector WHERE user_id = users.id) THEN 20 ELSE 0 END +
			CASE WHEN EXISTS (SELECT 1 FROM user_skills WHERE user_id = users.id) THEN 20 ELSE 0 END +
			CASE WHEN EXISTS (SELECT 1 FROM work_experience WHERE user_id = users.id) THEN 20 ELSE 0 END
		) WHERE id = $1
	`, userID)
	return err
}

// inTx runs fn inside a transaction, committing only if fn returns nil.
func (h *UserHandler) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
