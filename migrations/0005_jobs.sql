ALTER TABLE users ADD COLUMN is_suspended BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE employer_profiles (
 user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 company_name TEXT NOT NULL CHECK(length(company_name) BETWEEN 2 AND 120),
 website TEXT NOT NULL DEFAULT '',
 description TEXT NOT NULL DEFAULT '',
 location TEXT NOT NULL DEFAULT '',
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE jobs (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 employer_id UUID NOT NULL REFERENCES employer_profiles(user_id) ON DELETE CASCADE,
 title TEXT NOT NULL,
 description TEXT NOT NULL,
 responsibilities TEXT NOT NULL,
 requirements TEXT NOT NULL,
 benefits TEXT NOT NULL DEFAULT '',
 location TEXT NOT NULL,
 work_style TEXT NOT NULL CHECK(work_style IN ('remote','onsite','hybrid')),
 employment_type TEXT NOT NULL CHECK(employment_type IN ('full-time','part-time','contract','internship','temporary')),
 experience_level TEXT NOT NULL CHECK(experience_level IN ('entry','mid','senior','lead','any')),
 sector_id INTEGER NOT NULL REFERENCES sectors(id),
 salary_min NUMERIC(12,2),
 salary_max NUMERIC(12,2),
 salary_currency TEXT NOT NULL DEFAULT 'NGN' CHECK(salary_currency IN ('NGN','USD','EUR','GBP','GHS','KES','CAD','ZAR','XOF')),
 salary_period TEXT NOT NULL DEFAULT 'monthly' CHECK(salary_period IN ('hourly','monthly','yearly','project')),
 deadline DATE,
 status TEXT NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','pending','published','rejected','closed')),
 review_note TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CONSTRAINT job_salary_range CHECK ((salary_min IS NULL OR salary_min>=0) AND (salary_max IS NULL OR salary_max>=0) AND (salary_min IS NULL OR salary_max IS NULL OR salary_min<=salary_max))
);
CREATE INDEX jobs_public_search ON jobs(status,created_at DESC);
CREATE INDEX jobs_employer ON jobs(employer_id,created_at DESC);
CREATE INDEX jobs_sector ON jobs(sector_id);
CREATE TABLE job_reviews (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
 status TEXT NOT NULL,
 note TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE job_applications (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 job_id UUID NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
 applicant_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 cover_letter TEXT NOT NULL,
 portfolio_url TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT 'applied' CHECK(status IN ('applied','shortlisted','interview','offered','rejected','withdrawn')),
 consent_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(job_id,applicant_id)
);
CREATE INDEX applications_applicant ON job_applications(applicant_id,created_at DESC);
CREATE INDEX applications_job ON job_applications(job_id,created_at DESC);
