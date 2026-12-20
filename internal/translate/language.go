package translate

type Language string

const (
	Polish    Language = "pl"
	English   Language = "en"
	Ukrainian Language = "uk"
	Russian   Language = "ru"
)

var Targets = []Language{Polish, English, Ukrainian, Russian}

// Original asks for every text as its author wrote it: no translation is stored under it.
const Original Language = ""

// ReadingLanguage is the language other students' text is shown in: Original when the student turned
// translation off.
func ReadingLanguage(userLanguage string, translateContent bool) Language {
	if !translateContent {
		return Original
	}
	switch userLanguage {
	case "pl", "en", "uk", "ru":
		return Language(userLanguage)
	case "be":
		return Russian
	default:
		return English
	}
}
