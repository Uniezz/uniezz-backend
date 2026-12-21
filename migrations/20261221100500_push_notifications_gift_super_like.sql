-- +goose Up
ALTER TABLE push_notifications DROP CONSTRAINT push_notifications_event_check;
ALTER TABLE push_notifications ADD CONSTRAINT push_notifications_event_check
    CHECK (event IN ('match', 'comment', 'reply', 'follow', 'post_like', 'comment_like', 'course_comment', 'referral', 'gift', 'super_like'));
ALTER TABLE push_notifications ADD COLUMN mode TEXT;

-- +goose Down
ALTER TABLE push_notifications DROP COLUMN mode;
DELETE FROM push_notifications WHERE event IN ('gift', 'super_like');
ALTER TABLE push_notifications DROP CONSTRAINT push_notifications_event_check;
ALTER TABLE push_notifications ADD CONSTRAINT push_notifications_event_check
    CHECK (event IN ('match', 'comment', 'reply', 'follow', 'post_like', 'comment_like', 'course_comment', 'referral'));
