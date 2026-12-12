-- +goose Up
CREATE TABLE verification_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    media_id UUID REFERENCES media(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'declined')),
    reason TEXT CHECK (reason IN ('unreadable', 'not_student_id', 'expired_document', 'name_mismatch', 'not_reviewed', 'other')),
    note TEXT CHECK (length(note) <= 500),
    decided_by UUID REFERENCES users(id) ON DELETE SET NULL,
    decided_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT check_verification_requests_reason CHECK ((status = 'declined') = (reason IS NOT NULL))
);

CREATE UNIQUE INDEX uq_verification_requests_pending ON verification_requests (user_id) WHERE status = 'pending';
CREATE INDEX idx_verification_requests_user_id_created_at ON verification_requests (user_id, created_at DESC, id DESC);
CREATE INDEX idx_verification_requests_created_at_pending ON verification_requests (created_at, id) WHERE status = 'pending';
CREATE INDEX idx_verification_requests_decided_at ON verification_requests (decided_at);
CREATE INDEX idx_verification_requests_decided_by ON verification_requests (decided_by);
CREATE INDEX idx_verification_requests_media_id ON verification_requests (media_id);

CREATE TRIGGER set_verification_requests_updated_at
    BEFORE UPDATE ON verification_requests
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_type_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message', 'remove_dorm_review',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban',
        'approve_verification', 'decline_verification', 'revoke_verification'
    ));

-- +goose Down
DELETE FROM moderation_actions WHERE type IN ('approve_verification', 'decline_verification', 'revoke_verification');
ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_type_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message', 'remove_dorm_review',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban'
    ));

DROP TABLE verification_requests;
