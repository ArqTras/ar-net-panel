-- +goose Up
-- Configurable offline grace period per tenant

ALTER TABLE tenants
  ADD COLUMN IF NOT EXISTS offline_grace_seconds int NOT NULL DEFAULT 180; -- 3 minutes default

COMMENT ON COLUMN tenants.offline_grace_seconds IS 'Grace period in seconds before marking agent as offline (default 180 = 3 minutes)';

-- +goose Down
ALTER TABLE tenants DROP COLUMN IF EXISTS offline_grace_seconds;