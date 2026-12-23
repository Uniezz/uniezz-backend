package feed

import (
	"context"
	"slices"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/google/uuid"
)

// the like counts at which the author hears that their post is taking off
var postMilestones = []int{10, 25, 50, 100}

func (m Module) setPostLike(ctx context.Context, userID, postID uuid.UUID, liked bool) (*LikeState, int, error) {
	var state *LikeState
	earned := 0
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		post, err := m.posts.lock(ctx, postID, nil, false)
		if err != nil {
			return err
		}
		if liked {
			if err := m.posts.visible(ctx, userID, postID); err != nil {
				return err
			}
		}
		var change *likeChange
		state, change, err = m.setLike(ctx, postLikes, postID, userID, liked)
		if err != nil || change == nil {
			return err
		}
		if err := m.likes.countWeekly(ctx, postID, change.likedAt, change.delta); err != nil {
			return err
		}
		if !liked || post.AuthorID == userID {
			return nil
		}
		err = m.push.Notify(ctx, push.SendArgs{Event: push.EventPostLike, RecipientIDs: []uuid.UUID{post.AuthorID}, ActorID: userID, PostID: &postID, Others: state.LikesCount - 1})
		if err != nil {
			return err
		}
		if slices.Contains(postMilestones, state.LikesCount) {
			err = m.push.Notify(ctx, push.SendArgs{Event: push.EventPostMilestone, RecipientIDs: []uuid.UUID{post.AuthorID}, PostID: &postID, Count: state.LikesCount})
			if err != nil {
				return err
			}
		}
		paid, err := m.rewards.Grant(ctx, userID, rewards.ReasonLikeGiven, &postID, nil)
		if err != nil || paid == 0 {
			return err
		}
		if _, err := m.rewards.Grant(ctx, post.AuthorID, rewards.ReasonLikeReceived, &postID, &userID); err != nil {
			return err
		}
		bonus, err := m.rewards.Progress(ctx, userID, rewards.QuestLike)
		earned = paid + bonus
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	return state, earned, nil
}

func (m Module) setCommentLike(ctx context.Context, userID, commentID uuid.UUID, liked bool) (*LikeState, error) {
	var state *LikeState
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.comments.lockLive(ctx, commentID); err != nil {
			return err
		}
		if liked {
			if err := m.comments.visible(ctx, userID, commentID); err != nil {
				return err
			}
		}
		var change *likeChange
		var err error
		state, change, err = m.setLike(ctx, commentLikes, commentID, userID, liked)
		if err != nil || change == nil || !liked {
			return err
		}
		ref, err := m.comments.ref(ctx, commentID)
		if err != nil || ref.AuthorID == nil {
			return err
		}
		return m.push.Notify(ctx, push.SendArgs{Event: push.EventCommentLike, RecipientIDs: []uuid.UUID{*ref.AuthorID}, ActorID: userID, PostID: &ref.PostID, CommentID: &commentID, Others: state.LikesCount - 1})
	})
	if err != nil {
		return nil, err
	}
	return state, nil
}

type likeChange struct {
	likedAt time.Time
	delta   int
}

func (m Module) setLike(ctx context.Context, t likeTarget, targetID, userID uuid.UUID, liked bool) (*LikeState, *likeChange, error) {
	var likedAt *time.Time
	var err error
	delta := 1
	if liked {
		likedAt, err = m.likes.add(ctx, t, targetID, userID)
	} else {
		likedAt, err = m.likes.remove(ctx, t, targetID, userID)
		delta = -1
	}
	if err != nil {
		return nil, nil, err
	}
	if likedAt == nil {
		count, err := m.likes.current(ctx, t, targetID)
		if err != nil {
			return nil, nil, err
		}
		return &LikeState{Liked: liked, LikesCount: count}, nil, nil
	}
	count, err := m.likes.count(ctx, t, targetID, delta)
	if err != nil {
		return nil, nil, err
	}
	return &LikeState{Liked: liked, LikesCount: count}, &likeChange{likedAt: *likedAt, delta: delta}, nil
}

type postLikeQuery struct {
	ViewerID uuid.UUID
	PostID   uuid.UUID
	Cursor   string
	Limit    int
}

func (m Module) listPostLikes(ctx context.Context, q postLikeQuery) ([]PostLike, *string, error) {
	filter := postLikeFilter{ViewerID: q.ViewerID, PostID: q.PostID, Limit: q.Limit + 1}
	if q.Cursor != "" {
		var after pageCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, err
		}
		filter.After = &after
	}

	if err := m.posts.visible(ctx, q.ViewerID, q.PostID); err != nil {
		return nil, nil, err
	}
	rows, err := m.likes.listOfPost(ctx, filter)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, q.Limit, func(last postLikeRow) any {
		return pageCursor{CreatedAt: last.LikedAt, ID: last.Student.ID}
	})
	if err != nil {
		return nil, nil, err
	}

	items := make([]PostLike, 0, len(rows))
	for _, row := range rows {
		items = append(items, PostLike{Student: m.toAuthor(ctx, row.Student), LikedAt: row.LikedAt})
	}
	return items, next, nil
}
