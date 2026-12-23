package auth

import (
	"context"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

type VerifiedBy string

const (
	VerifiedByUsos     VerifiedBy = "usos"
	VerifiedByEmail    VerifiedBy = "email"
	VerifiedByDocument VerifiedBy = "document"
)

const (
	allowUnverifiedKey = "allowUnverified"
	verifiedOnlyKey    = "verifiedOnly"
)

// VerifiedFrom reports whether the logged-in student has verified their student status.
func VerifiedFrom(ctx context.Context) bool {
	p, ok := ctx.Value(principalKey{}).(principal)
	return ok && p.verified
}

// AllowUnverified lets a student who has not verified their student status call a write operation.
// Use it only for operations that touch nothing but the caller's own data.
func AllowUnverified(op huma.Operation) huma.Operation {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[allowUnverifiedKey] = true
	return op
}

// VerifiedOnly closes a read to students who have not verified their student status; writes are closed to them by default.
// Apply it inside Authenticated, which then adds 403 to the spec.
func VerifiedOnly(op huma.Operation) huma.Operation {
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[verifiedOnlyKey] = true
	return op
}

func requiresVerification(op *huma.Operation) bool {
	if verifiedOnly, _ := op.Metadata[verifiedOnlyKey].(bool); verifiedOnly {
		return true
	}
	if op.Method == http.MethodGet || op.Method == http.MethodHead {
		return false
	}
	allowed, _ := op.Metadata[allowUnverifiedKey].(bool)
	return !allowed
}

func (p principal) checkVerified(op *huma.Operation) error {
	if p.verified || !requiresVerification(op) {
		return nil
	}
	return ErrNotVerified
}

func addForbidden(op huma.Operation) huma.Operation {
	if !slices.Contains(op.Errors, http.StatusForbidden) {
		op.Errors = append(slices.Clone(op.Errors), http.StatusForbidden)
	}
	return op
}
