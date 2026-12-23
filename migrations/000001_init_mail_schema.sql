-- Multi-tenant PostgreSQL schema for nexus-mail (Intelligent Mail Assistant)
-- Matches Nexus-chat Row-Level Security (RLS) conventions:
--   tenant_id = current_setting('app.tenant_id')::uuid

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS mail_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    user_id UUID NOT NULL,
    provider VARCHAR(32) NOT NULL DEFAULT 'gmail',
    email_address TEXT NOT NULL,
    encrypted_tokens BYTEA,
    history_id TEXT,
    watch_expiry TIMESTAMP WITH TIME ZONE,
    timezone VARCHAR(64) NOT NULL DEFAULT 'UTC',
    action_mode VARCHAR(16) NOT NULL DEFAULT 'draft',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, email_address)
);

CREATE TABLE IF NOT EXISTS mail_threads (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    account_id UUID REFERENCES mail_accounts(id) ON DELETE CASCADE,
    external_thread_id TEXT NOT NULL,
    subject TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    priority INT NOT NULL DEFAULT 3 CHECK (priority BETWEEN 1 AND 5),
    intent VARCHAR(64) NOT NULL DEFAULT 'other',
    needs_reply BOOLEAN NOT NULL DEFAULT FALSE,
    awaiting_followup_at TIMESTAMP WITH TIME ZONE,
    last_message_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, external_thread_id)
);

CREATE TABLE IF NOT EXISTS mail_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    account_id UUID REFERENCES mail_accounts(id) ON DELETE CASCADE,
    thread_id UUID NOT NULL REFERENCES mail_threads(id) ON DELETE CASCADE,
    external_message_id TEXT NOT NULL,
    rfc_message_id TEXT NOT NULL DEFAULT '',
    from_addr TEXT NOT NULL,
    reply_to TEXT NOT NULL DEFAULT '',
    to_addr TEXT NOT NULL DEFAULT '',
    subject TEXT NOT NULL,
    body_text TEXT NOT NULL,
    attachments_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    headers_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    direction VARCHAR(16) NOT NULL DEFAULT 'inbound',
    received_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, external_message_id)
);

CREATE TABLE IF NOT EXISTS mail_drafts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    thread_id UUID NOT NULL REFERENCES mail_threads(id) ON DELETE CASCADE,
    gmail_draft_id TEXT NOT NULL DEFAULT '',
    recipient TEXT NOT NULL,
    subject TEXT NOT NULL,
    in_reply_to TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL,
    tone VARCHAR(32) NOT NULL DEFAULT 'professional',
    confidence REAL NOT NULL DEFAULT 0.0,
    rag_citations_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    calendar_slots_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    a2ui_card TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'pending_approval',
    edited_diff TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    sent_at TIMESTAMP WITH TIME ZONE
);

CREATE TABLE IF NOT EXISTS mail_policies (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    account_id UUID REFERENCES mail_accounts(id) ON DELETE CASCADE,
    sender_pattern TEXT NOT NULL,
    intent VARCHAR(64) NOT NULL DEFAULT '*',
    action_mode VARCHAR(16) NOT NULL DEFAULT 'draft',
    min_confidence REAL NOT NULL DEFAULT 0.85,
    allow_private_rag BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS mail_audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    thread_id UUID,
    external_message_id TEXT NOT NULL DEFAULT '',
    event_type VARCHAR(64) NOT NULL,
    action VARCHAR(32) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    metadata_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- Enable Row-Level Security matching Nexus-chat schema conventions
ALTER TABLE mail_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_threads ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_drafts ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE mail_audit_log ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON mail_accounts
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON mail_threads
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON mail_messages
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON mail_drafts
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON mail_policies
    USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON mail_audit_log
    USING (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE INDEX IF NOT EXISTS idx_mail_threads_tenant_status
    ON mail_threads (tenant_id, status, priority DESC, last_message_at DESC);
CREATE INDEX IF NOT EXISTS idx_mail_messages_thread_time
    ON mail_messages (tenant_id, thread_id, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_mail_messages_fts
    ON mail_messages USING GIN (to_tsvector('english', subject || ' ' || body_text));
CREATE INDEX IF NOT EXISTS idx_mail_drafts_tenant_status
    ON mail_drafts (tenant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_mail_audit_tenant_time
    ON mail_audit_log (tenant_id, created_at DESC);
