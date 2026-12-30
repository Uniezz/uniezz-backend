package profile

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/Uniezz/uniezz-backend/internal/text"
	"github.com/google/uuid"
)

const usernameCooldown = 30 * 24 * time.Hour

func (m Module) profile(ctx context.Context, userID uuid.UUID, roles []auth.Role, permissions []auth.Permission) (*Profile, error) {
	p, err := m.profiles.get(ctx, userID)
	if err != nil {
		return nil, err
	}
	connectionPreferences, err := m.profiles.getConnectionPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	programmes, err := m.programmes.list(ctx, userID)
	if err != nil {
		return nil, err
	}
	coins, err := m.rewards.Balance(ctx, userID)
	if err != nil {
		return nil, err
	}
	followersCount, followingCount, err := m.follows.counts(ctx, userID, userID)
	if err != nil {
		return nil, err
	}

	var birthDate *string
	if connectionPreferences.BirthDate != nil {
		value := connectionPreferences.BirthDate.Format(time.DateOnly)
		birthDate = &value
	}

	openTo := connectionPreferences.OpenTo

	out := &Profile{
		ID:               p.ID,
		Email:            p.Email,
		FirstName:        p.FirstName,
		LastName:         p.LastName,
		Username:         p.Username,
		Gender:           p.Gender,
		BirthDate:        birthDate,
		OpenTo:           openTo,
		Intent:           connectionPreferences.Intent,
		Language:         p.Language,
		TranslateContent: p.TranslateContent,
		UniversityID:     p.UniversityID,
		Programmes:       make([]Programme, 0, len(programmes)),
		AvatarURL:        m.media.URLOrNil(ctx, p.Avatar),
		BannerURL:        m.media.URLOrNil(ctx, p.Banner),
		Bio:              p.Bio,
		SongURL:          p.SongURL,
		Interests:        text.NonNil(p.Interests),
		Privacy:          p.Privacy.withDefaults(),
		Coins:            coins,
		Roles:            text.NonNil(roles),
		RoleName:         p.RoleName,
		Style:            p.Style,
		Permissions:      text.NonNil(permissions),
		FollowersCount:   followersCount,
		FollowingCount:   followingCount,
		FollowedByMe:     false,
		OnboardedAt:      p.OnboardedAt,
		Verified:         p.Verified,
		CreatedAt:        p.CreatedAt,
	}
	for _, row := range programmes {
		out.Programmes = append(out.Programmes, toProgramme(row))
	}
	return out, nil
}

type Gender string

const (
	GenderMale   Gender = "male"
	GenderFemale Gender = "female"
)

type Language string

const (
	LanguageEnglish    Language = "en"
	LanguagePolish     Language = "pl"
	LanguageUkrainian  Language = "uk"
	LanguageRussian    Language = "ru"
	LanguageBelarusian Language = "be"
	LanguageGerman     Language = "de"
	LanguageSpanish    Language = "es"
)

type profileChange struct {
	FirstName        *string
	FirstNamePresent bool
	LastName         *string
	LastNamePresent  bool
	Username         *string
	Gender           *Gender
	BirthDate        *string
	BirthDatePresent bool
	OpenTo           *[]string
	Intent           *string
	Language         *Language
	TranslateContent *bool
	Bio              *string
	SongURL          *string
	Interests        *[]string
	Privacy          Privacy
	AvatarMediaID    *uuid.UUID
	BannerMediaID    *uuid.UUID
}

func (c profileChange) fields() (profileFields, error) {
	var f profileFields
	var err error
	f.FirstName = trimmedName(c.FirstName)
	f.SetFirstName = c.FirstNamePresent
	f.LastName = trimmedName(c.LastName)
	f.SetLastName = c.LastNamePresent
	if f.Username, err = cleanUsername(c.Username); err != nil {
		return profileFields{}, err
	}
	if f.Bio, f.SetBio, err = cleanBio(c.Bio); err != nil {
		return profileFields{}, err
	}
	if f.SongURL, f.SetSongURL, err = cleanSongURL(c.SongURL); err != nil {
		return profileFields{}, err
	}
	if f.Interests, err = cleanInterests(c.Interests); err != nil {
		return profileFields{}, err
	}
	for name := range c.Privacy {
		if _, ok := privacySettings[name]; !ok {
			return profileFields{}, ErrInvalidInput
		}
	}
	f.Language = c.Language
	f.TranslateContent = c.TranslateContent
	f.Privacy = c.Privacy
	return f, nil
}

func (m Module) updateProfile(ctx context.Context, userID uuid.UUID, change profileChange) (int, error) {
	fields, err := change.fields()
	if err != nil {
		return 0, err
	}
	if err := m.checkText(ctx, userID, change, fields); err != nil {
		return 0, err
	}

	var avatarID, bannerID *uuid.UUID
	var previousAvatar, previousBanner *uuid.UUID
	earned := 0

	avatarID, err = m.claimMedia(ctx, userID, avatarSlot, change.AvatarMediaID)
	if err != nil {
		return 0, err
	}
	bannerID, err = m.claimMedia(ctx, userID, bannerSlot, change.BannerMediaID)
	if err != nil {
		return 0, err
	}

	err = m.tx.WithTx(ctx, func(ctx context.Context) error {
		if fields.Username != nil {
			updated, err := m.profiles.updateUsername(ctx, userID, *fields.Username, usernameCooldown)
			if err != nil {
				return err
			}
			if !updated {
				return ErrUsernameChangeTooSoon
			}
		}
		if change.AvatarMediaID != nil {
			if err := m.profiles.checkAvatarPhotoLimit(ctx, userID); err != nil {
				return err
			}
		}

		if change.Gender != nil {
			if err := m.profiles.setGender(ctx, userID, *change.Gender); err != nil {
				return err
			}
		}
		bioChanged := false
		if fields.SetBio {
			if bioChanged, err = m.translations.resetBio(ctx, userID, fields.Bio); err != nil {
				return err
			}
		}
		if err := m.profiles.update(ctx, userID, fields); err != nil {
			return err
		}
		if bioChanged && fields.Bio != nil {
			if err := m.jobs.Enqueue(ctx, TranslateBioArgs{UserID: userID}); err != nil {
				return err
			}
		}
		if change.BirthDatePresent || change.OpenTo != nil || change.Intent != nil {
			connectionEarned, err := m.connections.UpdateConnectionPreferences(ctx, userID, ConnectionPreferencesChange{
				BirthDate:        change.BirthDate,
				BirthDatePresent: change.BirthDatePresent,
				OpenTo:           change.OpenTo,
				Intent:           change.Intent,
			})
			if err != nil {
				return err
			}
			earned += connectionEarned
		}

		if avatarID != nil {
			if previousAvatar, err = m.swapMedia(ctx, userID, avatarSlot, avatarID); err != nil {
				return err
			}
		}
		if bannerID != nil {
			if previousBanner, err = m.swapMedia(ctx, userID, bannerSlot, bannerID); err != nil {
				return err
			}
		}
		complete, err := m.profiles.isComplete(ctx, userID)
		if err != nil || !complete {
			return err
		}
		profileCompleteEarned, err := m.rewards.Grant(ctx, userID, rewards.ReasonProfileComplete, nil, nil)
		if err != nil {
			return err
		}
		earned += profileCompleteEarned
		return nil
	})
	if err != nil {
		return 0, err
	}

	m.deleteMedia(ctx, previousAvatar)
	m.deleteMedia(ctx, previousBanner)
	return earned, nil
}

func trimmedName(name *string) *string {
	if name == nil {
		return nil
	}
	trimmed := text.Plain(*name, false)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

var usernamePattern = regexp.MustCompile(`^[a-z0-9_.]{3,30}$`)

func cleanUsername(username *string) (*string, error) {
	if username == nil {
		return nil, nil
	}
	normalized := strings.ToLower(strings.TrimSpace(*username))
	if !usernamePattern.MatchString(normalized) || slices.Contains([]string{"admin", "uniezz", "moderator"}, normalized) {
		return nil, ErrInvalidInput
	}
	return &normalized, nil
}

func (m Module) checkText(ctx context.Context, userID uuid.UUID, change profileChange, f profileFields) error {
	current, err := m.profiles.get(ctx, userID)
	if err != nil {
		return err
	}
	if err := allowedName("firstName", f.FirstName, current.FirstName); err != nil {
		return err
	}
	if err := allowedName("lastName", f.LastName, current.LastName); err != nil {
		return err
	}
	if err := allowedChange("username", f.Username, current.Username); err != nil {
		return err
	}
	if err := allowedChange("bio", f.Bio, current.Bio); err != nil {
		return err
	}
	for _, interest := range f.Interests {
		if slices.Contains(current.Interests, interest) {
			continue
		}
		if err := allowedChange("interests", &interest, nil); err != nil {
			return err
		}
	}
	if change.Intent == nil {
		return nil
	}
	preferences, err := m.profiles.getConnectionPreferences(ctx, userID)
	if err != nil {
		return err
	}
	intent := text.Plain(*change.Intent, false)
	return allowedChange("intent", &intent, preferences.Intent)
}

func allowedName(field string, value, current *string) error {
	if value != nil && text.HasCyrillic(*value) && (current == nil || *value != *current) {
		return fmt.Errorf("%w: %s must be in Latin letters", ErrInvalidInput, field)
	}
	return allowedChange(field, value, current)
}

func allowedChange(field string, value, current *string) error {
	if value == nil || *value == "" || (current != nil && *value == *current) {
		return nil
	}
	if err := text.Allowed(field, *value); err != nil {
		return fmt.Errorf("%w: %w", ErrContentNotAllowed, err)
	}
	return nil
}
