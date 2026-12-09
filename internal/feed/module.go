// Package feed owns the community feed: posts, comments on them and likes.
// Every write that changes a counter locks rows top-down — post, then root
// comment, then reply — and changes the counter in the same transaction, only
// when a row was really inserted or deleted.
package feed

import (
	"context"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	postBurstLimit     = 1
	postBurstWindow    = 2 * time.Minute
	postLimit          = 5
	postWindow         = time.Hour
	commentBurstLimit  = 5
	commentBurstWindow = time.Minute
	commentLimit       = 100
	commentWindow      = time.Hour
)

var (
	_ mediaService  = media.Module{}
	_ rewardService = rewards.Module{}
	_ limiter       = (*ratelimit.Limiter)(nil)
	_ notifier      = push.Module{}
)

type notifier interface {
	Notify(ctx context.Context, args push.SendArgs) error
	Wake()
}

type mediaService interface {
	CheckUpload(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	MarkReady(ctx context.Context, mediaID, ownerUserID uuid.UUID, kind media.Kind) error
	URLOf(ctx context.Context, ref media.Ref) (string, error)
	URLOrNil(ctx context.Context, ref *media.Ref) *string
	MarkDeleting(ctx context.Context, mediaID uuid.UUID) error
	Delete(ctx context.Context, mediaID uuid.UUID) error
}

type rewardService interface {
	Grant(ctx context.Context, userID uuid.UUID, reason rewards.Reason, refID, actorID *uuid.UUID) (int, error)
	Progress(ctx context.Context, userID uuid.UUID, quest rewards.Quest) (int, error)
}

type limiter interface {
	Allow(ctx context.Context, key string) error
}

type Module struct {
	tx            database.Transactor
	posts         *postRepository
	comments      *commentRepository
	likes         *likeRepository
	keys          *requestKeyRepository
	media         mediaService
	rewards       rewardService
	push          notifier
	jobs          *jobs.Runner
	postBursts    limiter
	postsHourly   limiter
	commentBursts limiter
	commentHourly limiter
}

func New(pool *pgxpool.Pool, mediaModule mediaService, rewardsModule rewardService, pushModule notifier, runner *jobs.Runner) (Module, error) {
	db := database.New(pool)
	m := Module{
		tx:            db,
		posts:         newPostRepository(db),
		comments:      newCommentRepository(db),
		likes:         newLikeRepository(db),
		keys:          newRequestKeyRepository(db),
		media:         mediaModule,
		rewards:       rewardsModule,
		push:          pushModule,
		jobs:          runner,
		postBursts:    ratelimit.New(pool, "feed-post-burst", postBurstLimit, postBurstWindow),
		postsHourly:   ratelimit.New(pool, "feed-post", postLimit, postWindow),
		commentBursts: ratelimit.New(pool, "feed-comment-burst", commentBurstLimit, commentBurstWindow),
		commentHourly: ratelimit.New(pool, "feed-comment", commentLimit, commentWindow),
	}

	if err := jobs.Register(runner, m.pruneKeys, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("feed: %w", err)
	}
	if err := jobs.Schedule(runner, "feed-prune-request-keys", PruneKeysArgs{}, 24*time.Hour); err != nil {
		return Module{}, fmt.Errorf("feed: %w", err)
	}
	if err := jobs.Register(runner, m.pruneWeeklyLikes, jobs.Options{Timeout: time.Minute, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("feed: %w", err)
	}
	if err := jobs.Schedule(runner, "feed-prune-weekly-likes", PruneWeeklyLikesArgs{}, 24*time.Hour); err != nil {
		return Module{}, fmt.Errorf("feed: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	posts := &postHandler{feed: m}
	comments := &commentHandler{feed: m}
	likes := &likeHandler{feed: m}

	huma.Register(api, createPostOperation, posts.createPost)
	huma.Register(api, listPostsOperation, posts.listPosts)
	huma.Register(api, listSavedPostsOperation, posts.listSavedPosts)
	huma.Register(api, listLikedPostsOperation, posts.listLikedPosts)
	huma.Register(api, featuredPostsOperation, posts.featuredPosts)
	huma.Register(api, adjacentPostsOperation, posts.adjacentPosts)
	huma.Register(api, getPostOperation, posts.getPost)
	huma.Register(api, updatePostOperation, posts.updatePost)
	huma.Register(api, deletePostOperation, posts.deletePost)
	huma.Register(api, likePostOperation, likes.likePost)
	huma.Register(api, unlikePostOperation, likes.unlikePost)
	huma.Register(api, savePostOperation, posts.savePost)
	huma.Register(api, unsavePostOperation, posts.unsavePost)
	huma.Register(api, createCommentOperation, comments.createComment)
	huma.Register(api, listCommentsOperation, comments.listComments)
	huma.Register(api, listRepliesOperation, comments.listReplies)
	huma.Register(api, updateCommentOperation, comments.updateComment)
	huma.Register(api, deleteCommentOperation, comments.deleteComment)
	huma.Register(api, likeCommentOperation, likes.likeComment)
	huma.Register(api, unlikeCommentOperation, likes.unlikeComment)
}
