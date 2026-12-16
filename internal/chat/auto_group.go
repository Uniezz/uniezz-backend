package chat

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

type autoScope string

const (
	scopeEveryone   autoScope = "everyone"
	scopeCity       autoScope = "city"
	scopeUniversity autoScope = "university"
	scopeProgramme  autoScope = "programme"

	everyoneGroupName = "uniezz"
)

var levelSuffixes = map[string]string{
	"first_cycle":  "I st.",
	"second_cycle": "II st.",
	"long_cycle":   "jednolite",
}

type autoTarget struct {
	Scope autoScope
	Key   string
	Name  string
}

type joinedGroup struct {
	ConversationID uuid.UUID
	Name           string
	Scope          autoScope
}

func (m Module) autoTargets(ctx context.Context, userID uuid.UUID, only *uuid.UUID) ([]autoTarget, error) {
	a, err := m.autoGroups.affiliation(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var targets []autoTarget
	if only == nil {
		targets = append(targets,
			autoTarget{Scope: scopeEveryone, Key: "", Name: everyoneGroupName},
			autoTarget{Scope: scopeCity, Key: a.City, Name: autoGroupName(a.City, "")},
			autoTarget{Scope: scopeUniversity, Key: a.UniversityID, Name: autoGroupName(a.UniversityName, "")},
		)
	}
	programmes, err := m.autoGroups.programmes(ctx, userID, only)
	if err != nil {
		return nil, err
	}
	for _, p := range programmes {
		suffix := " · " + strings.ToUpper(p.UniversityID)
		if level, ok := levelSuffixes[p.Level]; ok {
			suffix += " · " + level
		}
		targets = append(targets, autoTarget{Scope: scopeProgramme, Key: p.ID.String(), Name: autoGroupName(p.Name, suffix)})
	}
	return targets, nil
}

func (m Module) autoGroup(ctx context.Context, t autoTarget) (uuid.UUID, error) {
	id, err := m.autoGroups.find(ctx, t.Scope, t.Key)
	if !errors.Is(err, ErrNotFound) {
		return id, err
	}
	id, err = m.conversations.createGroup(ctx, t.Name)
	if err != nil {
		return uuid.Nil, err
	}
	created, err := m.autoGroups.create(ctx, id, t.Scope, t.Key)
	if err != nil || created {
		return id, err
	}
	// Another job created the group first and committed while this insert waited on the unique index.
	if err := m.conversations.delete(ctx, id); err != nil {
		return uuid.Nil, err
	}
	return m.autoGroups.find(ctx, t.Scope, t.Key)
}

func (m Module) joinAutoGroup(ctx context.Context, userID uuid.UUID, t autoTarget, rejoin bool) (*joinedGroup, []notification, error) {
	id, err := m.autoGroup(ctx, t)
	if err != nil {
		return nil, nil, err
	}
	if rejoin {
		if err := m.autoGroups.clearExit(ctx, id, userID); err != nil {
			return nil, nil, err
		}
	}
	joined, err := m.autoGroups.join(ctx, id, userID, t.Scope != scopeProgramme)
	if err != nil || !joined {
		return nil, nil, err
	}
	group := &joinedGroup{ConversationID: id, Name: t.Name, Scope: t.Scope}
	if t.Scope != scopeProgramme {
		return group, nil, nil
	}
	message, err := m.writeSystemMessage(ctx, id, userID, systemMemberJoined, map[string]any{"userId": userID.String()}, nil)
	if err != nil {
		return nil, nil, err
	}
	notes, err := m.membershipNotifications(ctx, id, userID, message)
	if err != nil {
		return nil, nil, err
	}
	return group, notes, nil
}
