package translate

type Language string

const (
	Polish    Language = "pl"
	English   Language = "en"
	Ukrainian Language = "uk"
	Russian   Language = "ru"
)

var Targets = []Language{Polish, English, Ukrainian, Russian}

func ReadingLanguage(userLanguage string) Language {
	switch userLanguage {
	case "pl", "en", "uk", "ru":
		return Language(userLanguage)
	case "be":
		return Russian
	default:
		return English
	}
}
