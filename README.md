# TalentGrid

Find your people. Build what matters.

A sector-based directory for independent professionals and clients, built with Go 1.22+, PostgreSQL 16, and a responsive browser interface. Public discovery keeps email and phone private; a professional explicitly approves a client's request before sharing those details.

## What works

- Registration, bcrypt password hashing, login, private profile editing, sector/subsector, skills and work experience.
- Search by name, bio, skill, sector, location, availability and work style; all requested skills must match. Sort by completeness, newest profiles or name, with pagination.
- Device-local shortlists for 12 professionals, live comparison of up to three public profiles, eight named saved searches, and shareable profile links.
- Contact requests, duplicate prevention, ownership checks, approve/decline, and contact details visible only to the approved client while the professional's account remains active.
- Password change and account deactivation invalidate all existing sessions. Reactivation requires the account password.
- Strong secret validation, size-limited JSON, restricted JWT algorithm and expiry, and response security headers.
- A warm, distinct visual design, keyboard access, mobile layouts, useful empty states and retry controls.
- Transactional, versioned migrations with a startup lock, local setup, unit tests, database-backed API journeys and browser checks.

Profile completeness is a description of supplied information, not identity or skill verification. Listed rates currently have no currency field; confirm currency with the professional. Support messages are stored in PostgreSQL; outbound email delivery is not implemented. Shortlists/searches are shared by people using this browser and disappear when browser storage is cleared.

## Start locally

With Go, Python 3 and Docker installed:

```sh
./scripts/local.sh
```

The script starts a PostgreSQL container, generates a private `.env` with a random JWT secret, and starts the app at **http://127.0.0.1:3102**. The container's default development password is `talentgrid-local-only`; keep the container bound to loopback. Data survives container restarts in a Docker volume. Stop the app with Ctrl+C; stop PostgreSQL with `docker compose stop`. Do not remove the volume unless you intend to delete its data.

To use an existing PostgreSQL instance, copy `.env.example` to `.env`, configure `DATABASE_URL`, generate a secret with `python3 -c 'import secrets; print(secrets.token_hex(32))'`, and run `go run ./cmd/api`. `.env` is ignored. `HOST` defaults to `127.0.0.1`; configure it deliberately for deployment.

`AUTO_MIGRATE=true` applies every unrecorded SQL file in `migrations/` in a transaction. Use it on a **new database**. For an existing database where migrations 0001–0003 were applied manually, keep `AUTO_MIGRATE=false` and apply `0004_session_version.sql`, then `0005_jobs.sql`, using `psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f <migration-file>`. This preserves existing data; don't rerun the initial schema over it.

## Checks

```sh
go test ./...
go vet ./...
go build -o bin/talentgrid ./cmd/api
python3 scripts/api-check.py
```

Run the API/browser scripts against a local **test database**, not customer data. They create clearly named test accounts and deactivate them after checking. Set `TALENTGRID_URL` if using a different port. GitHub Actions starts PostgreSQL and runs Go checks plus the API journeys.

For browser checks, install Python Playwright and Chromium in a virtual environment, then run:

```sh
python3 scripts/browser-check.py
```

Search responses are applied only while their request and results panel are current. A delayed talent search cannot replace newer results or dismiss their loading state; a job search from before a reset cannot overwrite the new result count.

Run the deterministic regression separately with `python3 scripts/search-race-check.py`. It serves repository assets through browser interception and controls delayed API responses. It requires Playwright and Chromium, uses `CHROME_PATH` when set, and does not start a server or touch a database.

`CHROME_PATH` selects an existing Chromium executable; `SCREENSHOT_DIR` selects the screenshot folder (default `tmp/screenshots`, ignored). Checked locally: registration and role validation, public profile privacy, sector/skill search, contact ownership and consent, password revocation, account lifecycle, persistent shortlists, comparison, saved searches, profile links, login and mobile width. Eight Go tests cover token validation, strict JSON parsing, job validation, safe URLs and hiring transitions; the scripts exercise real PostgreSQL and browser behavior.

## Structure

```text
cmd/api/                 Server and route registration
internal/auth/           JWT signing and verification
internal/config/         Runtime configuration
internal/db/             PostgreSQL pool and migration runner
internal/handlers/       Accounts, profiles, search, contacts, support
internal/middleware/     Authentication and live session revocation
migrations/              Authoritative SQL schema and catalog seeds
web/                     HTML, CSS and JavaScript
scripts/                 Local startup and API/browser checks
compose.yaml             Loopback PostgreSQL development service
```

Protected endpoints use `Authorization: Bearer <token>`. Public routes include `/api/talent`, `/api/users/{id}`, `/api/sectors`, `/api/skills`, registration, login, reactivation and support. Account routes under `/api/me` cover profile editing, skills, sector, experience, requests, password change and deactivation. `/health` checks the running process.

## Before public deployment

Set a unique JWT secret and production database credentials, use HTTPS, back up PostgreSQL, and place authentication/support endpoints behind a production rate limiter. The browser currently stores its token in localStorage. Email verification, password recovery, currency selection, identity/skill verification and session management via secure cookies are further product work. No production-readiness or verified-professional claim is made.

The current improvements and checks were AI-assisted at the repository owner's request.

## Careers and employer hiring

**Find Jobs** is a public board with title/company/skill text search, location, sector, work style, employment type and experience-level filters. Listings show responsibilities, requirements, benefits, application deadlines and optional salaries with an explicit currency and pay period.

Employers register using the employer/client account option. After login, **Employer hub** lets them save a company profile, create/edit drafts, submit jobs for administrator review, close listings, and manage applicants. Jobs are private until an admin publishes them. Rejected jobs can be corrected and resubmitted. Editing company details returns its published listings to review, so reviewed company context cannot be changed unnoticed.

Job seekers apply using a cover letter and optional HTTPS portfolio/CV link. They explicitly consent to sharing their profile and contact details with that employer. **My applications** tracks applied, shortlisted, interview, offered, rejected and withdrawn stages. Employers can see candidates only for their own jobs; withdrawn applications no longer expose private letters, CV links or contact details. Duplicate and expired/closed applications are rejected.

**Admin dashboard** reviews job submissions, counts platform activity, and suspends/restores member access. Suspensions revoke sessions and hide public listings; password-based self-reactivation cannot override a suspension. Workspace roles are checked on the server.

### Create an administrator

Run on the server, from the project root:

```sh
go run ./cmd/admin -email owner@example.com -name "Platform owner"
```

Enter the password at the hidden prompt. This creates or updates the account, hashes its password with bcrypt, activates the admin role, and revokes earlier sessions. Nothing is written to source code. Public registration always rejects the admin role. Administrator accounts exist in the configured database; Git does not contain account credentials or production accounts.

New APIs: public `GET /api/jobs` and `/api/jobs/{id}`; authenticated company/job tools under `/api/employer`; applicant tools under `/api/me/applications`; and review/access tools under `/api/admin`.

Run `python3 scripts/careers-check.py` for database permission/privacy checks and `python3 scripts/careers-browser-check.py` for the three-role browser journey. Build `bin/admin` first, or the scripts fall back to `go run ./cmd/admin`. The scripts create disposable test administrators; never run them against customer data. GitHub Actions runs both careers checks alongside the existing checks.

**Post a Job** is always visible in the main navigation, including when signed out. It guides organisations to employer registration and preselects the employer account type. Employers and platform administrators can add their own organisation profile and post vacancies. Every job card displays its organisation name, and the job editor identifies the organisation being posted for. Admin hiring tools remain scoped to the admin account’s own vacancies and applicants.
