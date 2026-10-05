-- =========================================================
-- TalentGrid — Support messages
-- Lets a visitor or logged-in user contact TalentGrid support,
-- separate from contact_requests (which is client <-> talent).
-- =========================================================

CREATE TABLE support_messages (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID REFERENCES users(id) ON DELETE SET NULL, -- null for an anonymous sender
    email       TEXT,       -- required when user_id is null, so support can reply
    subject     TEXT NOT NULL,
    message     TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'open',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_support_status CHECK (status IN ('open', 'closed')),
    CONSTRAINT chk_support_identifiable CHECK (user_id IS NOT NULL OR email IS NOT NULL)
);

CREATE INDEX idx_support_messages_status ON support_messages(status, created_at DESC);
CREATE INDEX idx_support_messages_user_id ON support_messages(user_id);
