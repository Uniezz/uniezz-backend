-- +goose Up
CREATE TEMP TABLE auto_group_targets ON COMMIT DROP AS
SELECT gen_random_uuid() AS id, t.scope, t.key, t.name
FROM (
    SELECT 'everyone' AS scope, '' AS key, 'uniezz' AS name
    WHERE EXISTS (SELECT 1 FROM student_affiliations)
    UNION
    SELECT 'city', u.city, LEFT(u.city, 80)
    FROM student_affiliations a
    JOIN supported_universities u ON u.id = a.university_id
    UNION
    SELECT 'university', u.id, LEFT(u.name, 80)
    FROM student_affiliations a
    JOIN supported_universities u ON u.id = a.university_id
    UNION
    SELECT 'programme', p.id::text,
        CASE WHEN char_length(p.name) > 80 - char_length(s.suffix)
            THEN LEFT(p.name, 79 - char_length(s.suffix)) || '…'
            ELSE p.name
        END || s.suffix
    FROM student_catalogue_programmes sp
    JOIN supported_programmes p ON p.id = sp.programme_id AND p.active
    CROSS JOIN LATERAL (
        SELECT ' · ' || UPPER(p.university_id) || COALESCE(' · ' || CASE p.level
            WHEN 'first_cycle' THEN 'I st.'
            WHEN 'second_cycle' THEN 'II st.'
            WHEN 'long_cycle' THEN 'jednolite'
        END, '') AS suffix
    ) s
) t
WHERE NOT EXISTS (SELECT 1 FROM chat_auto_groups g WHERE g.scope = t.scope AND g.key = t.key);

INSERT INTO chat_conversations (id, kind, name, status)
SELECT id, 'group', name, 'approved' FROM auto_group_targets;

INSERT INTO chat_auto_groups (conversation_id, scope, key)
SELECT id, scope, key FROM auto_group_targets;

INSERT INTO chat_members (conversation_id, user_id, role, last_read_seq, muted)
SELECT g.conversation_id, a.user_id, 'member', c.last_seq, TRUE
FROM student_affiliations a
JOIN supported_universities u ON u.id = a.university_id
JOIN chat_auto_groups g ON g.scope = 'everyone'
    OR (g.scope = 'city' AND g.key = u.city)
    OR (g.scope = 'university' AND g.key = u.id)
JOIN chat_conversations c ON c.id = g.conversation_id
WHERE NOT EXISTS (SELECT 1 FROM chat_auto_group_exits e WHERE e.conversation_id = g.conversation_id AND e.user_id = a.user_id)
ON CONFLICT (conversation_id, user_id) DO NOTHING;

INSERT INTO chat_members (conversation_id, user_id, role, last_read_seq, muted)
SELECT DISTINCT g.conversation_id, sp.user_id, 'member', c.last_seq, FALSE
FROM student_catalogue_programmes sp
JOIN chat_auto_groups g ON g.scope = 'programme' AND g.key = sp.programme_id::text
JOIN chat_conversations c ON c.id = g.conversation_id
WHERE NOT EXISTS (SELECT 1 FROM chat_auto_group_exits e WHERE e.conversation_id = g.conversation_id AND e.user_id = sp.user_id)
ON CONFLICT (conversation_id, user_id) DO NOTHING;

-- +goose Down
DELETE FROM chat_conversations
WHERE id IN (SELECT conversation_id FROM chat_auto_groups);
