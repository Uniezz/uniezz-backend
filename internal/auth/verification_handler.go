package auth

import (
	"context"
	"net/http"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/danielgtaylor/huma/v2"
)

type verificationHandler struct {
	usos   *usosLogin
	otp    *otpLogin
	logins *logins
}

type startMyUsosVerificationInput struct {
	Body struct {
		University UniversityID `json:"university" minLength:"1" maxLength:"32" doc:"USOS university to verify with" example:"umcs"`
		Platform   Platform     `json:"platform" enum:"web,mobile" doc:"App to send the browser back to when USOS is done"`
	}
}

type startMyUsosVerificationOutput struct {
	Body struct {
		AuthorizeURL string `json:"authorizeUrl" doc:"USOS page to open in a browser"`
	}
}

var startMyUsosVerificationOperation = Authenticated(AllowUnverified(huma.Operation{
	OperationID: "startMyUsosVerification",
	Method:      http.MethodPost,
	Path:        "/auth/me/usos",
	Summary:     "Start verifying the logged-in student through USOS",
	Description: "Returns the USOS page to open. When USOS is done the browser returns to the app with ?linkCode=<code>, which the app passes to confirmMyUsosVerification, or with ?error=<code>.",
	Tags:        []string{"auth"},
	Errors:      []int{http.StatusBadRequest, http.StatusBadGateway},
}))

func (h *verificationHandler) startMyUsosVerification(ctx context.Context, in *startMyUsosVerificationInput) (*startMyUsosVerificationOutput, error) {
	userID, ok := UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	authorizeURL, err := h.usos.startLink(ctx, in.Body.University, in.Body.Platform, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	out := &startMyUsosVerificationOutput{}
	out.Body.AuthorizeURL = authorizeURL
	return out, nil
}

type verifyMyStudentEmailInput struct {
	Body struct {
		University UniversityID `json:"university" minLength:"1" maxLength:"32" doc:"OTP university to verify with" example:"kul"`
		Email      string       `json:"email" minLength:"3" maxLength:"255" doc:"University email the code was sent to with requestOtpCode" example:"jan.kowalski@student.kul.pl"`
		Code       string       `json:"code" pattern:"^[0-9]{6}$" doc:"Code from the email" example:"123456"`
	}
}

var verifyMyStudentEmailOperation = Authenticated(AllowUnverified(huma.Operation{
	OperationID:   "verifyMyStudentEmail",
	Method:        http.MethodPost,
	Path:          "/auth/me/otp",
	Summary:       "Verify the logged-in student with a code sent to their university email",
	Description:   "Request the code with requestOtpCode first. The account moves to that university and can also log in with the email; 409 already_registered when the email belongs to another student. Verifying an account that is already verified changes nothing.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusConflict},
}))

func (h *verificationHandler) verifyMyStudentEmail(ctx context.Context, in *verifyMyStudentEmailInput) (*struct{}, error) {
	userID, ok := UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := verifyStudentEmail(ctx, h.otp, h.logins, userID, in.Body.University, in.Body.Email, in.Body.Code); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type confirmMyUsosVerificationInput struct {
	Body struct {
		LinkCode string `json:"linkCode" minLength:"1" maxLength:"128" doc:"linkCode the browser brought back to the app after USOS"`
	}
}

var confirmMyUsosVerificationOperation = Authenticated(AllowUnverified(huma.Operation{
	OperationID:   "confirmMyUsosVerification",
	Method:        http.MethodPost,
	Path:          "/auth/me/usos/confirm",
	Summary:       "Finish verifying the logged-in student through USOS",
	Description:   "Pass the linkCode from the redirect within 10 minutes, from the account that started the verification; 400 invalid_code otherwise. The account moves to the USOS university and can also log in with USOS; 409 already_registered when that USOS account belongs to another student.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusConflict},
}))

func (h *verificationHandler) confirmMyUsosVerification(ctx context.Context, in *confirmMyUsosVerificationInput) (*struct{}, error) {
	userID, ok := UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.logins.confirmUsosLink(ctx, userID, in.Body.LinkCode); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type LinkedLogins struct {
	Google bool `json:"google" doc:"The student can log in with a Google account"`
	Apple  bool `json:"apple" doc:"The student can log in with an Apple account"`
}

type getMyLinkedLoginsOutput struct {
	Body LinkedLogins
}

var getMyLinkedLoginsOperation = Authenticated(huma.Operation{
	OperationID: "getMyLinkedLogins",
	Method:      http.MethodGet,
	Path:        "/auth/me/logins",
	Summary:     "Get the Google and Apple logins linked to the logged-in student",
	Description: "A login Apple removes, or one moved to another account, reads false at once.",
	Tags:        []string{"auth"},
})

func (h *verificationHandler) getMyLinkedLogins(ctx context.Context, _ *struct{}) (*getMyLinkedLoginsOutput, error) {
	userID, ok := UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	linked, err := h.logins.linkedLogins(ctx, userID)
	if err != nil {
		return nil, errorResponses.Error(err)
	}
	return &getMyLinkedLoginsOutput{Body: linked}, nil
}

type linkMyGoogleAccountInput struct {
	Body struct {
		IDToken string `json:"idToken" minLength:"1" maxLength:"8192" doc:"ID token from Google Sign-In"`
	}
}

var linkMyGoogleAccountOperation = Authenticated(huma.Operation{
	OperationID:   "linkMyGoogleAccount",
	Method:        http.MethodPut,
	Path:          "/auth/me/google",
	Summary:       "Let the logged-in student also log in with a Google account",
	Description:   "Verified students only. A Google account that so far logged in to a separate unverified account moves here and that account is deleted; 409 identity_taken when it belongs to a verified account. Linking it again changes nothing.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusConflict, http.StatusBadGateway},
})

func (h *verificationHandler) linkMyGoogleAccount(ctx context.Context, in *linkMyGoogleAccountInput) (*struct{}, error) {
	userID, ok := UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	if err := h.logins.linkProvider(ctx, userID, providerSignIn{Provider: ProviderGoogle, IDToken: in.Body.IDToken}); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}

type linkMyAppleAccountInput struct {
	Body struct {
		IDToken           string  `json:"idToken" minLength:"1" maxLength:"8192" doc:"Identity token from Sign in with Apple"`
		AuthorizationCode *string `json:"authorizationCode,omitempty" maxLength:"1024" doc:"Authorization code from Sign in with Apple, used to revoke the sign-in when the account is deleted"`
	}
}

var linkMyAppleAccountOperation = Authenticated(huma.Operation{
	OperationID:   "linkMyAppleAccount",
	Method:        http.MethodPut,
	Path:          "/auth/me/apple",
	Summary:       "Let the logged-in student also log in with an Apple account",
	Description:   "Verified students only. An Apple account that so far logged in to a separate unverified account moves here and that account is deleted; 409 identity_taken when it belongs to a verified account. Linking it again changes nothing.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusNoContent,
	Errors:        []int{http.StatusBadRequest, http.StatusConflict, http.StatusBadGateway},
})

func (h *verificationHandler) linkMyAppleAccount(ctx context.Context, in *linkMyAppleAccountInput) (*struct{}, error) {
	userID, ok := UserIDFrom(ctx)
	if !ok {
		return nil, httpapi.Unauthorized()
	}

	signIn := providerSignIn{Provider: ProviderApple, IDToken: in.Body.IDToken}
	if in.Body.AuthorizationCode != nil {
		signIn.AuthorizationCode = *in.Body.AuthorizationCode
	}
	if err := h.logins.linkProvider(ctx, userID, signIn); err != nil {
		return nil, errorResponses.Error(err)
	}
	return nil, nil
}
