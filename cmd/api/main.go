package main

import (
	"context"
	"log"
	"net/http"
	"time"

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

	if cfg.AutoMigrate {
		if err := db.Migrate(context.Background(), pool, "migrations"); err != nil {
			log.Fatalf("migration error: %v", err)
		}
	}
	userHandler := handlers.NewUserHandler(pool, cfg.JWTSecret)
	catalogHandler := handlers.NewCatalogHandler(pool)
	requireAuth := middleware.RequireAuth(cfg.JWTSecret)
	protected := func(h http.HandlerFunc) http.Handler { return requireAuth(middleware.RequireActiveAccount(pool)(h)) }

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handlers.HealthCheck)

	// Serve the frontend (web/index.html and friends) at "/". Go's router
	// matches the more specific "/api/..." and "/health" patterns first
	// regardless of registration order, so this never shadows the API.
	mux.Handle("/", http.FileServer(http.Dir("web")))

	// ---- Public routes ----
	mux.HandleFunc("POST /api/users/register", userHandler.Register)
	mux.HandleFunc("POST /api/users/login", userHandler.Login)
	mux.HandleFunc("GET /api/users/{id}", userHandler.GetProfile) // public talent profile
	mux.HandleFunc("GET /api/sectors", catalogHandler.ListSectors)
	mux.HandleFunc("GET /api/skills", catalogHandler.ListSkills)
	mux.HandleFunc("GET /api/talent", catalogHandler.ListTalent) // browse/search talent
	mux.HandleFunc("POST /api/users/reactivate", userHandler.ReactivateAccount)
	mux.HandleFunc("POST /api/support", userHandler.SubmitSupportMessage) // works logged in or anonymous

	mux.HandleFunc("GET /api/jobs", userHandler.ListJobs)
	mux.HandleFunc("GET /api/jobs/{id}", userHandler.GetJob)
	mux.Handle("GET /api/employer/jobs", protected(userHandler.ListJobs))
	mux.Handle("GET /api/admin/jobs", protected(userHandler.ListJobs))
	mux.Handle("GET /api/employer/profile", protected(userHandler.EmployerProfile))
	mux.Handle("PUT /api/employer/profile", protected(userHandler.EmployerProfile))
	mux.Handle("POST /api/employer/jobs", protected(userHandler.SaveJob))
	mux.Handle("PUT /api/employer/jobs/{id}", protected(userHandler.SaveJob))
	mux.Handle("PATCH /api/employer/jobs/{id}", protected(userHandler.JobStatus))
	mux.Handle("PATCH /api/admin/jobs/{id}", protected(userHandler.JobStatus))
	mux.Handle("POST /api/jobs/{id}/applications", protected(userHandler.ApplyForJob))
	mux.Handle("GET /api/me/applications", protected(userHandler.ListApplications))
	mux.Handle("GET /api/employer/jobs/{id}/applications", protected(userHandler.ListApplications))
	mux.Handle("PATCH /api/me/applications/{id}", protected(userHandler.UpdateApplication))
	mux.Handle("GET /api/admin/dashboard", protected(userHandler.AdminDashboard))
	mux.Handle("GET /api/admin/users", protected(userHandler.AdminUsers))
	mux.Handle("PATCH /api/admin/users/{id}", protected(userHandler.AdminUsers))

	// ---- Protected routes: require "Authorization: Bearer <token>" ----
	mux.Handle("GET /api/me", protected(userHandler.GetMe))
	mux.Handle("PATCH /api/me", protected(userHandler.UpdateProfile))
	mux.Handle("PATCH /api/me/password", protected(userHandler.ChangePassword))
	mux.Handle("POST /api/me/deactivate", protected(userHandler.DeactivateAccount))
	mux.Handle("PUT /api/me/sector", protected(userHandler.SetSector))
	mux.Handle("PUT /api/me/skills", protected(userHandler.SetSkills))
	mux.Handle("POST /api/me/experience", protected(userHandler.AddExperience))
	mux.Handle("PUT /api/me/experience/{id}", protected(userHandler.UpdateExperience))
	mux.Handle("DELETE /api/me/experience/{id}", protected(userHandler.DeleteExperience))
	mux.Handle("POST /api/talent/{id}/contact-request", protected(userHandler.CreateContactRequest))
	mux.Handle("GET /api/me/contact-requests", protected(userHandler.ListMyContactRequests))
	mux.Handle("PATCH /api/me/contact-requests/{id}", protected(userHandler.RespondContactRequest))

	srv := &http.Server{
		Addr: cfg.Host + ":" + cfg.Port,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("X-Frame-Options", "DENY")
			if len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/" {
				w.Header().Set("Cache-Control", "no-store")
			}
			mux.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("TalentGrid API listening on :%s", cfg.Port)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
