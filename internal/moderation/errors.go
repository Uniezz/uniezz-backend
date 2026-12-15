package moderation

import (
	"errors"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
)

var (
	ErrNotFound      = errors.New("reported content not found")
	ErrInvalidInput  = errors.New("invalid input")
	ErrSelfReport    = errors.New("users cannot report themselves or their own content")
	ErrAlreadyReport = errors.New("already reported")
	ErrRateLimited   = errors.New("too many reports")
	ErrTargetIsStaff = errors.New("target has a staff role")

	ErrAlreadyVerified      = errors.New("student already verified")
	ErrVerificationPending  = errors.New("verification request already pending")
	ErrVerificationDecided  = errors.New("verification request already decided")
	ErrInvalidPhoto         = errors.New("invalid student id photo")
	ErrVerifiedByUniversity = errors.New("student verified through their university")
)

var errorResponses = httpapi.ErrorResponses{
	{Err: ErrNotFound, Status: http.StatusNotFound, Code: "not_found"},
	{Err: ErrInvalidInput, Status: http.StatusBadRequest, Code: "invalid_input"},
	{Err: ErrSelfReport, Status: http.StatusBadRequest, Code: "self_report"},
	{Err: ErrAlreadyReport, Status: http.StatusConflict, Code: "already_reported"},
	{Err: ErrRateLimited, Status: http.StatusTooManyRequests, Code: "rate_limited"},
	{Err: ErrTargetIsStaff, Status: http.StatusConflict, Code: "target_is_staff"},
	{Err: ErrAlreadyVerified, Status: http.StatusConflict, Code: "already_verified"},
	{Err: ErrVerificationPending, Status: http.StatusConflict, Code: "verification_pending"},
	{Err: ErrVerificationDecided, Status: http.StatusConflict, Code: "verification_decided"},
	{Err: ErrInvalidPhoto, Status: http.StatusBadRequest, Code: "invalid_photo"},
	{Err: ErrVerifiedByUniversity, Status: http.StatusConflict, Code: "verified_by_university"},
	{Err: httpapi.ErrInvalidCursor, Status: http.StatusBadRequest, Code: "invalid_cursor"},
}
