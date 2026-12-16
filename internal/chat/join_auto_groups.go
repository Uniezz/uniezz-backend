package chat

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) JoinAutoGroups(ctx context.Context, userID uuid.UUID, programmeID *uuid.UUID) error {
	return m.jobs.Enqueue(ctx, JoinAutoGroupsArgs{UserID: userID, ProgrammeID: programmeID})
}
