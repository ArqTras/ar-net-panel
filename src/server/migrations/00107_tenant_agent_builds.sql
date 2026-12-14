-- +goose Up
-- +goose StatementBegin

-- Agent build status enum
CREATE TYPE agent_build_status AS ENUM ('pending', 'building', 'completed', 'failed');

-- Table to track agent package builds per tenant
CREATE TABLE tenant_agent_builds (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    platform text NOT NULL, -- 'windows-msi', 'windows-zip', 'android-apk', 'android-aab'
    status agent_build_status NOT NULL DEFAULT 'pending',
    error_message text,
    started_at timestamptz,
    completed_at timestamptz,
    artifact_path text, -- relative path under AgentDistDir/tenant-{tenant_id}/
    artifact_sha256 text,
    artifact_size int,
    build_config jsonb NOT NULL DEFAULT '{}'::jsonb, -- tenant-specific config used for build
    retry_count int NOT NULL DEFAULT 0,
    triggered_by uuid REFERENCES users(id), -- user who triggered the build
    UNIQUE (tenant_id, platform) -- only one build per platform per tenant at a time
);

CREATE INDEX idx_tenant_agent_builds_tenant ON tenant_agent_builds(tenant_id);
CREATE INDEX idx_tenant_agent_builds_status ON tenant_agent_builds(status);

-- Function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_tenant_agent_builds_updated_at()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;

CREATE TRIGGER tenant_agent_builds_updated_at
    BEFORE UPDATE ON tenant_agent_builds
    FOR EACH ROW EXECUTE FUNCTION update_tenant_agent_builds_updated_at();

-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS tenant_agent_builds CASCADE;
DROP TYPE IF EXISTS agent_build_status;
