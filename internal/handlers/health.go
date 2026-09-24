package handlers

import (
	"encoding/json"
	"net/http"
)

// HealthCheck confirms the API is up. Point your uptime monitor / load
// balancer health check here.
func HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
