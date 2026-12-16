package profile

import (
	"context"

	"github.com/google/uuid"
)

func (m Module) listProgrammes(ctx context.Context, userID uuid.UUID) ([]programmeRow, error) {
	return m.programmes.list(ctx, userID)
}

func (m Module) createProgramme(ctx context.Context, userID uuid.UUID, f programmeFields) (*programmeRow, error) {
	var created *programmeRow
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		row, err := m.programmes.create(ctx, userID, f)
		if err != nil {
			return err
		}
		created = row
		return m.groups.JoinAutoGroups(ctx, userID, row.ProgrammeID)
	})
	return created, err
}

func (m Module) replaceProgramme(ctx context.Context, userID, id uuid.UUID, f programmeFields) (*programmeRow, error) {
	var updated *programmeRow
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		before, err := m.programmes.catalogueID(ctx, userID, id)
		if err != nil {
			return err
		}
		row, err := m.programmes.replace(ctx, userID, id, f)
		if err != nil {
			return err
		}
		updated = row
		if row.ProgrammeID == nil || (before != nil && *before == *row.ProgrammeID) {
			return nil
		}
		return m.groups.JoinAutoGroups(ctx, userID, row.ProgrammeID)
	})
	return updated, err
}

func (m Module) deleteProgramme(ctx context.Context, userID, id uuid.UUID) error {
	return m.programmes.delete(ctx, userID, id)
}
