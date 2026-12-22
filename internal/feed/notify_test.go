package feed

import (
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
)

func TestActivityPushes(t *testing.T) {
	e := newTestEnv(t)

	t.Run("a comment notifies the post's author and a reply the comment's author", func(t *testing.T) {
		author, commenter, replier := e.user(t), e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		root := e.comment(t, commenter, post.ID, nil, "nice")
		reply := e.comment(t, replier, post.ID, &root.ID, "agree")

		comments := e.push.of(push.EventComment, author.id)
		if len(comments) != 2 || comments[0].ActorID != commenter.id || *comments[0].CommentID != root.ID || comments[0].Preview != "nice" || *comments[0].PostID != post.ID {
			t.Errorf("comment pushes = %+v", comments)
		}
		replies := e.push.of(push.EventReply, commenter.id)
		if len(replies) != 1 || replies[0].ActorID != replier.id || *replies[0].CommentID != reply.ID {
			t.Errorf("reply pushes = %+v", replies)
		}
	})

	t.Run("the post's author answering in their own post gets nothing, and the answered student one reply push", func(t *testing.T) {
		author, commenter := e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		root := e.comment(t, commenter, post.ID, nil, "question")
		e.comment(t, author, post.ID, &root.ID, "answer")

		if got := e.push.of(push.EventComment, author.id); len(got) != 1 {
			t.Errorf("author pushes = %+v, want only the question", got)
		}
		if got := e.push.of(push.EventReply, commenter.id); len(got) != 1 {
			t.Errorf("reply pushes = %+v", got)
		}
		if got := e.push.of(push.EventComment, commenter.id); len(got) != 0 {
			t.Errorf("commenter got comment pushes %+v", got)
		}
	})

	t.Run("likes notify the author with the number of other likes, liking again or one's own post does not", func(t *testing.T) {
		author, first, second := e.user(t), e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		path := "/feed/posts/" + post.ID.String() + "/like"
		decode[LikeState](t, e.api.Put(path, first.bearer), 200)
		decode[LikeState](t, e.api.Put(path, first.bearer), 200)
		decode[LikeState](t, e.api.Put(path, second.bearer), 200)
		decode[LikeState](t, e.api.Put(path, author.bearer), 200)

		got := e.push.of(push.EventPostLike, author.id)
		if len(got) != 2 || got[0].ActorID != first.id || got[0].Others != 0 || got[1].ActorID != second.id || got[1].Others != 1 {
			t.Errorf("like pushes = %+v", got)
		}
	})

	t.Run("a comment like notifies the comment's author", func(t *testing.T) {
		author, commenter, liker := e.user(t), e.user(t), e.user(t)
		post := e.createPost(t, author, nil)
		c := e.comment(t, commenter, post.ID, nil, "like me")
		decode[LikeState](t, e.api.Put("/feed/comments/"+c.ID.String()+"/like", liker.bearer), 200)

		got := e.push.of(push.EventCommentLike, commenter.id)
		if len(got) != 1 || got[0].ActorID != liker.id || *got[0].CommentID != c.ID || *got[0].PostID != post.ID {
			t.Errorf("comment like pushes = %+v", got)
		}
	})
}

func TestPostMilestonePush(t *testing.T) {
	e := newTestEnv(t)
	author := e.user(t)
	post := e.createPost(t, author, nil)
	path := "/feed/posts/" + post.ID.String() + "/like"
	for range 10 {
		decode[LikeState](t, e.api.Put(path, e.user(t).bearer), 200)
	}
	got := e.push.of(push.EventPostMilestone, author.id)
	if len(got) != 1 || got[0].Count != 10 || *got[0].PostID != post.ID {
		t.Errorf("milestone pushes = %+v, want one at 10 likes", got)
	}
}
