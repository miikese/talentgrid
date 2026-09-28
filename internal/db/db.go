package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New creates a connection pool to Postgres and verifies it's reachable
// before returning, so startup fails loudly instead of on the first request.
func New(databaseURL string) (*pgxpool.Pool, error) {
	// 15s, not 5s: hosted serverless Postgres (e.g. Neon's free tier)
	// suspends its compute after inactivity, and waking it back up can
	// take several seconds on the first connection after a pause.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return pool, nil
}
