package main

import (
	"log"
	"net/http"

	"github.com/miikese/talentgrid/internal/config"
	"github.com/miikese/talentgrid/internal/db"
	"github.com/miikese/talentgrid/internal/handlers"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	pool, err := db.New(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database error: %v", err)
	}
	defer pool.Close()

	userHandler := handlers.NewUserHandler(pool)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.HealthCheck)
	mux.HandleFunc("POST /api/users/register", userHandler.Register)
	mux.HandleFunc("GET /api/users/{id}", userHandler.GetProfile)

	log.Printf("TalentGrid API listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
