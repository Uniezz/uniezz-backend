package moderation

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type DecisionReason string

const (
	ReasonSpam                 DecisionReason = "spam"
	ReasonHarassment           DecisionReason = "harassment"
	ReasonHateSpeech           DecisionReason = "hate_speech"
	ReasonSexualContent        DecisionReason = "sexual_content"
	ReasonChildSexualAbuse     DecisionReason = "csae"
	ReasonIllegalContent       DecisionReason = "illegal_content"
	ReasonImpersonation        DecisionReason = "impersonation"
	ReasonIntellectualProperty DecisionReason = "intellectual_property"
	ReasonOther                DecisionReason = "other"
)

func (DecisionReason) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Enum = nil
	if schema.Extensions == nil {
		schema.Extensions = map[string]any{}
	}
	schema.Extensions["x-extensible-enum"] = []any{
		ReasonSpam, ReasonHarassment, ReasonHateSpeech, ReasonSexualContent, ReasonChildSexualAbuse,
		ReasonIllegalContent, ReasonImpersonation, ReasonIntellectualProperty, ReasonOther,
	}
	return schema
}

type decision struct {
	Reason DecisionReason
	Note   string
}

func (d decision) clean() (decision, error) {
	if _, ok := reasonTexts[d.Reason]; !ok {
		return decision{}, ErrInvalidInput
	}
	note, err := cleanNote(d.Note)
	if err != nil {
		return decision{}, err
	}
	return decision{Reason: d.Reason, Note: note}, nil
}

func (m Module) queueStatement(ctx context.Context, args SendStatementArgs) error {
	if err := m.runner.Enqueue(ctx, args); err != nil {
		return err
	}
	return m.push.Notify(ctx, push.SendArgs{Event: push.EventModeration, RecipientIDs: []uuid.UUID{args.UserID}})
}
