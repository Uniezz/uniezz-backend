package study

import (
	"context"

	"github.com/Uniezz/uniezz-backend/internal/auth"
)

var _ auth.UniversityImporter = Module{}

func (m Module) ImportUniversity(ctx context.Context, id auth.UniversityID) error {
	if err := m.jobs.Enqueue(ctx, ImportProgrammesArgs{University: id}); err != nil {
		return err
	}
	return m.jobs.Enqueue(ctx, ImportProfessorsArgs{University: id})
}
