package connections

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/push"
	"github.com/google/uuid"
)

func TestDiscoverCards(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)

	if cards := e.discover(t, a, "mode=friends"); len(cards) != 0 {
		t.Fatalf("b is not open to friends yet, cards = %+v", cards)
	}
	e.openTo(t, b, ModeFriends, ModeStudyBuddy)
	if cards := e.discover(t, a, "mode=studyBuddy"); len(cards) != 0 {
		t.Fatalf("a is not open to studyBuddy, cards = %+v", cards)
	}

	cards := e.discover(t, a, "mode=friends")
	if len(cards) != 1 {
		t.Fatalf("cards = %+v, want b", cards)
	}
	card := cards[0]
	if card.CandidateID == b.id || card.Age == nil || card.UniversityID != "umcs" ||
		len(card.SharedInterests) != 1 || card.SharedInterests[0] != e.tag {
		t.Errorf("card = %+v", card)
	}
	if card.Student.ID != b.id || card.Student.FirstName == nil || *card.Student.FirstName != "Jan" || card.Photos == nil {
		t.Errorf("card does not show who the student is: %+v", card)
	}
	if again := e.discover(t, a, "mode=friends"); len(again) != 1 || again[0].CandidateID != card.CandidateID {
		t.Errorf("candidateId changed between views: %+v", again)
	}
}

func TestDiscoverCountsLikesLeft(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)

	type deck struct {
		Items          []Card
		LikesRemaining int
		LikesResetAt   time.Time
	}
	before := decode[deck](t, e.api.Get("/connections/discover?mode=friends", a.bearer), http.StatusOK)
	if before.LikesRemaining != likeLimit || !before.LikesResetAt.After(time.Now()) {
		t.Fatalf("before a like: %+v", before)
	}
	decode[ActionResult](t, e.act(a, before.Items[0].CandidateID, ModeFriends, "like"), http.StatusOK)
	after := decode[deck](t, e.api.Get("/connections/discover?mode=friends", a.bearer), http.StatusOK)
	if after.LikesRemaining != likeLimit-1 || !after.LikesResetAt.Equal(before.LikesResetAt) {
		t.Errorf("after a like: %+v, before: %+v", after, before)
	}
}

func TestDiscoverDatingOnlyAdults(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeDating)

	_, err := e.pool.Exec(context.Background(),
		"INSERT INTO connection_profiles (user_id, open_to) VALUES ($1, ARRAY['dating'])", b.id)
	if err != nil {
		t.Fatal(err)
	}
	if cards := e.discover(t, a, "mode=dating"); len(cards) != 0 {
		t.Fatalf("student without a birth date shown in dating: %+v", cards)
	}

	e.openTo(t, b, ModeDating)
	if cards := e.discover(t, a, "mode=dating"); len(cards) != 1 {
		t.Fatalf("adult not shown in dating: %+v", cards)
	}
}

func TestDiscoverFacultyFilterHonoursPrivacy(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeStudyBuddy)
	e.openTo(t, b, ModeStudyBuddy)

	faculty := "Faculty " + uuid.NewString()
	_, err := e.pool.Exec(context.Background(), `
		INSERT INTO student_programmes (user_id, faculty_name, programme_name, is_primary)
		VALUES ($1, $2, 'Informatyka', true)`, b.id, faculty)
	if err != nil {
		t.Fatal(err)
	}
	query := "mode=studyBuddy&faculty=" + faculty
	if cards := e.discover(t, a, query); len(cards) != 1 {
		t.Fatalf("visible faculty not matched: %+v", cards)
	}

	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET privacy = privacy || '{"showFaculty": false}' WHERE id = $1`, b.id); err != nil {
		t.Fatal(err)
	}
	if cards := e.discover(t, a, query); len(cards) != 0 {
		t.Fatalf("hidden faculty matched the filter: %+v", cards)
	}
}

func TestPassHidesForThreeDaysFromLatestPass(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)

	card := e.discover(t, a, "mode=friends")[0]
	decode[ActionResult](t, e.act(a, card.CandidateID, ModeFriends, "pass"), http.StatusOK)
	if cards := e.discover(t, a, "mode=friends"); len(cards) != 0 {
		t.Fatalf("passed student shown again: %+v", cards)
	}

	agePass := func() {
		t.Helper()
		_, err := e.pool.Exec(context.Background(), `
			UPDATE connection_actions SET created_at = NOW() - INTERVAL '4 days'
			WHERE viewer_id = $1 AND target_id = $2`, a.id, b.id)
		if err != nil {
			t.Fatal(err)
		}
	}
	agePass()
	if cards := e.discover(t, a, "mode=friends"); len(cards) != 1 {
		t.Fatalf("student not shown 4 days after the pass: %+v", cards)
	}

	decode[ActionResult](t, e.act(a, card.CandidateID, ModeFriends, "pass"), http.StatusOK)
	if cards := e.discover(t, a, "mode=friends"); len(cards) != 0 {
		t.Fatalf("second pass did not hide the student again: %+v", cards)
	}
}

func TestUnansweredLikeComesBackAfterThreeDays(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)
	cardOfB := e.discover(t, a, "mode=friends")[0].CandidateID
	cardOfA := e.discover(t, b, "mode=friends")[0].CandidateID

	ageLike := func() {
		t.Helper()
		_, err := e.pool.Exec(context.Background(), `
			UPDATE connection_actions SET created_at = NOW() - INTERVAL '4 days'
			WHERE viewer_id = $1 AND target_id = $2`, a.id, b.id)
		if err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		decode[ActionResult](t, e.act(a, cardOfB, ModeFriends, "like"), http.StatusOK)
		if cards := e.discover(t, a, "mode=friends"); len(cards) != 0 {
			t.Fatalf("liked student shown again: %+v", cards)
		}
		ageLike()
		if cards := e.discover(t, a, "mode=friends"); len(cards) != 1 {
			t.Fatalf("student not shown 4 days after the like: %+v", cards)
		}
	}

	decode[ActionResult](t, e.act(a, cardOfB, ModeFriends, "pass"), http.StatusOK)
	if r := decode[ActionResult](t, e.act(b, cardOfA, ModeFriends, "like"), http.StatusOK); r.Matched {
		t.Fatal("matched with a student who passed after their old like")
	}
}

func TestMatch(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)

	cardOfB := e.discover(t, a, "mode=friends")[0]
	cardOfA := e.discover(t, b, "mode=friends")[0]

	first := decode[ActionResult](t, e.act(b, cardOfA.CandidateID, ModeFriends, "like"), http.StatusOK)
	if first.Matched || first.Connection != nil {
		t.Fatalf("one like matched: %+v", first)
	}
	second := decode[ActionResult](t, e.act(a, cardOfB.CandidateID, ModeFriends, "like"), http.StatusOK)
	if !second.Matched || second.Connection == nil || second.Connection.Profile.ID != b.id {
		t.Fatalf("match = %+v", second)
	}
	matches := 0
	for _, n := range e.push.notices() {
		if n.Event == push.EventMatch && n.ActorID == a.id && len(n.RecipientIDs) == 1 && n.RecipientIDs[0] == b.id {
			matches++
		}
	}
	if matches != 1 {
		t.Errorf("match pushes to b = %d, want 1", matches)
	}
	if n := e.chats.openedFor(b.id); n != 1 {
		t.Errorf("chats opened for the match = %d, want 1", n)
	}

	expectError(t, e.act(b, cardOfB.CandidateID, ModeFriends, "like"), http.StatusNotFound, "not_found")
	expectError(t, e.act(a, cardOfB.CandidateID, ModeFriends, "like"), http.StatusNotFound, "not_found")
	if cards := e.discover(t, a, "mode=friends"); len(cards) != 0 {
		t.Errorf("connected student shown in discovery: %+v", cards)
	}
}

func TestRemovedMatchDoesNotComeBack(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)
	cardOfB := e.discover(t, a, "mode=friends")[0].CandidateID
	cardOfA := e.discover(t, b, "mode=friends")[0].CandidateID
	decode[ActionResult](t, e.act(a, cardOfB, ModeFriends, "like"), http.StatusOK)
	decode[ActionResult](t, e.act(b, cardOfA, ModeFriends, "like"), http.StatusOK)

	for _, query := range []string{
		"DELETE FROM connections WHERE user_low = LEAST($1::uuid, $2::uuid) AND user_high = GREATEST($1::uuid, $2::uuid)",
		"UPDATE connection_actions SET created_at = NOW() - INTERVAL '4 days' WHERE viewer_id IN ($1, $2)",
	} {
		if _, err := e.pool.Exec(context.Background(), query, a.id, b.id); err != nil {
			t.Fatal(err)
		}
	}
	if cards := e.discover(t, a, "mode=friends"); len(cards) != 0 {
		t.Fatalf("removed match shown again: %+v", cards)
	}
}

func TestActChecksThePairAgain(t *testing.T) {
	e := newTestEnv(t)
	a := e.user(t)
	b := e.user(t)
	e.openTo(t, a, ModeFriends)
	e.openTo(t, b, ModeFriends)

	cardOfA := e.discover(t, b, "mode=friends")[0]
	cardOfB := e.discover(t, a, "mode=friends")[0]
	decode[ActionResult](t, e.act(a, cardOfB.CandidateID, ModeFriends, "like"), http.StatusOK)

	if rec := e.api.Put(e.blockPath(b), a.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("block: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, e.act(b, cardOfA.CandidateID, ModeFriends, "like"), http.StatusNotFound, "not_found")

	if rec := e.api.Delete(e.blockPath(b), a.bearer); rec.Code != http.StatusNoContent {
		t.Fatalf("unblock: %d %s", rec.Code, rec.Body.String())
	}
	e.openTo(t, a, ModeStudyBuddy)
	expectError(t, e.act(b, cardOfA.CandidateID, ModeFriends, "like"), http.StatusNotFound, "not_found")

	var connections int
	err := e.pool.QueryRow(context.Background(),
		"SELECT count(*) FROM connections WHERE user_low = LEAST($1, $2)::uuid AND user_high = GREATEST($1, $2)::uuid", a.id, b.id).Scan(&connections)
	if err != nil {
		t.Fatal(err)
	}
	if connections != 0 {
		t.Errorf("connections = %d, want 0", connections)
	}
}

func TestCrossingLikesAlwaysMatch(t *testing.T) {
	e := newTestEnv(t)
	for range 10 {
		a := e.user(t)
		b := e.user(t)
		e.openTo(t, a, ModeFriends)
		e.openTo(t, b, ModeFriends)
		cardOfB := e.discover(t, a, "mode=friends")[0]
		cardOfA := e.discover(t, b, "mode=friends")[0]

		codes := make(chan int, 2)
		var wg sync.WaitGroup
		wg.Go(func() { codes <- e.act(a, cardOfB.CandidateID, ModeFriends, "like").Code })
		wg.Go(func() { codes <- e.act(b, cardOfA.CandidateID, ModeFriends, "like").Code })
		wg.Wait()
		close(codes)
		for code := range codes {
			if code != 200 {
				t.Fatalf("like status = %d", code)
			}
		}

		var connections int
		err := e.pool.QueryRow(context.Background(),
			"SELECT count(*) FROM connections WHERE user_low = LEAST($1, $2)::uuid AND user_high = GREATEST($1, $2)::uuid", a.id, b.id).Scan(&connections)
		if err != nil {
			t.Fatal(err)
		}
		if connections != 1 {
			t.Fatalf("connections after crossing likes = %d, want 1", connections)
		}
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM users WHERE id = ANY($1)", []uuid.UUID{a.id, b.id})
	}
}

func TestDiscoverTranslatesBio(t *testing.T) {
	cases := []struct {
		name     string
		language string
		want     string
	}{
		{"a polish viewer reads the polish translation", "pl", "[pl] Bio"},
		{"a belarusian viewer reads the russian translation", "be", "[ru] Bio"},
		{"a ukrainian viewer reads the bio as written", "uk", "Bio"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			ctx := context.Background()
			a := e.user(t)
			b := e.user(t)
			e.openTo(t, a, ModeFriends)
			e.openTo(t, b, ModeFriends)
			if _, err := e.pool.Exec(ctx, `
				INSERT INTO profile_bio_translations (user_id, language, bio)
				VALUES ($1, 'pl', '[pl] Bio'), ($1, 'ru', '[ru] Bio')`, b.id); err != nil {
				t.Fatal(err)
			}
			if _, err := e.pool.Exec(ctx, "UPDATE users SET language = $2 WHERE id = $1", a.id, tc.language); err != nil {
				t.Fatal(err)
			}

			cards := e.discover(t, a, "mode=friends")
			if len(cards) != 1 || cards[0].Bio == nil || *cards[0].Bio != tc.want {
				t.Errorf("cards = %+v, want bio %q", cards, tc.want)
			}
		})
	}
}
