package profile

import (
	"context"
	"net/http"
	"slices"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type publicProfileHandler struct {
	profile Module
}

type PublicProfile struct {
	ID             uuid.UUID            `json:"id" format:"uuid"`
	Email          *string              `json:"email" nullable:"true" doc:"Null unless the student shows it"`
	FirstName      *string              `json:"firstName" nullable:"true" example:"Jan"`
	LastName       *string              `json:"lastName" nullable:"true" example:"Kowalski"`
	Username       *string              `json:"username" nullable:"true" doc:"Null until set; shown when the student has no first or last name"`
	Gender         *Gender              `json:"gender" nullable:"true" enum:"male,female" doc:"Null until set; always visible to other students, with no privacy toggle"`
	Age            *int                 `json:"age" nullable:"true" doc:"Age in years; null until birth date is set"`
	UniversityID   string               `json:"universityId" example:"umcs"`
	AvatarURL      *string              `json:"avatarUrl" nullable:"true"`
	Photos         []string             `json:"photos" doc:"Avatar first, followed by additional photos"`
	BannerURL      *string              `json:"bannerUrl" nullable:"true" doc:"URL of the banner image, null when the student has none"`
	Bio            *string              `json:"bio" nullable:"true"`
	SongURL        *string              `json:"songUrl" nullable:"true" doc:"Link to the song the student associates with themselves. Null when unset. Always visible, with no privacy toggle."`
	Interests      []string             `json:"interests"`
	Programmes     []PublicProgramme    `json:"programmes" doc:"Primary first"`
	FollowersCount int64                `json:"followersCount" minimum:"0"`
	FollowingCount int64                `json:"followingCount" minimum:"0"`
	FollowedByMe   bool                 `json:"followedByMe" doc:"True when the signed-in viewer follows this student"`
	Roles          []auth.Role          `json:"roles" doc:"Staff roles of the student; empty for students without one. Set by Uniezz, never by the student"`
	RoleName       *string              `json:"roleName" nullable:"true" doc:"Name of the student's staff role as set in the admin panel; null for students without one" example:"FAQ editor"`
	Style          rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
	Verified       bool                 `json:"verified" doc:"Whether the student has verified their student status"`
}

type PublicProgramme struct {
	Faculty       *string `json:"faculty" nullable:"true" doc:"Null when the student hides it"`
	Programme     string  `json:"programme" example:"Informatyka"`
	Level         *string `json:"level" nullable:"true" enum:"first_cycle,second_cycle,long_cycle,third_cycle,phd_school"`
	ModeOfStudies *string `json:"modeOfStudies" nullable:"true" enum:"full_time,part_time"`
	YearOfStudy   *int    `json:"yearOfStudy" nullable:"true" doc:"Null when unknown or hidden by the student"`
	Status        string  `json:"status" enum:"active,graduated,suspended,cancelled"`
	IsPrimary     bool    `json:"isPrimary"`
}

type ProfileSummary struct {
	ID           uuid.UUID            `json:"id" format:"uuid"`
	FirstName    *string              `json:"firstName" nullable:"true" example:"Jan"`
	LastName     *string              `json:"lastName" nullable:"true" example:"Kowalski"`
	Username     *string              `json:"username" nullable:"true" doc:"Null until set; shown when the student has no first or last name"`
	Gender       *Gender              `json:"gender" nullable:"true" enum:"male,female" doc:"Null until set; always visible to other students, with no privacy toggle"`
	UniversityID string               `json:"universityId" example:"umcs"`
	AvatarURL    *string              `json:"avatarUrl" nullable:"true"`
	Roles        []auth.Role          `json:"roles" doc:"Staff roles of the student; empty for students without one. Set by Uniezz, never by the student"`
	RoleName     *string              `json:"roleName" nullable:"true" doc:"Name of the student's staff role as set in the admin panel; null for students without one" example:"FAQ editor"`
	Style        rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
	Verified     bool                 `json:"verified" doc:"Whether the student has verified their student status"`
}

type listProfilesInput struct {
	httpapi.PageQuery
	University string `query:"university" maxLength:"32" doc:"Only students of this university" example:"umcs"`
	Search     string `query:"q" maxLength:"200" doc:"Up to 5 words of at least 3 characters. Every word must match the name, username, university, programme, faculty (unless hidden) or interests, ignoring case and accents. Students whose name or username matches every word come first." example:"kowal informatyka"`
}

type listProfilesOutput struct {
	Body struct {
		Items      []ProfileSummary `json:"items"`
		NextCursor *string          `json:"nextCursor" nullable:"true" doc:"Pass as cursor to get the next page; null on the last page"`
	}
}

var listProfilesOperation = auth.Authenticated(huma.Operation{
	OperationID: "listProfiles",
	Method:      http.MethodGet,
	Path:        "/profiles",
	Summary:     "List students",
	Description: "Newest accounts first, paginated by cursor. Students who have not finished onboarding are left out, and so are unverified ones, except for staff with the verifications permission; names are optional. Gender is included (null until set) and has no privacy toggle.",
	Tags:        []string{"profile"},
	Errors:      []int{http.StatusBadRequest},
})

func (h *publicProfileHandler) listProfiles(ctx context.Context, in *listProfilesInput) (*listProfilesOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	// staff who handle verifications also see who has not verified yet
	permissions, _ := auth.PermissionsFrom(ctx)
	items, next, err := h.profile.listProfiles(ctx, profileQuery{
		ViewerID:          viewerID,
		UniversityID:      in.University,
		Search:            in.Search,
		IncludeUnverified: slices.Contains(permissions, auth.PermissionVerifications),
		Cursor:            in.Cursor,
		Limit:             in.Limit,
	})
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listProfilesOutput{}
	out.Body.Items = items
	out.Body.NextCursor = next
	return out, nil
}

type getProfileInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

type getProfileOutput struct {
	Body PublicProfile
}

var getProfileOperation = auth.Authenticated(huma.Operation{
	OperationID: "getProfile",
	Method:      http.MethodGet,
	Path:        "/profiles/{id}",
	Summary:     "Get a student's public profile",
	Description: "Fields the student hides through privacy settings are null. Gender is always included (null until set) and has no privacy toggle. The bio comes in the reader's profile language (pl, en, uk or ru; be reads ru, others en) once a translation is ready and translateContent is on, otherwise as written; students always get their own original.",
	Tags:        []string{"profile"},
	Errors:      []int{http.StatusNotFound},
})

func (h *publicProfileHandler) getProfile(ctx context.Context, in *getProfileInput) (*getProfileOutput, error) {
	viewerID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}
	p, err := h.profile.publicProfile(ctx, viewerID, in.ID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getProfileOutput{Body: *p}, nil
}

type countProfilesOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		Count int64 `json:"count" minimum:"0" example:"40" doc:"Students who finished onboarding, without deleted and banned accounts"`
	}
}

var countProfilesOperation = huma.Operation{
	OperationID: "countProfiles",
	Method:      http.MethodGet,
	Path:        "/profiles/count",
	Summary:     "Count the students who finished onboarding",
	Description: "Public, no session needed. The number may lag by up to five minutes because responses are cached.",
	Tags:        []string{"profile"},
}

func (h *publicProfileHandler) countProfiles(ctx context.Context, _ *struct{}) (*countProfilesOutput, error) {
	count, err := h.profile.countProfiles(ctx)
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &countProfilesOutput{CacheControl: countCacheControl}
	out.Body.Count = count
	return out, nil
}
