package text

import "testing"

func TestLatin(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{in: "Кирилл", want: "Kirill"},
		{in: "Щербаков-Юрьев", want: "Shcherbakov-Iurev"},
		{in: "Їжак", want: "Izhak"},
		{in: "Дар'я Каўрус", want: "Dar'ia Kaurus"},
		{in: "Łukasz Żółć", want: "Łukasz Żółć"},
		{in: "", want: ""},
	} {
		got := Latin(tc.in)
		if got != tc.want {
			t.Errorf("Latin(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if HasCyrillic(got) {
			t.Errorf("Latin(%q) = %q still has Cyrillic", tc.in, got)
		}
	}
}

func TestHasCyrillic(t *testing.T) {
	for in, want := range map[string]bool{"Кирилл": true, "Mаria": true, "Łukasz": false, "": false} {
		if got := HasCyrillic(in); got != want {
			t.Errorf("HasCyrillic(%q) = %v, want %v", in, got, want)
		}
	}
}
