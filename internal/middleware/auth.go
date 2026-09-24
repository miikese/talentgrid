package middleware

import "net/http"

// RequireAuth is a placeholder. Next step is to:
//  1. Read the Authorization: Bearer <token> header
//  2. Parse + verify the JWT using the app's JWT secret
//  3. Attach the authenticated user ID to the request context
//  4. Reject with 401 if missing/invalid
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// TODO: real JWT verification goes here.
		next.ServeHTTP(w, r)
	})
}
