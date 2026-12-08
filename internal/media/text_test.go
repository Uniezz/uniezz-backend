package media

import (
	"errors"
	"strings"
	"testing"
)

func TestCleanFileName(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"keeps a plain name", "Notes.pdf", "Notes.pdf", false},
		{"drops a unix path", "/home/me/Notes.pdf", "Notes.pdf", false},
		{"drops a windows path", `C:\Users\me\Notes.pdf`, "Notes.pdf", false},
		{"strips markup and spaces", "  <i>Notes</i>.pdf ", "Notes.pdf", false},
		{"accepts 255 characters", strings.Repeat("ą", 251) + ".txt", strings.Repeat("ą", 251) + ".txt", false},
		{"rejects 256 characters", strings.Repeat("a", 252) + ".txt", "", true},
		{"rejects an empty name", "   ", "", true},
		{"rejects a bare directory", "folder/", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in
			got, err := cleanFileName(&in)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidUpload) {
					t.Errorf("error = %v, want ErrInvalidUpload", err)
				}
				return
			}
			if err != nil || got == nil || *got != tc.want {
				t.Errorf("cleanFileName(%q) = %v, %v; want %q", tc.in, got, err, tc.want)
			}
		})
	}

	t.Run("no name stays no name", func(t *testing.T) {
		got, err := cleanFileName(nil)
		if got != nil || err != nil {
			t.Errorf("cleanFileName(nil) = %v, %v", got, err)
		}
	})
}
