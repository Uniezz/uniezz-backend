package translate

import "testing"

func TestDetect(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		want   string
		wantOK bool
	}{
		{"polish", "Szukam współlokatora do akademika", "pl", true},
		{"english", "Looking for a roommate near campus", "en", true},
		{"ukrainian", "Шукаю сусіда в гуртожиток, хто знає де купити квиток на автобус?", "uk", true},
		{"russian", "Ищу соседа в общежитие, кто знает где купить билет на автобус?", "ru", true},
		{"text without words is unknown", "ok 👍", "", false},
		{"empty text is unknown", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Detect(tc.text)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("Detect(%q) = %q, %v; want %q, %v", tc.text, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
