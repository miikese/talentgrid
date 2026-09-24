# TalentGrid

A sector-organized talent directory. Users register with a bio, skills, and
work experience; clients browse by sector (Engineering, Project Management,
etc.) to find people with matching skills.

## Stack

- Go (`net/http`, standard library router — Go 1.22+)
- PostgreSQL (via `pgx`)
- JWT-based auth

## Project layout

```
cmd/api/          entry point (main.go)
internal/config/  environment/config loading
internal/db/      database connection setup
internal/models/  data structs (User, Sector, Skill, WorkExperience, ...)
internal/handlers/ HTTP handlers
internal/middleware/ auth middleware
migrations/       numbered SQL migration files (schema lives here)
```

## Database

Schema lives in `migrations/0001_init.sql`. Apply it with `psql` directly,
or a migration tool (e.g. [golang-migrate](https://github.com/golang-migrate/migrate))
once we add one. Do not paste the schema into this README — this file stays
an overview; the migration file is the source of truth.

## Setup

1. Copy `.env.example` to `.env` and fill in real values (never commit `.env`)
2. Create a Postgres database and run the migration:
   ```
   psql "$DATABASE_URL" -f migrations/0001_init.sql
   ```
3. Install dependencies:
   ```
   go mod tidy
   ```
4. Run the server:
   ```
   go run ./cmd/api
   ```
5. Check it's alive:
   ```
   curl http://localhost:8080/health
   ```

## Status

Early scaffold — routes exist but handlers are stubs. Next up: user
registration (with password hashing) and profile retrieval wired to the
database.

