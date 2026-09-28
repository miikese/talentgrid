package main

import (
	"log"
	"net/http"

	"github.com/miikese/talentgrid/internal/config"
	"github.com/miikese/talentgrid/internal/db"
	"github.com/miikese/talentgrid/internal/handlers"
	"github.com/miikese/talentgrid/internal/middleware"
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

	userHandler := handlers.NewUserHandler(pool, cfg.JWTSecret)
	catalogHandler := handlers.NewCatalogHandler(pool)
	requireAuth := middleware.RequireAuth(cfg.JWTSecret)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.HealthCheck)

	// Public routes
	mux.HandleFunc("POST /api/users/register", userHandler.Register)
	mux.HandleFunc("POST /api/users/login", userHandler.Login)
	mux.HandleFunc("GET /api/users/{id}", userHandler.GetProfile)
	mux.HandleFunc("GET /api/sectors", catalogHandler.ListSectors)
	mux.HandleFunc("GET /api/skills", catalogHandler.ListSkills)

	// Protected route — requires "Authorization: Bearer <token>"
	mux.Handle("GET /api/me", requireAuth(http.HandlerFunc(userHandler.GetMe)))
	mux.Handle("PUT /api/me/sector", requireAuth(http.HandlerFunc(userHandler.SetSector)))

	log.Printf("TalentGrid API listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
