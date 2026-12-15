package translate

import (
	"context"
	"strings"
)

type Engine interface {
	Translate(ctx context.Context, texts []string, source string, target Language) ([]string, string, error)
}

type Result struct {
	Language     string
	Translations map[Language][]string
}

// Run translates texts into every target except their own language and the
// ones in done. On an error it returns what it translated so far, so the
// caller can store that and a retry does not pay for it again.
func Run(ctx context.Context, engine Engine, texts []string, done map[string]bool) (Result, error) {
	res := Result{Translations: map[Language][]string{}}
	whole := strings.Join(texts, "\n\n")
	if !Translatable(whole) {
		return res, nil
	}

	res.Language, _ = Detect(whole)
	for _, target := range Targets {
		if res.Language == string(target) || done[string(target)] {
			continue
		}
		out, detected, err := engine.Translate(ctx, texts, res.Language, target)
		if err != nil {
			return res, err
		}
		res.Language = detected
		if detected == string(target) {
			continue
		}
		res.Translations[target] = out
	}
	return res, nil
}

func LanguageOrNil(lang string) *string {
	if lang == "" {
		return nil
	}
	return &lang
}
