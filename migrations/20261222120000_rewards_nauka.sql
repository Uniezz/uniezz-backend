-- +goose Up
-- Coins for adding to Nauka: the first rating of a course or a professor, an uploaded file, the first review of a dorm.
ALTER TABLE coin_grants DROP CONSTRAINT coin_grants_reason_check;
ALTER TABLE coin_grants ADD CONSTRAINT coin_grants_reason_check
    CHECK (reason IN ('welcome', 'like_given', 'like_received', 'comment', 'profile_complete', 'birth_date', 'referral', 'referral_joined', 'daily_quests', 'faq_approved', 'challenge', 'course_rated', 'professor_rated', 'file_uploaded', 'dorm_reviewed'));

ALTER TABLE coin_rates DROP CONSTRAINT coin_rates_key_check;
ALTER TABLE coin_rates ADD CONSTRAINT coin_rates_key_check CHECK (key IN (
    'welcome', 'like_given', 'like_received', 'comment', 'profile_complete', 'birth_date', 'referral',
    'referral_joined', 'daily_quests', 'faq_approved', 'course_rated', 'professor_rated', 'file_uploaded',
    'dorm_reviewed', 'name_color', 'post_frame', 'chat_color', 'super_like'
));

INSERT INTO coin_rates (key, amount) VALUES
    ('course_rated', 10), ('professor_rated', 10), ('file_uploaded', 10), ('dorm_reviewed', 15);

-- +goose Down
WITH removed AS (
    DELETE FROM coin_grants
    WHERE reason IN ('course_rated', 'professor_rated', 'file_uploaded', 'dorm_reviewed')
    RETURNING user_id, amount
)
UPDATE coin_balances b
SET coins = GREATEST(b.coins - r.amount, 0)
FROM (SELECT user_id, SUM(amount) AS amount FROM removed GROUP BY user_id) r
WHERE b.user_id = r.user_id;

DELETE FROM coin_rates WHERE key IN ('course_rated', 'professor_rated', 'file_uploaded', 'dorm_reviewed');

ALTER TABLE coin_rates DROP CONSTRAINT coin_rates_key_check;
ALTER TABLE coin_rates ADD CONSTRAINT coin_rates_key_check CHECK (key IN (
    'welcome', 'like_given', 'like_received', 'comment', 'profile_complete', 'birth_date', 'referral',
    'referral_joined', 'daily_quests', 'faq_approved', 'name_color', 'post_frame', 'chat_color', 'super_like'
));

ALTER TABLE coin_grants DROP CONSTRAINT coin_grants_reason_check;
ALTER TABLE coin_grants ADD CONSTRAINT coin_grants_reason_check
    CHECK (reason IN ('welcome', 'like_given', 'like_received', 'comment', 'profile_complete', 'birth_date', 'referral', 'referral_joined', 'daily_quests', 'faq_approved', 'challenge'));
