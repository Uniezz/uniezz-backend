-- +goose Up
CREATE TABLE user_identities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- SET NULL keeps a deleted account's Apple token until auth.forget-identities has revoked it
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    provider TEXT NOT NULL CHECK (provider IN ('google', 'apple')),
    subject TEXT NOT NULL CHECK (length(subject) BETWEEN 1 AND 255),
    apple_refresh_token TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_user_identities_provider_subject ON user_identities (provider, subject);
CREATE INDEX idx_user_identities_user_id ON user_identities (user_id);

ALTER TABLE users DROP CONSTRAINT check_identity_present;
ALTER TABLE users ADD CONSTRAINT check_identity_present CHECK (
    email IS NOT NULL OR usos_user_id IS NOT NULL OR deleted_at IS NOT NULL
    OR verified_at IS NULL OR verified_by = 'document'
);

ALTER TABLE universities DROP CONSTRAINT universities_auth_type_check;
ALTER TABLE universities ADD CONSTRAINT universities_auth_type_check CHECK (auth_type IN ('USOS', 'OTP', 'DOCUMENT'));

-- the cleanup of inactive unverified accounts scans only these rows
CREATE INDEX idx_users_created_at_unverified ON users (created_at) WHERE verified_at IS NULL AND deleted_at IS NULL;

ALTER TABLE oauth_states ADD COLUMN link_user_id UUID REFERENCES users(id) ON DELETE CASCADE;

CREATE TABLE usos_links (
    code_hash BYTEA PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    identity JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_usos_links_user_id ON usos_links (user_id);
CREATE INDEX idx_usos_links_expires_at ON usos_links (expires_at);

-- +goose Down
DROP TABLE usos_links;

ALTER TABLE oauth_states DROP COLUMN link_user_id;

DROP INDEX idx_users_created_at_unverified;

DELETE FROM users WHERE university_id IN (SELECT id FROM universities WHERE auth_type = 'DOCUMENT');
DELETE FROM universities WHERE auth_type = 'DOCUMENT';
ALTER TABLE universities DROP CONSTRAINT universities_auth_type_check;
ALTER TABLE universities ADD CONSTRAINT universities_auth_type_check CHECK (auth_type IN ('USOS', 'OTP'));

DELETE FROM users WHERE email IS NULL AND usos_user_id IS NULL AND deleted_at IS NULL;
ALTER TABLE users DROP CONSTRAINT check_identity_present;
ALTER TABLE users ADD CONSTRAINT check_identity_present CHECK (
    email IS NOT NULL OR usos_user_id IS NOT NULL OR deleted_at IS NOT NULL
);

DROP TABLE user_identities;
