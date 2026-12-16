package chat

import (
	"context"

	"github.com/google/uuid"
)

type JoinAutoGroupsArgs struct {
	UserID      uuid.UUID  `json:"userId"`
	ProgrammeID *uuid.UUID `json:"programmeId,omitempty"`
}

func (JoinAutoGroupsArgs) Kind() string { return "chat.join-auto-groups.v1" }

func (m Module) joinAutoGroups(ctx context.Context, args JoinAutoGroupsArgs) error {
	var notes []notification
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		targets, err := m.autoTargets(ctx, args.UserID, args.ProgrammeID)
		if err != nil {
			return err
		}
		var last *joinedGroup
		for _, t := range targets {
			group, joinNotes, err := m.joinAutoGroup(ctx, args.UserID, t, args.ProgrammeID != nil)
			if err != nil {
				return err
			}
			if group == nil {
				continue
			}
			notes = append(notes, joinNotes...)
			notes = append(notes, notification{Event: eventGroupJoined, Recipients: []uuid.UUID{args.UserID}, ConversationID: group.ConversationID, GroupName: group.Name, Scope: group.Scope})
			last = group
		}
		if last == nil {
			return nil
		}
		return m.push.NotifyJoined(ctx, args.UserID, last.ConversationID, last.Name)
	})
	if err != nil {
		return err
	}

	m.publish(ctx, notes)
	return nil
}
