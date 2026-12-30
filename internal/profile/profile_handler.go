package profile

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/auth"
	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/rewards"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type profileHandler struct {
	profile Module
}

type Profile struct {
	ID               uuid.UUID            `json:"id" format:"uuid" doc:"User ID"`
	Email            *string              `json:"email" nullable:"true" doc:"University email, null when USOS did not share it" example:"jan.kowalski@umcs.pl"`
	FirstName        *string              `json:"firstName" nullable:"true" example:"Jan"`
	LastName         *string              `json:"lastName" nullable:"true" example:"Kowalski"`
	Username         *string              `json:"username" nullable:"true" doc:"Unique, case-insensitive handle; null until set"`
	Gender           *Gender              `json:"gender" nullable:"true" enum:"male,female" doc:"Set once; null until set. Visible to other students, with no privacy toggle."`
	BirthDate        *string              `json:"birthDate" nullable:"true" format:"date" doc:"Set once; age must be 16 to 100"`
	OpenTo           []string             `json:"openTo" enum:"friends,studyBuddy,dating" doc:"Empty until the student selects modes"`
	Intent           *string              `json:"intent" nullable:"true" maxLength:"150" doc:"Short discovery-card line"`
	Language         Language             `json:"language" enum:"en,pl,uk,ru,be,de,es" doc:"Interface language; defaults to pl"`
	TranslateContent bool                 `json:"translateContent" doc:"Whether other students' posts, comments, reviews and bios come translated into the interface language; true by default. When false they come as written."`
	UniversityID     string               `json:"universityId" example:"umcs"`
	Programmes       []Programme          `json:"programmes" doc:"Study programmes, primary first; empty when the student has none"`
	AvatarURL        *string              `json:"avatarUrl" nullable:"true" doc:"URL of the avatar image, null when the student has none"`
	BannerURL        *string              `json:"bannerUrl" nullable:"true" doc:"URL of the banner image, null when the student has none"`
	Bio              *string              `json:"bio" nullable:"true" doc:"Plain text, up to 500 characters" example:"Second-year CS student, into climbing."`
	SongURL          *string              `json:"songUrl" nullable:"true" doc:"Link to the song the student associates with themselves. Null when unset." example:"https://open.spotify.com/track/4cOdK2wGLETKBW3PvgPWqT"`
	Interests        []string             `json:"interests" doc:"Up to 10 tags" example:"[\"climbing\",\"go\"]"`
	Privacy          Privacy              `json:"privacy"`
	Coins            int                  `json:"coins" minimum:"0" doc:"The student's balance of Uniezz coins. Only the student sees it." example:"100"`
	Roles            []auth.Role          `json:"roles" doc:"Staff roles of the student; empty for students without one"`
	RoleName         *string              `json:"roleName" nullable:"true" doc:"Name of the student's staff role as set in the admin panel; null for students without one" example:"FAQ editor"`
	Style            rewards.StudentStyle `json:"style" doc:"What the student wears from the shop; show it wherever the name or avatar is shown"`
	Permissions      []auth.Permission    `json:"permissions" doc:"What the student's staff role lets them do in the admin panel; empty for students without one"`
	FollowersCount   int64                `json:"followersCount" minimum:"0"`
	FollowingCount   int64                `json:"followingCount" minimum:"0"`
	FollowedByMe     bool                 `json:"followedByMe" doc:"False on the logged-in student's own profile because students cannot follow themselves"`
	OnboardedAt      *time.Time           `json:"onboardedAt" nullable:"true" doc:"When the student finished or skipped onboarding; null until then"`
	Verified         bool                 `json:"verified" doc:"Whether the student has verified their student status. Until then other students do not see them, and writes that reach others answer 403 not_verified."`
	CreatedAt        time.Time            `json:"createdAt"`
}

type ProfilePhoto struct {
	ID       uuid.UUID `json:"id" format:"uuid" doc:"Media ID used to delete or reorder the photo"`
	URL      string    `json:"url"`
	Position int       `json:"position" minimum:"1" maximum:"6"`
	IsAvatar bool      `json:"isAvatar"`
}

type listProfilePhotosOutput struct {
	Body struct {
		Photos []ProfilePhoto `json:"photos"`
	}
}

type getMeOutput struct {
	Body Profile
}

var getMeOperation = auth.Authenticated(huma.Operation{
	OperationID: "getMyProfile",
	Method:      http.MethodGet,
	Path:        "/profile/me",
	Summary:     "Get the logged-in student's profile",
	Description: "Same shape for every university and login method. Read from our database only.",
	Tags:        []string{"profile"},
})

func (h *profileHandler) getMe(ctx context.Context, _ *struct{}) (*getMeOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	roles, _ := auth.RolesFrom(ctx)
	permissions, _ := auth.PermissionsFrom(ctx)

	p, err := h.profile.profile(ctx, userID, roles, permissions)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getMeOutput{Body: *p}, nil
}

type updateMeInput struct {
	Body updateMeBody
}

type updateMeBody struct {
	FirstName        *string    `json:"firstName,omitempty" maxLength:"100" doc:"Optional; an empty string or null clears it. A new value with Cyrillic letters returns 400 invalid_input"`
	LastName         *string    `json:"lastName,omitempty" maxLength:"100" doc:"Optional; an empty string or null clears it. A new value with Cyrillic letters returns 400 invalid_input"`
	Username         *string    `json:"username,omitempty" minLength:"3" maxLength:"30" doc:"3–30 letters, numbers, underscores or periods; unique without case sensitivity. Can be changed once every 30 days."`
	Gender           *Gender    `json:"gender,omitempty" enum:"male,female" doc:"Can be set only once: when a gender is already saved, returns 400 gender_immutable"`
	BirthDate        *string    `json:"birthDate,omitempty" format:"date" doc:"Set once; age must be 16 to 100"`
	OpenTo           *[]string  `json:"openTo,omitempty" enum:"friends,studyBuddy,dating" maxItems:"3"`
	Intent           *string    `json:"intent,omitempty" maxLength:"1000" doc:"Up to 150 characters after HTML is stripped. An empty string clears it."`
	Language         *Language  `json:"language,omitempty" enum:"en,pl,uk,ru,be,de,es"`
	TranslateContent *bool      `json:"translateContent,omitempty" doc:"False shows other students' text as written instead of translated"`
	Bio              *string    `json:"bio,omitempty" maxLength:"2000" doc:"Plain text; HTML is stripped and the result may be up to 500 characters. An empty string clears it."`
	SongURL          *string    `json:"songUrl,omitempty" maxLength:"2000" doc:"http or https URL, up to 500 characters. An empty string clears it. Anything else returns 400 invalid_input and leaves the saved link unchanged."`
	Interests        *[]string  `json:"interests,omitempty" maxItems:"10" doc:"Replaces all interests: up to 10 tags of up to 30 characters, duplicates ignored"`
	Privacy          Privacy    `json:"privacy,omitempty"`
	AvatarMediaID    *uuid.UUID `json:"avatarMediaId,omitempty" format:"uuid" doc:"mediaId of an avatar uploaded through createMediaUpload; the previous avatar is deleted"`
	BannerMediaID    *uuid.UUID `json:"bannerMediaId,omitempty" format:"uuid" doc:"mediaId of a banner uploaded through createMediaUpload; the previous banner is deleted"`

	firstNamePresent bool
	lastNamePresent  bool
	birthDatePresent bool
}

func (b *updateMeBody) UnmarshalJSON(data []byte) error {
	type plain updateMeBody
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	*b = updateMeBody(decoded)
	_, b.firstNamePresent = fields["firstName"]
	_, b.lastNamePresent = fields["lastName"]
	_, b.birthDatePresent = fields["birthDate"]
	return nil
}

type updateMeOutput struct {
	Body struct {
		Profile
		CoinsEarned int `json:"coinsEarned" minimum:"0" doc:"Uniezz coins this request paid you, daily quest reward included; 0 when it paid nothing" example:"1"`
	}
}

var updateMeOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID: "updateMyProfile",
	Method:      http.MethodPatch,
	Path:        "/profile/me",
	Summary:     "Update the logged-in student's profile",
	Description: "Changes only the fields that are present. First and last name are optional; send an empty string to clear either. Username is unique without case sensitivity and can be changed once every 30 days. Setting birthDate for the first time pays 10 Uniezz coins once. Completing the profile pays 50 Uniezz coins once.",
	Tags:        []string{"profile"},
	Errors:      []int{http.StatusBadRequest, http.StatusConflict},
}))

func (h *profileHandler) updateMe(ctx context.Context, in *updateMeInput) (*updateMeOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	earned, err := h.profile.updateProfile(ctx, userID, profileChange{
		FirstName:        in.Body.FirstName,
		FirstNamePresent: in.Body.firstNamePresent,
		LastName:         in.Body.LastName,
		LastNamePresent:  in.Body.lastNamePresent,
		Username:         in.Body.Username,
		Gender:           in.Body.Gender,
		BirthDate:        in.Body.BirthDate,
		BirthDatePresent: in.Body.birthDatePresent,
		OpenTo:           in.Body.OpenTo,
		Intent:           in.Body.Intent,
		Language:         in.Body.Language,
		TranslateContent: in.Body.TranslateContent,
		Bio:              in.Body.Bio,
		SongURL:          in.Body.SongURL,
		Interests:        in.Body.Interests,
		Privacy:          in.Body.Privacy,
		AvatarMediaID:    in.Body.AvatarMediaID,
		BannerMediaID:    in.Body.BannerMediaID,
	})

	if err != nil {
		return nil, errorResponses.Error(err)
	}

	roles, _ := auth.RolesFrom(ctx)
	permissions, _ := auth.PermissionsFrom(ctx)
	p, err := h.profile.profile(ctx, userID, roles, permissions)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &updateMeOutput{}
	out.Body.Profile = *p
	out.Body.CoinsEarned = earned
	return out, nil
}

var deleteMeOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID: "deleteMyProfile",
	Method:      http.MethodDelete,
	Path:        "/profile/me",
	Summary:     "Delete the logged-in student's profile and account",
	Description: "Signs the student out everywhere and frees their university login, so signing in again creates a new, empty account. " +
		"Posts, comments, likes, study files, uploads and the profile are removed in the background. " +
		"Requires a sign-in within the last 15 minutes: on 403 reauthentication_required, sign in again and retry.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusForbidden},
}))

func (h *profileHandler) deleteMe(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}
	signedInAt, _ := auth.SignedInAt(ctx)

	if err := h.profile.deleteAccount(ctx, userID, signedInAt); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type addProfilePhotoInput struct {
	Body struct {
		MediaID uuid.UUID `json:"mediaId" format:"uuid"`
	}
}

type reorderProfilePhotosInput struct {
	Body struct {
		MediaIDs []uuid.UUID `json:"mediaIds" maxItems:"6" doc:"All profile photo IDs in the desired order"`
	}
}

var reorderProfilePhotosOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "reorderMyProfilePhotos",
	Method:        http.MethodPut,
	Path:          "/profile/photos",
	Summary:       "Reorder the logged-in student's profile photos",
	Description:   "Replaces the order of all additional profile photos. Include each current photo ID exactly once; the avatar is not included.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusNotFound},
}))

func (h *profileHandler) reorderProfilePhotos(ctx context.Context, in *reorderProfilePhotosInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.profile.reorderProfilePhotos(ctx, userID, in.Body.MediaIDs); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var listProfilePhotosOperation = auth.Authenticated(huma.Operation{
	OperationID: "listMyProfilePhotos",
	Method:      http.MethodGet,
	Path:        "/profile/photos",
	Summary:     "List the logged-in student's profile photos",
	Description: "Returns the avatar first, then additional photos by position.",
	Tags:        []string{"profile"},
	Errors:      []int{http.StatusNotFound},
})

func (h *profileHandler) listProfilePhotos(ctx context.Context, _ *struct{}) (*listProfilePhotosOutput, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	photos, err := h.profile.listMyProfilePhotos(ctx, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}

	out := &listProfilePhotosOutput{}
	out.Body.Photos = photos
	return out, nil
}

var addProfilePhotoOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "addMyProfilePhoto",
	Method:        http.MethodPost,
	Path:          "/profile/photos",
	Summary:       "Add a photo to the logged-in student's profile",
	Description:   "Adds a completed upload to the profile. Repeating the same mediaId succeeds without adding another photo; the avatar counts toward the six-photo limit.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusCreated,
	Errors:        []int{http.StatusBadRequest},
}))

type deleteProfilePhotoInput struct {
	ID uuid.UUID `path:"id" format:"uuid"`
}

var deleteProfilePhotoOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "deleteMyProfilePhoto",
	Method:        http.MethodDelete,
	Path:          "/profile/photos/{id}",
	Summary:       "Remove a photo from the logged-in student's profile",
	Description:   "Removes an additional photo. Succeeds if it is already absent; remove the avatar through DELETE /profile/avatar.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusNotFound},
}))

func (h *profileHandler) deleteProfilePhoto(ctx context.Context, in *deleteProfilePhotoInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.profile.removeProfilePhoto(ctx, userID, in.ID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

func (h *profileHandler) addProfilePhoto(ctx context.Context, in *addProfilePhotoInput) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.profile.addProfilePhoto(ctx, userID, in.Body.MediaID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var completeOnboardingOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "completeMyOnboarding",
	Method:        http.MethodPut,
	Path:          "/profile/onboarding",
	Summary:       "Mark the logged-in student's onboarding as finished",
	Description:   "Call it when the student finishes or skips onboarding; it returns username_required until a username is set. onboardedAt is set once and calling again changes nothing. Until then the student is left out of the student list.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}))

var completeOnboardingPostOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "completeMyOnboardingPost",
	Method:        http.MethodPost,
	Path:          "/profile/onboarding",
	Summary:       "Complete the logged-in student's onboarding",
	Description:   "Returns username_required until a username is set. onboardedAt is set once and calling again changes nothing.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest},
}))

func (h *profileHandler) completeOnboarding(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.profile.completeOnboarding(ctx, userID); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var deleteAvatarOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{

	OperationID:   "deleteMyAvatar",
	Method:        http.MethodDelete,
	Path:          "/profile/avatar",
	Summary:       "Remove the logged-in student's avatar",
	Description:   "Clears the avatar and deletes its file. Succeeds when there is no avatar.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
}))

func (h *profileHandler) deleteAvatar(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.profile.removeMedia(ctx, userID, avatarSlot); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

var deleteBannerOperation = auth.Authenticated(auth.AllowUnverified(huma.Operation{
	OperationID:   "deleteMyBanner",
	Method:        http.MethodDelete,
	Path:          "/profile/banner",
	Summary:       "Remove the logged-in student's banner",
	Description:   "Clears the banner and deletes its file. Succeeds when there is no banner.",
	Tags:          []string{"profile"},
	DefaultStatus: http.StatusNoContent,
}))

func (h *profileHandler) deleteBanner(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.profile.removeMedia(ctx, userID, bannerSlot); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
