-- +goose Up
-- Remote desktop session recording (video/audio) with S3-compatible storage.

CREATE TABLE IF NOT EXISTS remote_session_recordings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id uuid NOT NULL REFERENCES remote_sessions(id) ON DELETE CASCADE,
    agent_id uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    recorded_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    started_at timestamptz NOT NULL DEFAULT now(),
    ended_at timestamptz,
    duration_seconds int,
    storage_backend varchar(32) NOT NULL DEFAULT 's3',
    storage_bucket varchar(255) NOT NULL,
    storage_key_prefix varchar(512) NOT NULL,
    chunk_duration_seconds int NOT NULL DEFAULT 30,
    mime_type varchar(64) NOT NULL DEFAULT 'video/webm',
    video_codec varchar(32) DEFAULT 'vp9',
    audio_codec varchar(32) DEFAULT 'opus',
    total_size_bytes bigint DEFAULT 0,
    status varchar(32) NOT NULL DEFAULT 'recording', -- recording, completed, failed, partial
    error_message text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_remote_session_recordings_session ON remote_session_recordings(session_id);
CREATE INDEX IF NOT EXISTS idx_remote_session_recordings_agent ON remote_session_recordings(agent_id);
CREATE INDEX IF NOT EXISTS idx_remote_session_recordings_status ON remote_session_recordings(status);
CREATE INDEX IF NOT EXISTS idx_remote_session_recordings_started ON remote_session_recordings(started_at);

-- Trigger to auto-update updated_at
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION update_remote_session_recordings_updated_at()
RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS trigger_remote_session_recordings_updated_at ON remote_session_recordings;
CREATE TRIGGER trigger_remote_session_recordings_updated_at
    BEFORE UPDATE ON remote_session_recordings
    FOR EACH ROW EXECUTE FUNCTION update_remote_session_recordings_updated_at();

-- +goose Down
DROP TRIGGER IF EXISTS trigger_remote_session_recordings_updated_at ON remote_session_recordings;
DROP FUNCTION IF EXISTS update_remote_session_recordings_updated_at();
DROP TABLE IF EXISTS remote_session_recordings;