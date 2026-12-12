package auth

import (
	"context"
	"fmt"
	"strings"

	"github.com/Uniezz/uniezz-backend/internal/usos"
	"github.com/google/uuid"
)

type Platform string

const (
	PlatformWeb    Platform = "web"
	PlatformMobile Platform = "mobile"
)

var _ usosClient = (*usos.Client)(nil) // compile-time check that the real USOS client satisfies the interface usosLogin needs

type usosClient interface {
	Begin(ctx context.Context) (usos.RequestToken, string, error)
	Finish(ctx context.Context, rt usos.RequestToken, verifier string) (usos.User, error)
}

type usosState struct {
	RequestToken usos.RequestToken
	UniversityID UniversityID
	Platform     Platform
	ReferralCode string
	LinkUserID   *uuid.UUID
}

var _ usosStateStore = (*usosStateRepository)(nil)

type usosStateStore interface {
	save(ctx context.Context, s usosState) error
	take(ctx context.Context, requestToken string) (usosState, error)
}

type usosLogin struct {
	clients      map[UniversityID]usosClient
	states       usosStateStore
	universities universityLookup
}

func newUsosLogin(clients map[UniversityID]usosClient, states usosStateStore, universities universityLookup) *usosLogin {
	return &usosLogin{
		clients:      clients,
		states:       states,
		universities: universities,
	}
}

func (l *usosLogin) start(ctx context.Context, universityID UniversityID, platform Platform, referralCode string) (authorizeURL string, err error) {
	referralCode = strings.ToUpper(strings.TrimSpace(referralCode))
	if referralCode != "" && !validInviteCode(referralCode) {
		return "", ErrInvalidReferralCode
	}
	return l.begin(ctx, usosState{UniversityID: universityID, Platform: platform, ReferralCode: referralCode})
}

// startLink starts a USOS login that verifies the logged-in student's account instead of logging in.
func (l *usosLogin) startLink(ctx context.Context, universityID UniversityID, platform Platform, userID uuid.UUID) (string, error) {
	return l.begin(ctx, usosState{UniversityID: universityID, Platform: platform, LinkUserID: &userID})
}

func (l *usosLogin) begin(ctx context.Context, state usosState) (string, error) {
	un, err := requireUniversity(ctx, l.universities, state.UniversityID, AuthTypeUSOS)
	if err != nil {
		return "", err
	}

	client, ok := l.clients[un.ID]
	if !ok {
		return "", fmt.Errorf("%w: no USOS client for university %q", ErrUpstream, un.ID)
	}

	rt, authorizeURL, err := client.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: begin USOS login for %q: %w", ErrUpstream, un.ID, err)
	}

	state.RequestToken = rt
	state.UniversityID = un.ID
	err = l.states.save(ctx, state)
	if err != nil {
		return "", fmt.Errorf("save USOS state for %q: %w", un.ID, err)
	}

	return authorizeURL, nil
}

func (l *usosLogin) finish(ctx context.Context, requestToken, verifier string) (Identity, usosState, error) {
	us, err := l.states.take(ctx, requestToken)
	if err != nil {
		return Identity{}, usosState{}, err
	}

	client, ok := l.clients[us.UniversityID]
	if !ok {
		return Identity{}, us, fmt.Errorf("%w: no USOS client for university %q", ErrUpstream, us.UniversityID)
	}

	user, err := client.Finish(ctx, us.RequestToken, verifier)
	if err != nil {
		return Identity{}, us, fmt.Errorf("%w: finish USOS login for %q: %w", ErrUpstream, us.UniversityID, err)
	}

	if user.StudentStatus == nil {
		return Identity{}, us, fmt.Errorf("%w: we don't have access to the student_status field for usos user %q", ErrUpstream, user.ID)
	}

	if *user.StudentStatus != usos.StatusActiveStudent {
		return Identity{}, us, fmt.Errorf("%w: student_status=%d", ErrNotStudent, *user.StudentStatus)
	}

	var email string
	if user.Email != nil {
		email = *user.Email
	}

	return Identity{
		UniversityID: us.UniversityID,
		UsosUserID:   user.ID,
		Email:        email,
		FirstName:    user.FirstName,
		LastName:     user.LastName,
		Profile:      initialProfileFromUSOS(user),
		ReferralCode: us.ReferralCode,
	}, us, nil
}
