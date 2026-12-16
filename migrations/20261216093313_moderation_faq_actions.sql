-- +goose Up
ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_type_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message', 'remove_dorm_review',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban',
        'approve_verification', 'decline_verification', 'revoke_verification',
        'reset_username', 'reject_faq_proposal', 'remove_faq_entry'
    ));

-- +goose Down
DELETE FROM moderation_actions WHERE type IN ('reject_faq_proposal', 'remove_faq_entry');
ALTER TABLE moderation_actions DROP CONSTRAINT moderation_actions_type_check;
ALTER TABLE moderation_actions ADD CONSTRAINT moderation_actions_type_check CHECK (type IN (
        'review_report', 'dismiss_report', 'remove_post', 'remove_comment', 'remove_file', 'remove_course',
        'remove_course_comment', 'remove_professor_review', 'remove_message', 'remove_dorm_review',
        'grant_moderator', 'revoke_moderator', 'ban', 'unban',
        'approve_verification', 'decline_verification', 'revoke_verification',
        'reset_username'
    ));
