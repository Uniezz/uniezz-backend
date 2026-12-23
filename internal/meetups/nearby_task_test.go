package meetups

import (
	"context"
	"slices"
	"testing"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func (f *fakePush) nearbyCount(userID uuid.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, args := range f.sent {
		if args.Event == push.EventMeetupsNearby && slices.Contains(args.RecipientIDs, userID) {
			n += args.Count
		}
	}
	return n
}

func TestNewMeetupPushes(t *testing.T) {
	e := newTestEnv(t)
	author, follower, match := e.adult(t), e.adult(t), e.adult(t)
	stranger, asked, blocked, elsewhere := e.adult(t), e.adult(t), e.adult(t), e.adult(t)
	minor, unverified := e.student(t, nil), e.adult(t)
	for _, s := range []student{follower, minor, unverified} {
		e.exec(t, "INSERT INTO profile_follows (follower_id, followed_id) VALUES ($1, $2)", s.id, author.id)
	}
	low, high := author.id, match.id
	if low.String() > high.String() {
		low, high = high, low
	}
	e.exec(t, "INSERT INTO connections (user_low, user_high, mode) VALUES ($1, $2, 'friends')", low, high)
	e.exec(t, "UPDATE users SET verified_at = NULL, verified_by = NULL WHERE id = $1", unverified.id)
	e.block(t, blocked.id, author.id)
	city := "t-" + uuid.NewString()[:8]
	e.exec(t, "INSERT INTO universities (id, name, auth_type, position, city) VALUES ($1, 'Uczelnia Testowa', 'OTP', 1000, $2)", city, city)
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), "DELETE FROM universities WHERE id = $1", city) })
	e.exec(t, "UPDATE users SET university_id = $1 WHERE id = $2", city, elsewhere.id)

	lat, lng, _ := area()
	first, canceled, old := e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng)), e.createMeetup(t, author, meetupBody(lat, lng))
	e.ask(t, asked, first.ID)
	noContent(t, e.api.Delete("/meetups/"+canceled.ID.String(), author.bearer))
	e.exec(t, "UPDATE meetups SET created_at = NOW() - INTERVAL '25 hours' WHERE id = $1", old.ID)

	got := e.push.recipients(first.ID, push.EventMeetupNew)
	if len(got) != 2 || !slices.Contains(got, follower.id) || !slices.Contains(got, match.id) {
		t.Errorf("the new meetup went to %v, want the follower and the match", got)
	}

	if err := e.module.sendNearby(t.Context()); err != nil {
		t.Fatalf("send nearby: %v", err)
	}
	// other tests of this package leave no meetups behind, and none runs in parallel with this one
	for name, c := range map[string]struct {
		s    student
		want int
	}{
		"a stranger in the city": {stranger, 1},
		"the author":             {author, 0},
		"a follower":             {follower, 0},
		"a match":                {match, 0},
		"one who asked to join":  {asked, 0},
		"one who blocked them":   {blocked, 0},
		"one in another city":    {elsewhere, 0},
		"one without an age":     {minor, 0},
		"an unverified account":  {unverified, 0},
	} {
		if got := e.push.nearbyCount(c.s.id); got != c.want {
			t.Errorf("%s was told of %d meetups, want %d", name, got, c.want)
		}
	}
}
