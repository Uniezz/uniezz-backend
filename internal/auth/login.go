package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/google/uuid"
)

const defaultSessionTTL = 30 * 24 * time.Hour

type logins struct {
	tx           database.Transactor
	users        *UserRepository
	sessions     *SessionRepository
	loginCodes   *loginCodeRepository
	universities universityLookup
	sessionTTL   time.Duration
	profiles     ProfileInitializer
	referrals    ReferralRewarder
}

type ProfileInitializer interface {
	InitProfile(ctx context.Context, userID uuid.UUID, initial InitialProfile) (afterCommit func(), err error)
}

// ReferralRewarder pays the inviter and the student they invited, and returns the coins paid to the
// student and a function to call after commit.
type ReferralRewarder interface {
	RewardReferral(ctx context.Context, userID, inviterID uuid.UUID) (earned int, afterCommit func(), err error)
}

func newLogins(tx database.Transactor, users *UserRepository, sessions *SessionRepository, loginCodes *loginCodeRepository, universities universityLookup, sessionTTL time.Duration) *logins {
	return &logins{
		tx:           tx,
		users:        users,
		sessions:     sessions,
		loginCodes:   loginCodes,
		universities: universities,
		sessionTTL:   sessionTTL,
	}
}

func (l *logins) issueLoginCode(ctx context.Context, userID uuid.UUID) (string, error) {
	code := GenerateSessionToken()
	hash := code.Hash()

	if err := l.loginCodes.create(ctx, userID, hash[:]); err != nil {
		return "", err
	}
	return code.String(), nil
}

func (l *logins) exchange(ctx context.Context, code string) (IssuedSession, error) {
	hash, err := HashTokenString(code)
	if err != nil {
		return IssuedSession{}, fmt.Errorf("%w: %w", ErrInvalidCode, err)
	}

	userID, err := l.loginCodes.consume(ctx, hash[:])
	if err != nil {
		return IssuedSession{}, err
	}
	return l.issueSession(ctx, userID)
}

var _ universityLookup = (*universityRepository)(nil)

type universityLookup interface {
	get(ctx context.Context, id UniversityID) (universityRow, error)
}

func lookupUniversity(ctx context.Context, universities universityLookup, id UniversityID) (universityRow, error) {
	u, err := universities.get(ctx, id)
	if errors.Is(err, ErrUniversityNotFound) {
		return universityRow{}, fmt.Errorf("%w: %q", ErrUnknownUniversity, id)
	}
	return u, err
}

func requireUniversity(ctx context.Context, universities universityLookup, id UniversityID, method AuthType) (universityRow, error) {
	u, err := lookupUniversity(ctx, universities, id)
	if err != nil {
		return universityRow{}, err
	}
	if u.AuthType != method {
		return universityRow{}, fmt.Errorf("%w: %s uses %s", ErrWrongAuthMethod, u.ID, u.AuthType)
	}
	return u, nil
}

func (l *logins) signIn(ctx context.Context, id Identity) (*User, error) {
	id = id.normalized()
	if err := id.validateReferral(); err != nil {
		return nil, err
	}
	u, err := lookupUniversity(ctx, l.universities, id.UniversityID)
	if errors.Is(err, ErrUnknownUniversity) {
		return nil, fmt.Errorf("%w: %w", ErrInvalidIdentity, err)
	}
	if err != nil {
		return nil, err
	}
	if err := id.validate(u); err != nil {
		return nil, err
	}
	var user *User
	var afterCommit func()
	err = l.tx.WithTx(ctx, func(ctx context.Context) error {
		u, created, err := l.users.upsert(ctx, id)
		if err != nil {
			return err
		}
		user = u
		if !created {
			return nil
		}
		if id.ReferralCode != "" {
			inviterID, err := l.users.inviter(ctx, id.ReferralCode, u.ID)
			if err != nil {
				return err
			}
			if _, err := l.users.setInviter(ctx, u.ID, inviterID, inviteRedeemWindow); err != nil {
				return err
			}
			id.Profile.InviterID = &inviterID
		}
		if l.profiles == nil {
			return nil
		}
		afterCommit, err = l.profiles.InitProfile(ctx, u.ID, id.Profile)
		return err
	})
	if err != nil {
		return nil, err
	}

	if afterCommit != nil {
		afterCommit()
	}
	return user, nil
}

type IssuedSession struct {
	Token     string    `json:"token" doc:"token to be used in Authorization header for subsequent requests"`
	ExpiresAt time.Time `json:"expiresAt" doc:"timestamp when the session expires"`
}

func (l *logins) issueSession(ctx context.Context, userID uuid.UUID) (IssuedSession, error) {
	token := GenerateSessionToken()
	hash := token.Hash()

	s, err := l.sessions.CreateSession(ctx, userID, hash[:], time.Now().Add(l.sessionTTL))
	if err != nil {
		return IssuedSession{}, err
	}

	return IssuedSession{Token: token.String(), ExpiresAt: s.ExpiresAt}, nil
}
