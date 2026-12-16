package chat

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/profile"
	"github.com/google/uuid"
)

var _ profile.GroupJoiner = Module{}

func (m Module) JoinAutoGroups(ctx context.Context, userID uuid.UUID, programmeID *uuid.UUID) error {
	return m.jobs.Enqueue(ctx, JoinAutoGroupsArgs{UserID: userID, ProgrammeID: programmeID})
}
