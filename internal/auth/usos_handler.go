package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/Uniezz/uniezz-backend/internal/telemetry"
	"github.com/danielgtaylor/huma/v2"
)

type usosHandler struct {
	usos   *usosLogin
	logins *logins

	webRedirectURL    string // e.g. https://uniezz.pl/auth/done
	mobileRedirectURL string // e.g. uniezz://auth/callback
}

type redirectOutput struct {
	Status   int
	Location string `header:"Location"`
}

func found(location string) *redirectOutput {
	return &redirectOutput{Status: http.StatusFound, Location: location}
}

type usosStartInput struct {
	University   UniversityID `query:"university" required:"true" doc:"University to log in to" example:"umcs"`
	Platform     Platform     `query:"platform" required:"true" enum:"web,mobile" doc:"App to send the browser back to when the login is done"`
	ReferralCode string       `query:"referralCode" doc:"Optional seven-character invitation code for a new account"`
}

var usosStartOperation = huma.Operation{
	OperationID: "startUsosLogin",
	Method:      http.MethodGet,
	Path:        "/auth/usos/start",
	Summary:     "Start a USOS login",
	Description: "Redirects to the university's USOS authorization page. " +
		"An optional referralCode is applied only when this login creates a new account. Errors after the platform is known are sent to the app as a redirect with ?error=<code>.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusFound,
	Errors:        []int{http.StatusBadRequest},
}

func (h *usosHandler) start(ctx context.Context, in *usosStartInput) (*redirectOutput, error) {
	authorizeURL, err := h.usos.start(ctx, in.University, in.Platform, in.ReferralCode)
	if err != nil {
		return h.redirectWithError(ctx, in.Platform, err), nil
	}
	return found(authorizeURL), nil
}

type usosCallbackInput struct {
	OAuthToken    string `query:"oauth_token" required:"true" minLength:"1" doc:"Request token, set by USOS"`
	OAuthVerifier string `query:"oauth_verifier" required:"true" minLength:"1" doc:"Verifier, set by USOS"`
}

var usosCallbackOperation = huma.Operation{
	OperationID: "finishUsosLogin",
	Method:      http.MethodGet,
	Path:        "/auth/usos/callback",
	Summary:     "Finish a USOS login",
	Description: "Called by USOS, not by the apps. Redirects to the app with ?code=<login code> " +
		"to pass to exchangeLoginCode, with ?verified=true after verifying a logged-in account, or with ?error=<code>. " +
		"Answers with a JSON error only when the login state is unknown, as there is no app to return to.",
	Tags:          []string{"auth"},
	DefaultStatus: http.StatusFound,
	Errors:        []int{http.StatusBadRequest},
}

func (h *usosHandler) callback(ctx context.Context, in *usosCallbackInput) (*redirectOutput, error) {
	id, state, err := h.usos.finish(ctx, in.OAuthToken, in.OAuthVerifier)
	platform := state.Platform
	if err != nil {
		if platform == "" {
			return nil, errorResponses.Error(err)
		}
		return h.redirectWithError(ctx, platform, err), nil
	}

	if state.LinkUserID != nil {
		if err := h.logins.attach(ctx, *state.LinkUserID, id, VerifiedByUsos); err != nil {
			return h.redirectWithError(ctx, platform, err), nil
		}
		return h.redirectToApp(platform, url.Values{"verified": {"true"}}), nil
	}

	user, err := h.logins.signIn(ctx, id)
	if err != nil {
		return h.redirectWithError(ctx, platform, err), nil
	}

	code, err := h.logins.issueLoginCode(ctx, user.ID)
	if err != nil {
		return h.redirectWithError(ctx, platform, err), nil
	}

	return h.redirectToApp(platform, url.Values{"code": {code}}), nil
}

func (h *usosHandler) redirectWithError(ctx context.Context, platform Platform, err error) *redirectOutput {
	status, code := errorResponses.Lookup(err)
	switch {
	case errors.Is(err, context.Canceled):
		slog.InfoContext(ctx, "usos login abandoned by client", slog.Any("error", err))
	case status >= http.StatusInternalServerError:
		telemetry.ReportError(ctx, "usos login failed", err, slog.String("error_code", code))
	}
	return h.redirectToApp(platform, url.Values{"error": {code}})
}

func (h *usosHandler) redirectToApp(platform Platform, params url.Values) *redirectOutput {
	target := h.webRedirectURL
	if platform == PlatformMobile {
		target = h.mobileRedirectURL
	}
	return found(target + "?" + params.Encode())
}
