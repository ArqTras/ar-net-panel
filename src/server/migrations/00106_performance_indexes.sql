-- +goose Up
-- Performance indexes for common query patterns

-- GIN index on agents.modules_status (jsonb) for role/module queries
CREATE INDEX IF NOT EXISTS agents_modules_status_gin ON agents USING GIN (modules_status);

-- GIN index on agents.data (jsonb) for inventory queries (if column exists)
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'agents' AND column_name = 'data' AND data_type = 'jsonb'
    ) THEN
        CREATE INDEX IF NOT EXISTS agents_data_gin ON agents USING GIN (data);
    END IF;
END $$;
-- +goose StatementEnd

-- GIN index on agents.tags (jsonb) if column exists
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'agents' AND column_name = 'tags' AND data_type = 'jsonb'
    ) THEN
        CREATE INDEX IF NOT EXISTS agents_tags_gin ON agents USING GIN (tags);
    END IF;
END $$;
-- +goose StatementEnd

-- GIN index on security_events.raw (jsonb)
CREATE INDEX IF NOT EXISTS security_events_raw_gin ON security_events USING GIN (raw);

-- Composite index on agent_live_metrics(agent_id, observed_at DESC) for recent metrics queries
-- Note: The column is named 'observed_at' not 'ts'
CREATE INDEX IF NOT EXISTS agent_live_metrics_agent_ts_desc 
    ON agent_live_metrics (agent_id, observed_at DESC);

-- Composite index on agent_heartbeats(tenant_id, received_at DESC) for offline sweep
-- First check if agent_heartbeats table exists
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.tables
        WHERE table_name = 'agent_heartbeats'
    ) THEN
        CREATE INDEX IF NOT EXISTS agent_heartbeats_tenant_received_desc
            ON agent_heartbeats (tenant_id, received_at DESC);
    END IF;
END $$;
-- +goose StatementEnd

-- Index on enrollment_tokens.expires_at for cleanup
CREATE INDEX IF NOT EXISTS enrollment_tokens_expires_at ON enrollment_tokens (expires_at);

-- Index on mobile_enrollment_tokens.expires_at for cleanup
CREATE INDEX IF NOT EXISTS mobile_enrollment_tokens_expires_at ON mobile_enrollment_tokens (expires_at);

-- Partition audit_log by month (using native PostgreSQL partitioning)
-- Since audit_log already has data, we'll add an index on seq instead as partitioning would be invasive
-- The primary key is already seq (bigserial) which has an implicit index
-- Add a composite index for common query patterns
CREATE INDEX IF NOT EXISTS audit_log_ts_actor ON audit_log (ts, actor_type, actor_id);

-- +goose Down
DROP INDEX IF EXISTS agents_modules_status_gin;
DROP INDEX IF EXISTS agents_data_gin;
DROP INDEX IF EXISTS agents_tags_gin;
DROP INDEX IF EXISTS security_events_raw_gin;
DROP INDEX IF EXISTS agent_live_metrics_agent_ts_desc;
DROP INDEX IF EXISTS agent_heartbeats_tenant_received_desc;
DROP INDEX IF EXISTS enrollment_tokens_expires_at;
DROP INDEX IF EXISTS mobile_enrollment_tokens_expires_at;
DROP INDEX IF EXISTS audit_log_ts_actor;