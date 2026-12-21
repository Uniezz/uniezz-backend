package feed

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/media"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

const (
	allUniversities = "all"
	typeEvent       = "event"
	maxPostMedia    = 10
)

type postInput struct {
	Type       string      `json:"type"`
	University string      `json:"university"`
	Title      string      `json:"title"`
	Content    string      `json:"content"`
	Tags       []string    `json:"tags"`
	EventDate  *time.Time  `json:"eventDate"`
	MediaIDs   []uuid.UUID `json:"mediaIds"`
	Frame      *PostFrame  `json:"frame,omitempty"`
}

func (in postInput) clean() (postInput, error) {
	var err error
	if in.Title, err = cleanText(in.Title, false, minTitleLength, maxTitleLength); err != nil {
		return postInput{}, err
	}
	if in.Content, err = cleanText(in.Content, true, minContentLength, maxContentLength); err != nil {
		return postInput{}, err
	}
	if in.Tags, err = cleanTags(in.Tags); err != nil {
		return postInput{}, err
	}
	if (in.Type == typeEvent) != (in.EventDate != nil) {
		return postInput{}, ErrInvalidInput
	}
	if in.EventDate != nil {
		utc := in.EventDate.UTC()
		in.EventDate = &utc
	}
	if len(in.MediaIDs) > maxPostMedia || hasDuplicates(in.MediaIDs) {
		return postInput{}, ErrInvalidInput
	}
	if in.MediaIDs == nil {
		in.MediaIDs = []uuid.UUID{}
	}
	return in, nil
}

func (in postInput) allowed() error {
	if err := allowedText("title", in.Title); err != nil {
		return err
	}
	if err := allowedText("content", in.Content); err != nil {
		return err
	}
	return allowedTags(in.Tags)
}

func sortedIDs(ids []uuid.UUID) []uuid.UUID {
	sorted := slices.Clone(ids)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return sorted
}

func hasDuplicates(ids []uuid.UUID) bool {
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}

func (m Module) createPost(ctx context.Context, userID uuid.UUID, in postInput, key string) (*Post, int, bool, error) {
	in, err := in.clean()
	if err != nil {
		return nil, 0, false, err
	}
	fp, err := fingerprint(in)
	if err != nil {
		return nil, 0, false, err
	}

	if key != "" {
		post, err := m.replayPost(ctx, userID, key, fp)
		if !errors.Is(err, ErrNotFound) {
			return post, 0, err == nil, err
		}
	}
	if err := in.allowed(); err != nil {
		return nil, 0, false, err
	}

	if err := m.checkUniversity(ctx, userID, in.University); err != nil {
		return nil, 0, false, err
	}
	if err := m.checkUploads(ctx, userID, in.MediaIDs); err != nil {
		return nil, 0, false, err
	}

	postID := uuid.New()
	earned := 0
	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.claimKey(ctx, userID, opCreatePost, key, fp, postID); err != nil {
			return err
		}
		if err := allow(ctx, userID, m.postBursts, m.postsHourly); err != nil {
			return err
		}
		var frameHue *int
		if in.Frame != nil {
			frameHue = &in.Frame.Hue
		}
		err := m.posts.insert(ctx, newPost{
			ID: postID, AuthorID: userID, UniversityID: in.University, Type: in.Type,
			Title: in.Title, Content: in.Content, EventDate: in.EventDate, Tags: in.Tags, FrameHue: frameHue,
		})
		if err != nil {
			return err
		}
		for _, id := range sortedIDs(in.MediaIDs) {
			if err := m.media.MarkReady(ctx, id, userID, media.KindFeed); err != nil {
				return mediaError(err)
			}
		}
		for i, id := range in.MediaIDs {
			if err := m.posts.attachMedia(ctx, postID, i, id); err != nil {
				return err
			}
		}
		if err := m.jobs.Enqueue(ctx, TranslatePostArgs{PostID: postID}); err != nil {
			return err
		}
		if in.Frame != nil {
			if err := m.rewards.Spend(ctx, userID, rewards.SpendPostFrame, &postID, in.Frame.Price); err != nil {
				return frameError(err)
			}
		}
		earned, err = m.rewards.Progress(ctx, userID, rewards.QuestPost)
		return err
	})
	if errors.Is(err, errKeyTaken) {
		post, err := m.replayPost(ctx, userID, key, fp)
		return post, 0, err == nil, err
	}
	if err != nil {
		return nil, 0, false, err
	}

	post, err := m.post(ctx, userID, postID)
	return post, earned, false, err
}

func (m Module) replayPost(ctx context.Context, userID uuid.UUID, key string, fp []byte) (*Post, error) {
	postID, err := m.replayed(ctx, userID, opCreatePost, key, fp)
	if err != nil {
		return nil, err
	}
	post, err := m.post(ctx, userID, postID)
	return post, resourceGone(err)
}

func (m Module) checkUniversity(ctx context.Context, userID uuid.UUID, university string) error {
	if university == allUniversities {
		return nil
	}
	own, err := m.posts.authorUniversity(ctx, userID)
	if err != nil {
		return err
	}
	if university != own {
		return ErrInvalidUniversity
	}
	return nil
}

func (m Module) checkUploads(ctx context.Context, userID uuid.UUID, ids []uuid.UUID) error {
	g, ctx := errgroup.WithContext(ctx)
	for _, id := range ids {
		g.Go(func() error {
			return mediaError(m.media.CheckUpload(ctx, id, userID, media.KindFeed))
		})
	}
	return g.Wait()
}

func frameError(err error) error {
	if errors.Is(err, rewards.ErrNotEnoughCoins) {
		return ErrNotEnoughCoins
	}
	if errors.Is(err, rewards.ErrPriceChanged) {
		return ErrPriceChanged
	}
	return err
}

func mediaError(err error) error {
	if errors.Is(err, media.ErrNotFound) || errors.Is(err, media.ErrUploadMismatch) {
		return errors.Join(ErrInvalidMedia, err)
	}
	return err
}

func (m Module) post(ctx context.Context, viewerID, postID uuid.UUID) (*Post, error) {
	lang, err := m.readingLanguage(ctx, viewerID)
	if err != nil {
		return nil, err
	}
	row, err := m.posts.get(ctx, viewerID, lang, postID)
	if err != nil {
		return nil, err
	}
	posts, err := m.toPosts(ctx, []postRow{*row})
	if err != nil {
		return nil, err
	}
	return &posts[0], nil
}

type postQuery struct {
	Search       string
	ViewerID     uuid.UUID
	AuthorID     string
	University   string
	Type         string
	From         *time.Time
	To           *time.Time
	Cursor       string
	BeforeCursor string
	Limit        int
}

func (q postQuery) filter() (postFilter, error) {
	if q.From != nil && q.To != nil && !q.From.Before(*q.To) {
		return postFilter{}, ErrInvalidInput
	}
	words, err := text.SearchWords(q.Search)
	if err != nil {
		return postFilter{}, ErrInvalidInput
	}
	return postFilter{ViewerID: q.ViewerID, Words: words, AuthorID: q.AuthorID, UniversityID: q.University, Type: q.Type, From: q.From, To: q.To}, nil
}

func (m Module) listPosts(ctx context.Context, q postQuery) ([]Post, *string, *string, error) {
	filter, err := q.filter()
	if err != nil {
		return nil, nil, nil, err
	}
	if q.Cursor != "" && q.BeforeCursor != "" {
		return nil, nil, nil, ErrInvalidInput
	}
	filter.Limit = q.Limit + 1
	if q.Cursor != "" {
		var after pageCursor
		if err := httpapi.DecodeCursor(q.Cursor, &after); err != nil {
			return nil, nil, nil, err
		}
		filter.After = &after
	}
	if q.BeforeCursor != "" {
		var before pageCursor
		if err := httpapi.DecodeCursor(q.BeforeCursor, &before); err != nil {
			return nil, nil, nil, err
		}
		filter.Before = &before
	}

	if filter.Language, err = m.readingLanguage(ctx, q.ViewerID); err != nil {
		return nil, nil, nil, err
	}
	rows, err := m.posts.list(ctx, filter)
	if err != nil {
		return nil, nil, nil, err
	}

	var next, previous *string
	if filter.Before != nil {
		hasMore := len(rows) > q.Limit
		if hasMore {
			rows = rows[:q.Limit]
			cursor, err := httpapi.EncodeCursor(pageCursor{CreatedAt: rows[len(rows)-1].CreatedAt, ID: rows[len(rows)-1].ID})
			if err != nil {
				return nil, nil, nil, err
			}
			previous = &cursor
		}
		for left, right := 0, len(rows)-1; left < right; left, right = left+1, right-1 {
			rows[left], rows[right] = rows[right], rows[left]
		}
		if len(rows) > 0 {
			cursor, err := httpapi.EncodeCursor(pageCursor{CreatedAt: rows[len(rows)-1].CreatedAt, ID: rows[len(rows)-1].ID})
			if err != nil {
				return nil, nil, nil, err
			}
			next = &cursor
		}
	} else {
		rows, next, err = httpapi.Page(rows, q.Limit, func(last postRow) any {
			return pageCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		})
		if err != nil {
			return nil, nil, nil, err
		}
		if q.Cursor != "" && len(rows) > 0 {
			cursor, err := httpapi.EncodeCursor(pageCursor{CreatedAt: rows[0].CreatedAt, ID: rows[0].ID})
			if err != nil {
				return nil, nil, nil, err
			}
			previous = &cursor
		}
	}

	posts, err := m.toPosts(ctx, rows)
	if err != nil {
		return nil, nil, nil, err
	}
	return posts, next, previous, nil
}

func (m Module) listSavedPosts(ctx context.Context, viewerID uuid.UUID, cursor string, limit int) ([]Post, *string, error) {
	return m.listByActivity(ctx, "feed_post_saves", viewerID, cursor, limit)
}

func (m Module) listLikedPosts(ctx context.Context, viewerID uuid.UUID, cursor string, limit int) ([]Post, *string, error) {
	return m.listByActivity(ctx, "feed_post_likes", viewerID, cursor, limit)
}

func (m Module) listByActivity(ctx context.Context, table string, viewerID uuid.UUID, cursor string, limit int) ([]Post, *string, error) {
	var after *pageCursor
	if cursor != "" {
		after = &pageCursor{}
		if err := httpapi.DecodeCursor(cursor, after); err != nil {
			return nil, nil, err
		}
	}
	lang, err := m.readingLanguage(ctx, viewerID)
	if err != nil {
		return nil, nil, err
	}
	rows, err := m.posts.listByActivity(ctx, table, viewerID, lang, after, limit+1)
	if err != nil {
		return nil, nil, err
	}
	rows, next, err := httpapi.Page(rows, limit, func(last postRow) any {
		return pageCursor{CreatedAt: last.ActivityAt, ID: last.ID}
	})
	if err != nil {
		return nil, nil, err
	}
	posts, err := m.toPosts(ctx, rows)
	if err != nil {
		return nil, nil, err
	}
	return posts, next, nil
}

func (m Module) setPostSave(ctx context.Context, userID, postID uuid.UUID, saved bool) error {
	return m.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := m.posts.lockKey(ctx, postID); err != nil {
			return err
		}
		if saved {
			if err := m.posts.visible(ctx, userID, postID); err != nil {
				return err
			}
			return m.posts.save(ctx, postID, userID)
		}
		return m.posts.unsave(ctx, postID, userID)
	})
}

func (m Module) toPosts(ctx context.Context, rows []postRow) ([]Post, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	refs, err := m.posts.mediaOf(ctx, ids)
	if err != nil {
		return nil, err
	}

	posts := make([]Post, 0, len(rows))
	for _, row := range rows {
		urls := make([]string, 0, len(refs[row.ID]))
		for _, ref := range refs[row.ID] {
			if url := m.media.URLOrNil(ctx, &ref); url != nil {
				urls = append(urls, *url)
			}
		}
		posts = append(posts, Post{
			ID:            row.ID,
			Type:          row.Type,
			University:    row.UniversityID,
			Title:         row.Title,
			Content:       row.Content,
			Tags:          text.NonNil(row.Tags),
			EventDate:     row.EventDate,
			MediaURLs:     urls,
			Author:        m.toAuthor(ctx, row.Author),
			LikesCount:    row.LikesCount,
			CommentsCount: row.CommentsCount,
			LikedByMe:     row.LikedByMe,
			SavedByMe:     row.SavedByMe,
			FrameHue:      row.FrameHue,
			CreatedAt:     row.CreatedAt,
			EditedAt:      row.EditedAt,
		})
	}
	return posts, nil
}

func (m Module) toAuthor(ctx context.Context, a authorRow) Author {
	return Author{
		ID:           a.ID,
		FirstName:    a.FirstName,
		LastName:     a.LastName,
		Username:     a.Username,
		UniversityID: a.UniversityID,
		AvatarURL:    m.media.URLOrNil(ctx, a.Avatar),
		Roles:        text.NonNil(a.Roles),
		RoleName:     a.RoleName,
		Style:        a.Style,
	}
}

type postEdit struct {
	Title     *string
	Content   *string
	EventDate *time.Time
	Tags      *[]string
}

func (e postEdit) clean() (postChange, error) {
	var c postChange
	if e.Title != nil {
		title, err := cleanText(*e.Title, false, minTitleLength, maxTitleLength)
		if err != nil {
			return postChange{}, err
		}
		if err := allowedText("title", title); err != nil {
			return postChange{}, err
		}
		c.Title = &title
	}
	if e.Content != nil {
		content, err := cleanText(*e.Content, true, minContentLength, maxContentLength)
		if err != nil {
			return postChange{}, err
		}
		if err := allowedText("content", content); err != nil {
			return postChange{}, err
		}
		c.Content = &content
	}
	if e.Tags != nil {
		tags, err := cleanTags(*e.Tags)
		if err != nil {
			return postChange{}, err
		}
		if err := allowedTags(tags); err != nil {
			return postChange{}, err
		}
		c.Tags = tags
	}
	if e.EventDate != nil {
		utc := e.EventDate.UTC()
		c.EventDate = &utc
	}
	return c, nil
}

func (m Module) updatePost(ctx context.Context, userID, postID uuid.UUID, edit postEdit) (*Post, error) {
	change, err := edit.clean()
	if err != nil {
		return nil, err
	}

	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		locked, err := m.posts.lock(ctx, postID, &userID, false)
		if err != nil {
			return err
		}
		if change.EventDate != nil && locked.Type != typeEvent {
			return ErrInvalidInput
		}
		if change.empty() {
			return nil
		}
		changed, err := m.translations.resetPost(ctx, postID, change.Title, change.Content)
		if err != nil {
			return err
		}
		if err := m.posts.update(ctx, postID, change); err != nil {
			return err
		}
		if !changed {
			return nil
		}
		return m.jobs.Enqueue(ctx, TranslatePostArgs{PostID: postID})
	})
	if err != nil {
		return nil, err
	}
	return m.post(ctx, userID, postID)
}

func (m Module) deletePost(ctx context.Context, userID, postID uuid.UUID) error {
	return m.removePost(ctx, postID, &userID)
}

func (m Module) removePost(ctx context.Context, postID uuid.UUID, authorID *uuid.UUID) error {
	var mediaIDs []uuid.UUID
	err := m.tx.WithTx(ctx, func(ctx context.Context) error {
		if _, err := m.posts.lock(ctx, postID, authorID, true); err != nil {
			return err
		}
		ids, err := m.posts.mediaIDs(ctx, postID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			err := m.media.MarkDeleting(ctx, id)
			if errors.Is(err, media.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			mediaIDs = append(mediaIDs, id)
		}
		return m.posts.delete(ctx, postID)
	})
	if err != nil {
		return err
	}

	for _, id := range mediaIDs {
		if err := m.media.Delete(ctx, id); err != nil {
			slog.WarnContext(ctx, "delete post media, left for cleanup", slog.String("media_id", id.String()), slog.Any("error", err))
		}
	}
	return nil
}

func (m Module) featuredPosts(ctx context.Context, viewerID uuid.UUID) ([]FeaturedPost, error) {
	lang, err := m.readingLanguage(ctx, viewerID)
	if err != nil {
		return nil, err
	}
	rows, err := m.posts.featured(ctx, viewerID, lang, 5)
	if err != nil {
		return nil, err
	}
	cards := make([]FeaturedPost, 0, len(rows))
	for _, row := range rows {
		imageURL := m.media.URLOrNil(ctx, &row.Image)
		if imageURL == nil {
			continue
		}
		cards = append(cards, FeaturedPost{
			ID:         row.ID,
			Title:      row.Title,
			ImageURL:   *imageURL,
			University: row.UniversityID,
			EventDate:  row.EventDate,
		})
	}
	return cards, nil
}

func (m Module) adjacentPosts(ctx context.Context, postID uuid.UUID, q postQuery) (*PostNavigation, error) {
	filter, err := q.filter()
	if err != nil {
		return nil, err
	}
	return m.posts.adjacent(ctx, postID, filter)
}
