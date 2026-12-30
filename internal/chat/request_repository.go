package chat

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

type requestFilter struct {
	SenderID    uuid.UUID
	RecipientID uuid.UUID
}

type suggestionFilter struct {
	ViewerID    uuid.UUID
	Limit       int
	OtherGender int
	LoadWindow  time.Duration
}

type inboxRow struct {
	SenderIsNew bool
	Pending     int
}

type requestRepository struct {
	db database.DB
}

func newRequestRepository(db database.DB) *requestRepository {
	return &requestRepository{db: db}
}

// acceptsRequests is true when student o takes a message request from student v; it needs requestJoins.
func acceptsRequests(arg func(any) string) string {
	everyone, university, adult := arg(WhoEveryone), arg(WhoUniversity), arg(adultAge)
	return `(COALESCE(s.who_can_message, ` + everyone + `) = ` + everyone + ` OR (s.who_can_message = ` + university + ` AND o.university_id = v.university_id))
			  AND NOT COALESCE(
			      vp.birth_date <= CURRENT_DATE - make_interval(years => ` + adult + `)
			      AND op.birth_date > CURRENT_DATE - make_interval(years => ` + adult + `), false)`
}

const requestJoins = `
			LEFT JOIN chat_settings s ON s.user_id = o.id
			LEFT JOIN connection_preferences vp ON vp.user_id = v.id
			LEFT JOIN connection_preferences op ON op.user_id = o.id`

func (r *requestRepository) canStart(ctx context.Context, f requestFilter) (bool, error) {
	var args database.Args
	arg := args.Add
	sender, recipient := arg(f.SenderID), arg(f.RecipientID)
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM public_profiles o
			JOIN public_profiles v ON v.id = ` + sender + requestJoins + `
			WHERE o.id = ` + recipient + `
			  AND ` + auth.NotHidden(sender, recipient) + `
			  AND ` + acceptsRequests(arg) + `)`
	var ok bool
	if err := r.db.Conn(ctx).QueryRow(ctx, query, args...).Scan(&ok); err != nil {
		return false, fmt.Errorf("check message request: %w", err)
	}
	return ok, nil
}

// suggest picks students the viewer can write to: up to OtherGender of the other gender, one more, then anyone
// for the places left. Those with the fewest recent requests come first, so nobody is flooded.
func (r *requestRepository) suggest(ctx context.Context, f suggestionFilter) ([]uuid.UUID, error) {
	var args database.Args
	arg := args.Add
	query := `
		WITH allowed AS (
			SELECT o.id, COALESCE(od.gender <> vd.gender, false) AS other_gender,
				(SELECT COUNT(*) FROM chat_conversations c
				 WHERE (c.direct_user_low = o.id OR c.direct_user_high = o.id) AND c.started_by <> o.id
				   AND c.origin = ` + arg(OriginRequest) + ` AND c.created_at > NOW() - ` + arg(f.LoadWindow) + `::interval) AS recent
			FROM public_profiles v
			JOIN discovery_profiles vd ON vd.id = v.id
			JOIN public_profiles o ON o.id <> v.id
			JOIN discovery_profiles od ON od.id = o.id
			JOIN student_onboarding n ON n.user_id = o.id` + requestJoins + `
			WHERE v.id = ` + arg(f.ViewerID) + `
			  AND cardinality(o.roles) = 0
			  AND ` + auth.NotHidden("v.id", "o.id") + `
			  AND ` + acceptsRequests(arg) + `
			  AND NOT EXISTS (SELECT 1 FROM connected_pairs p WHERE p.user_id = v.id AND p.other_id = o.id)
			  AND NOT EXISTS (
				SELECT 1 FROM chat_conversations c
				WHERE c.direct_user_low = LEAST(v.id, o.id) AND c.direct_user_high = GREATEST(v.id, o.id))),
		ranked AS (
			SELECT id, other_gender, ROW_NUMBER() OVER (PARTITION BY other_gender ORDER BY recent, random()) AS place
			FROM allowed)
		SELECT id FROM ranked
		ORDER BY place <= CASE WHEN other_gender THEN ` + arg(f.OtherGender) + `::int ELSE ` + arg(f.Limit-f.OtherGender) + `::int END DESC,
			other_gender DESC, place
		LIMIT ` + arg(f.Limit)
	return scanUUIDs(ctx, r.db, "suggest students to write to", query, args...)
}

func (r *requestRepository) newAccountInbox(ctx context.Context, conversationID, senderID uuid.UUID, newAccountAge time.Duration) (*inboxRow, error) {
	const query = `
		WITH target AS (
			SELECT CASE WHEN direct_user_low = $2 THEN direct_user_high ELSE direct_user_low END AS recipient_id
			FROM chat_conversations WHERE id = $1)
		SELECT
			EXISTS (SELECT 1 FROM public_profiles p WHERE p.id = $2 AND p.created_at > NOW() - $3::interval),
			(SELECT COUNT(*)
			 FROM target t
			 JOIN chat_conversations c ON c.direct_user_low = t.recipient_id OR c.direct_user_high = t.recipient_id
			 JOIN public_profiles s ON s.id = c.started_by
			 WHERE c.id <> $1 AND c.status = $4 AND c.started_by <> t.recipient_id AND c.last_seq > 0
			   AND s.created_at > NOW() - $3::interval)`
	var inbox inboxRow
	err := r.db.Conn(ctx).QueryRow(ctx, query, conversationID, senderID, newAccountAge, StatusPending).Scan(&inbox.SenderIsNew, &inbox.Pending)
	if err != nil {
		return nil, fmt.Errorf("count message requests: %w", err)
	}
	return &inbox, nil
}

func (r *requestRepository) accept(ctx context.Context, viewerID, id uuid.UUID) error {
	const query = `
		UPDATE chat_conversations c SET status = $3
		WHERE c.id = $1 AND c.kind = $4 AND c.started_by <> $2 AND c.status = $5 AND c.last_seq > 0
		  AND EXISTS (SELECT 1 FROM chat_members m WHERE m.conversation_id = c.id AND m.user_id = $2)`
	if _, err := r.db.Conn(ctx).Exec(ctx, query, id, viewerID, StatusApproved, KindDirect, StatusPending); err != nil {
		return fmt.Errorf("accept message request: %w", err)
	}
	return nil
}

func (r *requestRepository) decline(ctx context.Context, viewerID, id uuid.UUID) error {
	const query = `
		UPDATE chat_conversations c SET status = $3
		WHERE c.id = $1 AND c.kind = $4 AND c.started_by <> $2 AND c.status IN ($3, $5) AND c.last_seq > 0
		  AND EXISTS (SELECT 1 FROM chat_members m WHERE m.conversation_id = c.id AND m.user_id = $2)`
	result, err := r.db.Conn(ctx).Exec(ctx, query, id, viewerID, StatusDeclined, KindDirect, StatusPending)
	if err != nil {
		return fmt.Errorf("decline message request: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
