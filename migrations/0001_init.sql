-- =========================================================
-- TalentGrid — Database Schema (PostgreSQL)
-- v1.1 — hardened with integrity constraints, indexes, and
-- role-validation trigger after a schema review pass.
-- =========================================================

-- ---------- Extensions ----------
CREATE EXTENSION IF NOT EXISTS "pgcrypto"; -- for gen_random_uuid()

-- ---------- Enums ----------
CREATE TYPE user_role AS ENUM ('talent', 'client', 'admin');
CREATE TYPE availability_status AS ENUM ('open', 'engaged', 'unavailable');
CREATE TYPE remote_preference AS ENUM ('remote', 'onsite', 'hybrid', 'any');
CREATE TYPE verification_type AS ENUM ('id', 'certification', 'employer_reference');
CREATE TYPE verification_status AS ENUM ('pending', 'approved', 'rejected');
CREATE TYPE contact_request_status AS ENUM ('pending', 'approved', 'declined');
CREATE TYPE rate_type AS ENUM ('hourly', 'project', 'monthly');

-- =========================================================
-- Core identity
-- =========================================================

CREATE TABLE users (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email                TEXT NOT NULL,
    phone                TEXT,                     -- kept private; only exposed via contact_requests flow
    password_hash        TEXT NOT NULL,             -- store only Argon2id/bcrypt hashes, never plaintext
    full_name            TEXT NOT NULL,
    role                 user_role NOT NULL DEFAULT 'talent',
    bio                  TEXT,
    location             TEXT,                     -- free-text city/state for now
    remote_pref          remote_preference DEFAULT 'any',
    availability         availability_status DEFAULT 'open',
    rate_min             NUMERIC(10,2),
    rate_max             NUMERIC(10,2),
    rate_type            rate_type,
    profile_completeness SMALLINT NOT NULL DEFAULT 0 CHECK (profile_completeness BETWEEN 0 AND 100),
    avatar_url           TEXT,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_user_rates CHECK (
        rate_min IS NULL OR rate_max IS NULL OR rate_min <= rate_max
    ),
    CONSTRAINT chk_nonnegative_rates CHECK (
        (rate_min IS NULL OR rate_min >= 0) AND (rate_max IS NULL OR rate_max >= 0)
    )
);

-- Case-insensitive email uniqueness (person@x.com and Person@x.com collide)
CREATE UNIQUE INDEX uq_users_email_lower ON users (LOWER(email));

-- =========================================================
-- Sectors & sub-sectors (e.g. Engineering -> Civil, Mechanical)
-- =========================================================

CREATE TABLE sectors (
    id      INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name    TEXT NOT NULL UNIQUE,
    slug    TEXT NOT NULL UNIQUE
);

CREATE TABLE subsectors (
    id          INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    sector_id   INT NOT NULL REFERENCES sectors(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL,
    UNIQUE (sector_id, slug),
    -- lets user_sector's composite FK below verify a subsector really
    -- belongs to the sector it's paired with
    CONSTRAINT uq_subsectors_id_sector UNIQUE (id, sector_id)
);

-- A talent belongs to one primary sector/subsector (simplifies browsing);
-- broaden to composite PRIMARY KEY (user_id, sector_id) later if profiles
-- should span multiple sectors.
CREATE TABLE user_sector (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sector_id    INT NOT NULL REFERENCES sectors(id),
    subsector_id INT REFERENCES subsectors(id),
    PRIMARY KEY (user_id),
    -- prevents a subsector belonging to a different sector than sector_id
    CONSTRAINT fk_user_sector_subsector_belongs_to_sector
        FOREIGN KEY (subsector_id, sector_id) REFERENCES subsectors(id, sector_id)
);

-- =========================================================
-- Skills (structured tags, many-to-many with users)
-- =========================================================

CREATE TABLE skills (
    id      INT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name    TEXT NOT NULL UNIQUE
);

CREATE TABLE user_skills (
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    skill_id    INT NOT NULL REFERENCES skills(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, skill_id)
);

-- =========================================================
-- Work experience
-- =========================================================

CREATE TABLE work_experience (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    company_name    TEXT NOT NULL,
    role_title      TEXT NOT NULL,
    location        TEXT,
    start_date      DATE NOT NULL,
    end_date        DATE,                      -- NULL = current role
    description     TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_experience_dates CHECK (end_date IS NULL OR end_date >= start_date)
);

-- =========================================================
-- Portfolio / work samples
-- =========================================================

CREATE TABLE portfolio_items (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title       TEXT NOT NULL,
    url         TEXT,
    image_url   TEXT,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========================================================
-- Verification
-- documents referenced by document_url should live in private object
-- storage (signed/expiring URLs), never a public bucket.
-- =========================================================

CREATE TABLE verifications (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type            verification_type NOT NULL,
    status          verification_status NOT NULL DEFAULT 'pending',
    document_url    TEXT,
    reviewed_by     UUID REFERENCES users(id),  -- admin who reviewed it
    submitted_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    reviewed_at     TIMESTAMPTZ
);

-- One active (non-rejected) record per user per verification type;
-- a rejected one can be resubmitted as a fresh row.
CREATE UNIQUE INDEX uq_user_verification_type_active
    ON verifications(user_id, type)
    WHERE status <> 'rejected';

-- =========================================================
-- Ratings / reviews
-- =========================================================

CREATE TABLE ratings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rated_user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rated_by_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    rating          SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment         TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (rated_user_id, rated_by_id),   -- one rating per client per talent
    CONSTRAINT chk_rating_not_self CHECK (rated_user_id <> rated_by_id)
    -- NOTE: "only clients can rate talent" needs app-level or trigger
    -- enforcement (would need a role lookup on rated_by_id at insert time)
);

-- =========================================================
-- Contact requests (replaces exposing phone numbers directly)
-- =========================================================

CREATE TABLE contact_requests (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    talent_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    message         TEXT,
    status          contact_request_status NOT NULL DEFAULT 'pending',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    responded_at    TIMESTAMPTZ,
    CONSTRAINT chk_contact_request_different_users CHECK (client_id <> talent_id)
);

-- Only one pending request per client->talent pair at a time
CREATE UNIQUE INDEX uq_pending_contact_request
    ON contact_requests(client_id, talent_id)
    WHERE status = 'pending';

-- Enforce that client_id/talent_id actually hold the matching roles.
-- Belt-and-suspenders alongside application-level checks.
CREATE OR REPLACE FUNCTION check_contact_request_roles() RETURNS TRIGGER AS $$
DECLARE
    client_role user_role;
    talent_role user_role;
BEGIN
    SELECT role INTO client_role FROM users WHERE id = NEW.client_id;
    SELECT role INTO talent_role FROM users WHERE id = NEW.talent_id;

    IF client_role <> 'client' THEN
        RAISE EXCEPTION 'client_id % is not a client', NEW.client_id;
    END IF;
    IF talent_role <> 'talent' THEN
        RAISE EXCEPTION 'talent_id % is not talent', NEW.talent_id;
    END IF;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_contact_request_roles
    BEFORE INSERT OR UPDATE ON contact_requests
    FOR EACH ROW
    EXECUTE FUNCTION check_contact_request_roles();

-- =========================================================
-- Profile views ("who viewed your profile")
-- =========================================================

CREATE TABLE profile_views (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    viewer_id       UUID REFERENCES users(id) ON DELETE SET NULL, -- nullable: anonymous view
    viewed_user_id  UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    viewed_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========================================================
-- Saved searches / alerts (clients)
-- =========================================================

CREATE TABLE saved_searches (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    filters     JSONB NOT NULL,   -- e.g. {"sector": "engineering", "skill": "civil", "location": "Abuja"}
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========================================================
-- Audit log (profile edits, for dispute resolution)
-- Retained even if the affected user or the actor is deleted —
-- disputes can still reference "what changed", just with a null
-- pointer where the person used to be.
-- =========================================================

CREATE TABLE audit_logs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID REFERENCES users(id) ON DELETE SET NULL,   -- whose record changed
    actor_id        UUID REFERENCES users(id) ON DELETE SET NULL,   -- who made the change (may differ, e.g. admin edit)
    field_changed   TEXT NOT NULL,
    old_value       TEXT,
    new_value       TEXT,
    changed_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- =========================================================
-- Indexes
-- =========================================================

CREATE INDEX idx_user_sector_sector_id ON user_sector(sector_id);
CREATE INDEX idx_user_sector_subsector_id ON user_sector(subsector_id);
CREATE INDEX idx_user_skills_skill_id ON user_skills(skill_id);
CREATE INDEX idx_contact_requests_talent_id ON contact_requests(talent_id);
CREATE INDEX idx_contact_requests_client_id ON contact_requests(client_id);
CREATE INDEX idx_profile_views_viewed_user_id ON profile_views(viewed_user_id);

-- Common browse/filter queries
CREATE INDEX idx_users_role_active ON users(role, is_active);
CREATE INDEX idx_users_location ON users(location);
CREATE INDEX idx_users_availability ON users(availability);

-- Work history sorted newest-first per user (e.g. profile page)
CREATE INDEX idx_work_experience_dates ON work_experience(user_id, start_date DESC);

CREATE INDEX idx_verifications_status ON verifications(status);
CREATE INDEX idx_saved_searches_client_id ON saved_searches(client_id);
CREATE INDEX idx_saved_searches_filters ON saved_searches USING GIN(filters);

-- The UNIQUE(rated_user_id, rated_by_id) constraint above already indexes
-- rated_user_id as its leading column, so a plain single-column index on
-- rated_user_id would be redundant. This one supports "latest reviews
-- for this user" queries instead.
CREATE INDEX idx_ratings_rated_user_created ON ratings(rated_user_id, created_at DESC);

-- Full-text search over name + bio (upgrade to Meilisearch/Typesense later if volume grows)
ALTER TABLE users ADD COLUMN search_vector tsvector
    GENERATED ALWAYS AS (
        setweight(to_tsvector('english', coalesce(full_name, '')), 'A') ||
        setweight(to_tsvector('english', coalesce(bio, '')), 'B')
    ) STORED;

CREATE INDEX idx_users_search_vector ON users USING GIN (search_vector);

-- =========================================================
-- updated_at auto-touch trigger for users
-- =========================================================

CREATE OR REPLACE FUNCTION touch_updated_at() RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION touch_updated_at();
