package push

import (
	"strings"
	"testing"
	"time"
)

func TestWordingOfDay(t *testing.T) {
	for event, languages := range otherWordings {
		for language, base := range phrases[event] {
			if len(languages[language]) == 0 {
				t.Errorf("%s has no other wordings in %s", event, language)
				continue
			}
			seen := map[string]bool{}
			for day := range len(languages[language]) + 1 {
				text := wordingOfDay(event, language, time.Unix(0, 0).AddDate(0, 0, day))
				seen[text] = true
				if strings.Count(text, "%d") != strings.Count(base, "%d") {
					t.Errorf("%s in %s: %q has other numbers than %q", event, language, text, base)
				}
			}
			if len(seen) != len(languages[language])+1 {
				t.Errorf("%s in %s repeats a wording within %d days", event, language, len(seen))
			}
		}
	}
	if got, want := wordingOfDay(EventQuestsWaiting, "xx", time.Unix(0, 0).AddDate(0, 0, 1)), otherWordings[EventQuestsWaiting][defaultLanguage][0]; got != want {
		t.Errorf("unknown language = %q, want %q", got, want)
	}
}
