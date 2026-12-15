package study

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

const ukrainianFileTitle = "Іспит з диференціальних рівнянь"

func (e *testEnv) fileTranslations(t *testing.T, fileID uuid.UUID) map[string]string {
	t.Helper()
	return e.textTranslations(t, "SELECT language, title FROM course_file_translations WHERE file_id = $1", fileID)
}

func (e *testEnv) textTranslations(t *testing.T, query string, id uuid.UUID) map[string]string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), query, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var lang, text string
		if err := rows.Scan(&lang, &text); err != nil {
			t.Fatal(err)
		}
		out[lang] = text
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTranslateCourseFile(t *testing.T) {
	ctx := context.Background()

	t.Run("a file is queued and its title translated into every language but its own", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		file := e.file(t, author, e.course(t, author, nil).ID, ukrainianFileTitle)

		if n := e.translationJobs(t, TranslateCourseFileArgs{}.Kind(), "fileId", file.ID); n != 1 {
			t.Errorf("jobs = %d, want 1", n)
		}
		if err := e.module.translateCourseFile(ctx, TranslateCourseFileArgs{FileID: file.ID}); err != nil {
			t.Fatalf("translate: %v", err)
		}
		got := e.fileTranslations(t, file.ID)
		if len(got) != 3 || got["en"] != "[en] "+ukrainianFileTitle {
			t.Errorf("translations = %v", got)
		}
		if lang, translated := e.sourceLanguage(t, "course_files", file.ID); lang == nil || *lang != "uk" || !translated {
			t.Errorf("language = %v, translated = %v", lang, translated)
		}
	})

	t.Run("a removed file is not translated", func(t *testing.T) {
		e := newTestEnv(t)
		author := e.student(t)
		file := e.file(t, author, e.course(t, author, nil).ID, ukrainianFileTitle)
		if _, err := e.module.RemoveContent(ctx, "file", file.ID); err != nil {
			t.Fatalf("remove: %v", err)
		}

		if err := e.module.translateCourseFile(ctx, TranslateCourseFileArgs{FileID: file.ID}); err != nil {
			t.Errorf("translate: %v", err)
		}
		if len(e.words.calls) != 0 {
			t.Error("google was called for a removed file")
		}
	})
}
