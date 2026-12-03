-- +goose Up
ALTER TABLE moderation_actions
    ADD COLUMN reason TEXT CHECK (reason IN (
        'spam', 'harassment', 'hate_speech', 'sexual_content', 'csae', 'illegal_content',
        'impersonation', 'intellectual_property', 'other'
    )),
    ADD COLUMN note TEXT CHECK (char_length(note) <= 500);

-- +goose Down
ALTER TABLE moderation_actions
    DROP COLUMN note,
    DROP COLUMN reason;
