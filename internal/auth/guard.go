package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/httpapi"
	"github.com/Uniezz/uniezz-backend/internal/telemetry"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

type principalKey struct{}

type principal struct {
	userID      uuid.UUID
	sessionID   uuid.UUID
	signedInAt  time.Time
	roles       []Role
	permissions []Permission
	verified    bool
}

func UserIDFrom(ctx context.Context) (uuid.UUID, bool) {
	p, ok := ctx.Value(principalKey{}).(principal)
	return p.userID, ok
}

func ViewerIDFrom(ctx context.Context) *uuid.UUID {
	p, ok := ctx.Value(principalKey{}).(principal)
	if !ok {
		return nil
	}
	return &p.userID
}

func SessionIDFrom(ctx context.Context) (uuid.UUID, bool) {
	p, ok := ctx.Value(principalKey{}).(principal)
	return p.sessionID, ok
}

func SignedInAt(ctx context.Context) (time.Time, bool) {
	p, ok := ctx.Value(principalKey{}).(principal)
	return p.signedInAt, ok
}

func RolesFrom(ctx context.Context) ([]Role, bool) {
	p, ok := ctx.Value(principalKey{}).(principal)
	return p.roles, ok
}

func PermissionsFrom(ctx context.Context) ([]Permission, bool) {
	p, ok := ctx.Value(principalKey{}).(principal)
	return p.permissions, ok
}

type guard struct {
	sessions   sessionStore
	sessionTTL time.Duration
	now        func() time.Time
}

var _ sessionStore = (*SessionRepository)(nil)

type sessionStore interface {
	GetActiveSessionByHash(ctx context.Context, tokenHash []byte) (*Session, error)
	ExtendSession(ctx context.Context, id uuid.UUID, expiresAt time.Time) error
}

func (m Module) Guard(api huma.API) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if !bearerSecured(ctx.Operation()) {
			next(ctx)
			return
		}
		header := ctx.Header("Authorization")
		if header == "" && sessionOptional(ctx.Operation()) {
			next(ctx)
			return
		}

		p, err := m.guard.authenticate(ctx.Context(), header)
		if err != nil {
			status, _ := errorResponses.Lookup(err)
			_ = huma.WriteErr(api, ctx, status, "authenticate session", err)
			return
		}
		if err := p.authorize(requiredPermissions(ctx.Operation())); err != nil {
			status, _ := errorResponses.Lookup(err)
			_ = huma.WriteErr(api, ctx, status, "authorize permission", err)
			return
		}
		if err := p.checkVerified(ctx.Operation()); err != nil {
			writeError(api, ctx, err)
			return
		}
		telemetry.SetUserID(ctx.Context(), p.userID)
		next(huma.WithValue(ctx, principalKey{}, p))
	}
}

func bearerSecured(op *huma.Operation) bool {
	if op == nil {
		return false
	}
	return slices.ContainsFunc(op.Security, func(req map[string][]string) bool {
		_, ok := req[httpapi.BearerAuth]
		return ok
	})
}

const permissionsMetadata = "permissions"

func requiredPermissions(op *huma.Operation) []string {
	permissions, _ := op.Metadata[permissionsMetadata].([]string)
	return permissions
}

func sessionOptional(op *huma.Operation) bool {
	return slices.ContainsFunc(op.Security, func(req map[string][]string) bool { return len(req) == 0 })
}

func (g *guard) authenticate(ctx context.Context, header string) (principal, error) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return principal{}, ErrInvalidTokenString
	}
	hash, err := HashTokenString(token)
	if err != nil {
		return principal{}, fmt.Errorf("%w: %w", ErrInvalidTokenString, err)
	}

	s, err := g.sessions.GetActiveSessionByHash(ctx, hash[:])
	if err != nil {
		return principal{}, err
	}

	now := g.now()
	if s.ExpiresAt.Sub(now) < g.sessionTTL/2 {
		if err := g.sessions.ExtendSession(ctx, s.ID, now.Add(g.sessionTTL)); err != nil && !errors.Is(err, context.Canceled) {
			slog.WarnContext(ctx, "extend session", slog.Any("error", err))
		}
	}

	return principal{userID: s.UserID, sessionID: s.ID, signedInAt: s.CreatedAt, roles: s.Roles, permissions: sessionPermissions(s.Roles, s.Permissions), verified: s.Verified}, nil
}

var bearerSecurity = []map[string][]string{{httpapi.BearerAuth: {}}}

func Authenticated(op huma.Operation) huma.Operation {
	op.Security = bearerSecurity
	if !slices.Contains(op.Errors, http.StatusUnauthorized) {
		op.Errors = append(slices.Clone(op.Errors), http.StatusUnauthorized)
	}
	if requiresVerification(&op) {
		op = addForbidden(op)
	}
	return op
}

var optionalBearerSecurity = []map[string][]string{{}, {httpapi.BearerAuth: {}}}

func Optional(op huma.Operation) huma.Operation {
	op = Authenticated(op)
	op.Security = optionalBearerSecurity
	return op
}

// Authorized lets only holders of one of the permissions call the operation. The spec shows them in
// x-permissions rather than as bearer scopes, which named roles before and which clients never send.
func Authorized(op huma.Operation, permissions ...Permission) huma.Operation {
	op = Authenticated(op)
	names := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		names = append(names, string(permission))
	}
	op.Metadata = maps.Clone(op.Metadata)
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[permissionsMetadata] = names
	op.Extensions = maps.Clone(op.Extensions)
	if op.Extensions == nil {
		op.Extensions = map[string]any{}
	}
	op.Extensions["x-permissions"] = names
	return addForbidden(op)
}

// writeError keeps the module's error code, which huma.WriteErr replaces with one derived from the status.
func writeError(api huma.API, ctx huma.Context, err error) {
	status, _ := errorResponses.Lookup(err)
	body, terr := api.Transform(ctx, strconv.Itoa(status), errorResponses.Error(err))
	if terr != nil {
		_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "transform error", terr)
		return
	}
	ctx.SetHeader("Content-Type", "application/json")
	ctx.SetStatus(status)
	_ = api.Marshal(ctx.BodyWriter(), "application/json", body)
}
