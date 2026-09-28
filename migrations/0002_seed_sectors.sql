-- =========================================================
-- TalentGrid — Seed data
-- Common sectors, subsectors, and skills to browse/filter by.
-- Idempotent: safe to re-run (ON CONFLICT DO NOTHING).
-- =========================================================

-- ---------- Sectors ----------
INSERT INTO sectors (name, slug) VALUES
    ('Engineering', 'engineering'),
    ('Software Development', 'software-development'),
    ('Project Management', 'project-management'),
    ('Design', 'design'),
    ('Marketing', 'marketing'),
    ('Sales', 'sales'),
    ('Finance & Accounting', 'finance-accounting'),
    ('Human Resources', 'human-resources'),
    ('Healthcare', 'healthcare'),
    ('Education', 'education')
ON CONFLICT (slug) DO NOTHING;

-- ---------- Subsectors ----------
-- Engineering
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Civil Engineering', 'civil'),
    ('Mechanical Engineering', 'mechanical'),
    ('Electrical Engineering', 'electrical'),
    ('Chemical Engineering', 'chemical'),
    ('Structural Engineering', 'structural')
) AS s(name, slug)
WHERE sectors.slug = 'engineering'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Software Development
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Backend Development', 'backend'),
    ('Frontend Development', 'frontend'),
    ('Mobile Development', 'mobile'),
    ('DevOps', 'devops'),
    ('Data & AI', 'data-ai'),
    ('QA & Testing', 'qa-testing')
) AS s(name, slug)
WHERE sectors.slug = 'software-development'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Project Management
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Construction PM', 'construction-pm'),
    ('Software/Agile PM', 'software-pm'),
    ('Product Management', 'product-management'),
    ('Program Management', 'program-management')
) AS s(name, slug)
WHERE sectors.slug = 'project-management'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Design
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('UI/UX Design', 'ui-ux'),
    ('Graphic Design', 'graphic-design'),
    ('Product Design', 'product-design'),
    ('Architecture', 'architecture')
) AS s(name, slug)
WHERE sectors.slug = 'design'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Marketing
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Digital Marketing', 'digital-marketing'),
    ('Content Marketing', 'content-marketing'),
    ('SEO', 'seo'),
    ('Social Media', 'social-media')
) AS s(name, slug)
WHERE sectors.slug = 'marketing'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Finance & Accounting
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Accounting', 'accounting'),
    ('Financial Analysis', 'financial-analysis'),
    ('Auditing', 'auditing'),
    ('Bookkeeping', 'bookkeeping')
) AS s(name, slug)
WHERE sectors.slug = 'finance-accounting'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Healthcare
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Nursing', 'nursing'),
    ('Medical Practice', 'medical-practice'),
    ('Pharmacy', 'pharmacy'),
    ('Public Health', 'public-health')
) AS s(name, slug)
WHERE sectors.slug = 'healthcare'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- Education
INSERT INTO subsectors (sector_id, name, slug)
SELECT id, s.name, s.slug FROM sectors, (VALUES
    ('Teaching', 'teaching'),
    ('Curriculum Development', 'curriculum-development'),
    ('Tutoring', 'tutoring'),
    ('Educational Administration', 'edu-admin')
) AS s(name, slug)
WHERE sectors.slug = 'education'
ON CONFLICT (sector_id, slug) DO NOTHING;

-- ---------- Skills ----------
INSERT INTO skills (name) VALUES
    ('Go'), ('JavaScript'), ('TypeScript'), ('Python'), ('React'),
    ('Node.js'), ('PostgreSQL'), ('Docker'), ('Kubernetes'), ('AWS'),
    ('AutoCAD'), ('Structural Analysis'), ('Revit'), ('Project Scheduling'),
    ('Agile'), ('Scrum'), ('Figma'), ('Adobe Photoshop'), ('Adobe Illustrator'),
    ('SEO'), ('Content Writing'), ('Copywriting'), ('Google Analytics'),
    ('Financial Modeling'), ('Excel'), ('QuickBooks'), ('Tax Preparation'),
    ('Recruitment'), ('Payroll Management'), ('Employee Relations'),
    ('Patient Care'), ('Clinical Documentation'), ('Curriculum Design'),
    ('Public Speaking'), ('Negotiation'), ('Salesforce'), ('Lead Generation')
ON CONFLICT (name) DO NOTHING;
