package auth

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrUnknownUniversity    = errors.New("unknown university")
	ErrUniversityNotFound   = errors.New("university not found")
	ErrUniversityRequired   = errors.New("university required for a new account")
	ErrUniversityExists     = errors.New("university already exists")
	ErrDomainTaken          = errors.New("email domain belongs to another university")
	ErrFacultyInUse         = errors.New("faculty still has courses")
	ErrWrongAuthMethod      = errors.New("university does not support this authentication method")
	ErrInvalidInput         = errors.New("invalid input")
	ErrInvalidReferralCode  = errors.New("invalid referral code")
	ErrReferralAlreadySet   = errors.New("account already has an inviter")
	ErrReferralWindowClosed = errors.New("account too old to apply an invitation")
	ErrEmailNotAllowed      = errors.New("email domain not allowed for this university")
	ErrStateNotFound        = errors.New("login state not found or expired")
	ErrInvalidCode          = errors.New("invalid or expired code")
	ErrNotStudent           = errors.New("not an active student")
	ErrRateLimited          = errors.New("too many attempts")
	ErrUpstream             = errors.New("identity provider unavailable")

	ErrInvalidIdentity = errors.New("invalid identity")

	ErrInvalidTokenString = errors.New("invalid token string")

	ErrSessionNotFound = errors.New("session not found")

	ErrForbidden   = errors.New("role required")
	ErrNotVerified = errors.New("student status not verified")

	ErrUserNotFound = errors.New("user not found")

	ErrRoleNotFound  = errors.New("role not found")
	ErrRoleNameTaken = errors.New("role name already used")
	ErrRoleBuiltIn   = errors.New("built-in role cannot be changed")
	ErrRoleInUse     = errors.New("role still assigned")
	ErrLastAdmin     = errors.New("last admin")

	ErrProviderDisabled     = errors.New("sign-in provider not configured")
	ErrInvalidProviderToken = errors.New("invalid sign-in provider token")

	ErrWrongVerificationCode = errors.New("invalid or expired verification code")
	ErrWrongProviderToken    = errors.New("invalid sign-in provider token for linking")
	ErrAlreadyRegistered     = errors.New("university login belongs to another account")
	ErrIdentityTaken         = errors.New("sign-in account belongs to a verified account")
	ErrVerifiedByUniversity  = errors.New("student verified through their university")

	errIdentityNotFound = errors.New("identity not found")
	errIdentityRaced    = errors.New("identity created concurrently")
	ErrStaff            = errors.New("user has a staff role")
	ErrBanned           = errors.New("account banned")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrInvalidIdentity, Status: http.StatusInternalServerError, Code: "internal_error"},
	{Err: ErrUnknownUniversity, Status: http.StatusBadRequest, Code: "unknown_university"},
	{Err: ErrUniversityNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrUniversityRequired, Status: http.StatusBadRequest, Code: "university_required"},
	{Err: ErrUniversityExists, Status: http.StatusConflict, Code: "university_exists"},
	{Err: ErrDomainTaken, Status: http.StatusConflict, Code: "domain_taken"},
	{Err: ErrFacultyInUse, Status: http.StatusConflict, Code: "faculty_in_use"},
	{Err: ErrWrongAuthMethod, Status: http.StatusBadRequest, Code: "wrong_auth_method"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrInvalidReferralCode, Status: http.StatusBadRequest, Code: "invalid_referral_code"},
	{Err: ErrReferralAlreadySet, Status: http.StatusConflict, Code: "referral_already_set"},
	{Err: ErrReferralWindowClosed, Status: http.StatusForbidden, Code: "referral_window_closed"},
	{Err: ErrEmailNotAllowed, Status: http.StatusBadRequest, Code: "email_not_allowed"},
	{Err: ErrStateNotFound, Status: http.StatusBadRequest, Code: "login_expired"},
	{Err: ErrWrongVerificationCode, Status: http.StatusBadRequest, Code: "invalid_code"},
	{Err: ErrWrongProviderToken, Status: http.StatusBadRequest, Code: "invalid_token"},
	{Err: ErrInvalidCode, Status: http.StatusUnauthorized, Code: "invalid_code"},
	{Err: ErrInvalidTokenString, Status: http.StatusUnauthorized, Code: "unauthorized"},
	{Err: ErrSessionNotFound, Status: http.StatusUnauthorized, Code: "unauthorized"},
	{Err: ErrNotStudent, Status: http.StatusForbidden, Code: "not_student"},
	{Err: ErrForbidden, Status: http.StatusForbidden, Code: "forbidden"},
	{Err: ErrNotVerified, Status: http.StatusForbidden, Code: "not_verified"},
	{Err: ErrBanned, Status: http.StatusForbidden, Code: "banned"},
	{Err: ErrRateLimited, Status: http.StatusTooManyRequests, Code: "rate_limited"},
	{Err: ErrUpstream, Status: http.StatusBadGateway, Code: "provider_unavailable"},
	{Err: ErrProviderDisabled, Status: http.StatusBadRequest, Code: "provider_disabled"},
	{Err: ErrInvalidProviderToken, Status: http.StatusUnauthorized, Code: "invalid_token"},
	{Err: ErrAlreadyRegistered, Status: http.StatusConflict, Code: "already_registered"},
	{Err: ErrIdentityTaken, Status: http.StatusConflict, Code: "identity_taken"},
	{Err: ErrVerifiedByUniversity, Status: http.StatusConflict, Code: "verified_by_university"},
	{Err: ErrUserNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrRoleNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrRoleNameTaken, Status: http.StatusConflict, Code: "role_name_taken"},
	{Err: ErrRoleBuiltIn, Status: http.StatusConflict, Code: "role_built_in"},
	{Err: ErrRoleInUse, Status: http.StatusConflict, Code: "role_in_use"},
	{Err: ErrLastAdmin, Status: http.StatusConflict, Code: "last_admin"},
}
