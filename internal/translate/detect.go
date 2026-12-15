package translate

import (
	"strings"
	"sync"
	"unicode"

	"github.com/pemistahl/lingua-go"
)

const (
	minRelativeDistance = 0.1
	minLetters          = 2
)

var detector = sync.OnceValue(func() lingua.LanguageDetector {
	return lingua.NewLanguageDetectorBuilder().
		FromLanguages(lingua.Polish, lingua.English, lingua.Ukrainian, lingua.Russian, lingua.Belarusian).
		WithLowAccuracyMode().
		WithMinimumRelativeDistance(minRelativeDistance).
		Build()
})

func Detect(text string) (string, bool) {
	lang, ok := detector().DetectLanguageOf(text)
	if !ok {
		return "", false
	}
	return strings.ToLower(lang.IsoCode639_1().String()), true
}

func Translatable(text string) bool {
	letters := 0
	for _, r := range text {
		if unicode.IsLetter(r) {
			letters++
			if letters >= minLetters {
				return true
			}
		}
	}
	return false
}
