package auth

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type providerHandler struct {
	logins *logins
}

type googleLoginInput struct {
	Body struct {
		IDToken    string        `json:"idToken" minLength:"1" maxLength:"8192" doc:"ID token from Google Sign-In"`
		University *UniversityID `json:"university,omitempty" minLength:"1" maxLength:"32" doc:"University of a new account; ignored when the Google account is already registered. Omit it to sign in only if the account exists" example:"kul"`
	}
}

type providerLoginOutput struct {
	Body IssuedSession
}

var googleLoginOperation = huma.Operation{
	OperationID: "logInWithGoogle",
	Method:      http.MethodPost,
	Path:        "/auth/google",
	Summary:     "Log in with a Google account",
	Description: "Returns a session. A new account is created unverified: it can read and manage its own profile but gets 403 not_verified on other writes until the student verifies their status. Without university a new account gets 400 university_required and nothing is created, so the same token can be sent again with it; a banned student gets 403 banned.",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusBadGateway},
}

func (h *providerHandler) logInWithGoogle(ctx context.Context, in *googleLoginInput) (*providerLoginOutput, error) {
	signIn := providerSignIn{
		Provider: ProviderGoogle,
		IDToken:  in.Body.IDToken,
	}
	if in.Body.University != nil {
		signIn.UniversityID = *in.Body.University
	}

	userID, err := h.logins.signInWithProvider(ctx, signIn)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	session, err := h.logins.issueSession(ctx, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &providerLoginOutput{Body: session}, nil
}

type appleLoginInput struct {
	Body struct {
		IDToken           string        `json:"idToken" minLength:"1" maxLength:"8192" doc:"Identity token from Sign in with Apple"`
		University        *UniversityID `json:"university,omitempty" minLength:"1" maxLength:"32" doc:"University of a new account; ignored when the Apple account is already registered. Omit it to sign in only if the account exists" example:"kul"`
		AuthorizationCode *string       `json:"authorizationCode,omitempty" maxLength:"1024" doc:"Authorization code from Sign in with Apple, used to revoke the sign-in when the account is deleted"`
		FirstName         *string       `json:"firstName,omitempty" maxLength:"500" doc:"Given name, which Apple shares only on the first sign-in; up to 100 characters after cleaning" example:"Jan"`
		LastName          *string       `json:"lastName,omitempty" maxLength:"500" doc:"Family name, which Apple shares only on the first sign-in; up to 100 characters after cleaning" example:"Kowalski"`
	}
}

var appleLoginOperation = huma.Operation{
	OperationID: "logInWithApple",
	Method:      http.MethodPost,
	Path:        "/auth/apple",
	Summary:     "Log in with an Apple account",
	Description: "Returns a session. A new account is created unverified: it can read and manage its own profile but gets 403 not_verified on other writes until the student verifies their status. Without university a new account gets 400 university_required and nothing is created, so the same token can be sent again with it; a banned student gets 403 banned.",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusBadGateway},
}

func (h *providerHandler) logInWithApple(ctx context.Context, in *appleLoginInput) (*providerLoginOutput, error) {
	signIn := providerSignIn{
		Provider: ProviderApple,
		IDToken:  in.Body.IDToken,
	}
	if in.Body.University != nil {
		signIn.UniversityID = *in.Body.University
	}
	if in.Body.AuthorizationCode != nil {
		signIn.AuthorizationCode = *in.Body.AuthorizationCode
	}
	if in.Body.FirstName != nil {
		signIn.FirstName = *in.Body.FirstName
	}
	if in.Body.LastName != nil {
		signIn.LastName = *in.Body.LastName
	}

	userID, err := h.logins.signInWithProvider(ctx, signIn)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	session, err := h.logins.issueSession(ctx, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &providerLoginOutput{Body: session}, nil
}

type appleNotificationInput struct {
	Body struct {
		Payload string `json:"payload" minLength:"1" maxLength:"16384" doc:"Signed event from Apple"`
	}
}

var appleNotificationOperation = huma.Operation{
	OperationID:   "receiveAppleNotification",
	Method:        http.MethodPost,
	Path:          "/auth/apple/notifications",
	Summary:       "Receive a Sign in with Apple server notification",
	Description:   "Called by Apple, not by the apps. When a student stops using Apple sign-in or deletes their Apple account, that login is removed, and an account left without any login is deleted.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusUnauthorized},
}

func (h *providerHandler) receiveAppleNotification(ctx context.Context, in *appleNotificationInput) (*struct{}, error) {
	if err := h.logins.handleAppleNotification(ctx, in.Body.Payload); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
