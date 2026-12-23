-- +goose Up
ALTER TABLE reports DROP CONSTRAINT reports_target_type_check;
ALTER TABLE reports ADD CONSTRAINT reports_target_type_check CHECK (target_type IN (
        'post', 'comment', 'user', 'candidate', 'file', 'course', 'message', 'course_comment', 'professor_review',
        'dorm_review', 'group', 'meetup'
    ));

ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_type_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message', 'remove_dorm_review', 'remove_meetup',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban',
        'approve_verification', 'decline_verification', 'revoke_verification',
        'reset_username'
    ));

-- +goose Down
DELETE FROM moderation_actions WHERE type = 'remove_meetup';
ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_type_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message', 'remove_dorm_review',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban',
        'approve_verification', 'decline_verification', 'revoke_verification',
        'reset_username'
    ));

DELETE FROM reports WHERE target_type = 'meetup';
ALTER TABLE reports DROP CONSTRAINT reports_target_type_check;
ALTER TABLE reports ADD CONSTRAINT reports_target_type_check CHECK (target_type IN (
        'post', 'comment', 'user', 'candidate', 'file', 'course', 'message', 'course_comment', 'professor_review',
        'dorm_review', 'group'
    ));
