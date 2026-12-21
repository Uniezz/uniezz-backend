-- +goose Up
ALTER TABLE push_notifications DROP CONSTRAINT push_notifications_event_check;
ALTER TABLE push_notifications ADD CONSTRAINT push_notifications_event_check
    CHECK (event IN ('match', 'comment', 'reply', 'follow', 'post_like', 'comment_like', 'course_comment', 'referral', 'gift', 'super_like', 'campaign'));
ALTER TABLE push_notifications ADD COLUMN campaign_id UUID REFERENCES campaigns(id) ON DELETE CASCADE;
CREATE INDEX idx_push_notifications_campaign_id ON push_notifications (campaign_id);

-- +goose Down
DELETE FROM push_notifications WHERE event = 'campaign';
ALTER TABLE push_notifications DROP COLUMN campaign_id;
ALTER TABLE push_notifications DROP CONSTRAINT push_notifications_event_check;
ALTER TABLE push_notifications ADD CONSTRAINT push_notifications_event_check
    CHECK (event IN ('match', 'comment', 'reply', 'follow', 'post_like', 'comment_like', 'course_comment', 'referral', 'gift', 'super_like'));
