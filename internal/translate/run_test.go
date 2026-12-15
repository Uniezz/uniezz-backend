package translate

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type fakeEngine struct {
	calls    []Language
	sources  []string
	detected string
	failOn   Language
}

func (f *fakeEngine) Translate(_ context.Context, texts []string, source string, target Language) ([]string, string, error) {
	f.calls = append(f.calls, target)
	f.sources = append(f.sources, source)
	if target == f.failOn {
		return nil, "", errors.New("google is down")
	}
	out := make([]string, len(texts))
	for i, s := range texts {
		out[i] = string(target) + ":" + s
	}
	if source == "" {
		source = f.detected
	}
	return out, source, nil
}

func TestRun(t *testing.T) {
	ctx := context.Background()
	ukrainian := []string{"Шукаю сусіда в гуртожиток", "Хто знає, де купити квиток на автобус до університету?"}

	t.Run("text is translated into every target but its own language", func(t *testing.T) {
		e := &fakeEngine{}
		res, err := Run(ctx, e, ukrainian, nil)
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if res.Language != "uk" {
			t.Errorf("language = %q", res.Language)
		}
		if !slices.Equal(e.calls, []Language{Polish, English, Russian}) {
			t.Errorf("calls = %v", e.calls)
		}
		if res.Translations[Polish][1] != "pl:"+ukrainian[1] {
			t.Errorf("pl = %q", res.Translations[Polish])
		}
	})

	t.Run("languages already done are skipped", func(t *testing.T) {
		e := &fakeEngine{}
		if _, err := Run(ctx, e, ukrainian, map[string]bool{"pl": true}); err != nil {
			t.Fatalf("run: %v", err)
		}
		if slices.Contains(e.calls, Polish) {
			t.Errorf("calls = %v", e.calls)
		}
	})

	t.Run("an error returns what was translated before it", func(t *testing.T) {
		e := &fakeEngine{failOn: English}
		res, err := Run(ctx, e, ukrainian, nil)
		if err == nil {
			t.Fatal("err = nil")
		}
		if _, ok := res.Translations[Polish]; !ok || len(res.Translations) != 1 {
			t.Errorf("translations = %v, want pl only", res.Translations)
		}
	})

	t.Run("google's detected language is used when the detector is unsure", func(t *testing.T) {
		e := &fakeEngine{detected: "pl"}
		res, err := Run(ctx, e, []string{"ok 12"}, nil)
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if e.sources[0] != "" || res.Language != "pl" {
			t.Errorf("first source = %q, language = %q", e.sources[0], res.Language)
		}
		if _, ok := res.Translations[Polish]; ok {
			t.Error("text was stored as a translation into its own language")
		}
	})

	t.Run("text without words is not sent", func(t *testing.T) {
		e := &fakeEngine{}
		res, err := Run(ctx, e, []string{"👍", "1"}, nil)
		if err != nil || len(e.calls) != 0 || res.Language != "" || len(res.Translations) != 0 {
			t.Errorf("err = %v, calls = %v, res = %+v", err, e.calls, res)
		}
	})
}
