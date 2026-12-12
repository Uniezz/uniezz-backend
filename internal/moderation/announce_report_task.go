package moderation

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type AnnounceReportArgs struct {
	ReporterID uuid.UUID `json:"reporterId"`
	TargetType string    `json:"targetType"`
}

func (AnnounceReportArgs) Kind() string { return "moderation.announce-report.v1" }

func (m Module) announceReport(ctx context.Context, args AnnounceReportArgs) error {
	if m.alerts == nil {
		return nil
	}
	n, err := m.reports.countPending(ctx)
	if err != nil {
		return err
	}
	return m.alerts.Send(ctx, reportText(args.TargetType, n))
}

func reportText(targetType string, pending int) string {
	return fmt.Sprintf("🚩 Someone reported a %s · %d pending in total · check the moderation panel", strings.ReplaceAll(targetType, "_", " "), pending)
}
