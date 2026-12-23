package meetups

import (
	"context"
	"time"
)

const (
	archiveEvery = 15 * time.Minute
	archiveAfter = 48 * time.Hour
	archiveBatch = 200
)

type ArchiveChatsArgs struct{}

func (ArchiveChatsArgs) Kind() string { return "meetups.archive-chats.v1" }

func (m Module) archiveChats(ctx context.Context, _ ArchiveChatsArgs) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		ids, err := m.meetups.markChatsArchived(ctx, archiveAfter, archiveBatch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := m.chat.ArchiveMeetupChat(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
}
