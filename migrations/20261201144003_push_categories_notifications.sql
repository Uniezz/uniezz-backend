-- +goose Up
ALTER TABLE push_settings
    ALTER COLUMN enabled SET DEFAULT TRUE,
    ADD COLUMN messages BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN matches BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN social BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN rewards BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE push_notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event TEXT NOT NULL CHECK (event IN ('match', 'comment', 'reply', 'follow', 'post_like', 'comment_like', 'course_comment', 'referral')),
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    group_key UUID NOT NULL,
    others INTEGER NOT NULL DEFAULT 0 CHECK (others >= 0),
    post_id UUID,
    comment_id UUID,
    course_id UUID,
    preview TEXT NOT NULL DEFAULT '' CHECK (char_length(preview) <= 150),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_push_notifications_group ON push_notifications (user_id, event, group_key);
CREATE INDEX idx_push_notifications_user_id_updated_at ON push_notifications (user_id, updated_at DESC, id DESC);
CREATE INDEX idx_push_notifications_actor_id ON push_notifications (actor_id);
CREATE INDEX idx_push_notifications_updated_at ON push_notifications (updated_at);

CREATE TRIGGER set_push_notifications_updated_at
BEFORE UPDATE ON push_notifications
FOR EACH ROW
EXECUTE FUNCTION update_updated_at_column();

-- +goose Down
DROP TABLE push_notifications;

ALTER TABLE push_settings
    DROP COLUMN rewards,
    DROP COLUMN social,
    DROP COLUMN matches,
    DROP COLUMN messages,
    ALTER COLUMN enabled DROP DEFAULT;
