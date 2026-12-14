-- +goose Up
-- Persistent nonce store for command signing replay protection
-- Used by both server (PostgreSQL) and Windows agent (file-based JSON)

CREATE TABLE IF NOT EXISTS command_nonces (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at timestamptz NOT NULL DEFAULT now(),
    nonce text NOT NULL,
    agent_id uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    used_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (agent_id, nonce)
);

CREATE INDEX IF NOT EXISTS command_nonces_agent_idx ON command_nonces (agent_id);
CREATE INDEX IF NOT EXISTS command_nonces_created_idx ON command_nonces (created_at);

-- Background cleanup job will delete nonces older than 24h

-- +goose Down
DROP TABLE IF EXISTS command_nonces;