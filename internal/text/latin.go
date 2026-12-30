package text

import (
	"strings"
	"unicode"
)

// The spelling of machine-readable passports (ICAO 9303) for Russian, Ukrainian and Belarusian.
var latinSpellings = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'ґ': "g", 'д': "d", 'е': "e", 'ё': "e", 'є': "ie",
	'ж': "zh", 'з': "z", 'и': "i", 'і': "i", 'ї': "i", 'й': "i", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ў': "u", 'ф': "f",
	'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "ie", 'ы': "y", 'ь': "",
	'э': "e", 'ю': "iu", 'я': "ia",
}

// Latin spells Cyrillic letters in Latin ones and leaves every other character as it is.
func Latin(s string) string {
	var b strings.Builder
	for _, r := range s {
		lower := unicode.ToLower(r)
		spelling, ok := latinSpellings[lower]
		switch {
		case !ok:
			b.WriteRune(r)
		case r != lower && spelling != "":
			b.WriteString(strings.ToUpper(spelling[:1]) + spelling[1:])
		default:
			b.WriteString(spelling)
		}
	}
	return b.String()
}

func HasCyrillic(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) })
}
