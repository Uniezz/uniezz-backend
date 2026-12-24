-- +goose Up
-- USOS writes the mode and level into the name ("Romanistyka, stacjonarne I stopnia"), so those programmes missed the
-- catalogue. Programmes without a level stay as they are, as the catalogue may have the name at several levels.
UPDATE student_programmes sp
SET programme_id = p.id, programme_name = p.name, faculty_name = COALESCE(p.faculty_name, sp.faculty_name)
FROM users u, supported_programmes p
WHERE sp.programme_id IS NULL AND u.id = sp.user_id AND p.university_id = u.university_id AND p.level = sp.level
    AND public.search_text(p.name) IN (
        public.search_text(sp.programme_name),
        public.search_text(btrim(split_part(sp.programme_name, ',', 1)))
    );

UPDATE student_programmes sp
SET mode_of_studies = COALESCE(sp.mode_of_studies, same.mode_of_studies),
    year_of_study = COALESCE(sp.year_of_study, same.year_of_study)
FROM (
    SELECT user_id, programme_id, max(mode_of_studies) AS mode_of_studies, max(year_of_study) AS year_of_study
    FROM student_programmes
    GROUP BY user_id, programme_id
    HAVING count(*) > 1
) same
WHERE sp.user_id = same.user_id AND sp.programme_id = same.programme_id;

DELETE FROM student_programmes
WHERE programme_id IS NOT NULL AND id NOT IN (
    SELECT DISTINCT ON (user_id, programme_id) id
    FROM student_programmes
    ORDER BY user_id, programme_id, is_primary DESC, created_at, id
);

CREATE UNIQUE INDEX uq_student_programmes_programme ON student_programmes (user_id, programme_id);

-- +goose Down
-- The merged programmes and their old names are not restored.
DROP INDEX uq_student_programmes_programme;
