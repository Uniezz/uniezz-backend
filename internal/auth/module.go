// Package auth provides authentication and session management for the application. It supports multiple login methods, including USOS login for universities. The module handles user authentication, session creation, and token exchange.
package auth

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Uniezz/uniezz-backend/internal/config"
	"github.com/Uniezz/uniezz-backend/internal/database"
	"github.com/Uniezz/uniezz-backend/internal/jobs"
	"github.com/Uniezz/uniezz-backend/internal/ratelimit"
	"github.com/Uniezz/uniezz-backend/internal/usos"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UniversityImporter imports a university's programmes and professors from POL-on, inside the caller's transaction.
type UniversityImporter interface {
	ImportUniversity(ctx context.Context, id UniversityID) error
}

type Module struct {
	tx           database.Transactor
	universities *universityRepository
	logins       *logins
	usos         *usosLogin
	otp          *otpLogin
	guard        *guard
	roles        *roleRepository
	bans         *banRepository
	catalogue    UniversityImporter

	webRedirectURL    string
	mobileRedirectURL string
}

func New(pool *pgxpool.Pool, cfg *config.Config, sender otpSender, profiles ProfileInitializer, referrals ReferralRewarder, accounts AccountDeleter, catalogue UniversityImporter, runner *jobs.Runner) (Module, error) {
	clients, err := newUsosClients(cfg)
	if err != nil {
		return Module{}, err
	}

	db := database.New(pool)
	universities := newUniversityRepository(db)
	sessions := NewSessionRepository(db)
	logins := newLogins(db, NewUserRepository(db), sessions, newLoginCodeRepository(db), universities, defaultSessionTTL)
	logins.profiles = profiles
	logins.referrals = referrals
	logins.accounts = accounts
	providerHTTP := &http.Client{Timeout: providerHTTPTimeout}
	logins.identities = newIdentityRepository(db)
	logins.usosLinks = newUsosLinkRepository(db)
	logins.providers = newProviderVerifier(providerHTTP, cfg.GoogleClientIDs, cfg.AppleClientID)
	if logins.apple, err = newAppleClient(providerHTTP, cfg.AppleClientID, cfg.AppleTeamID, cfg.AppleKeyID, cfg.ApplePrivateKey); err != nil {
		return Module{}, fmt.Errorf("auth: %w", err)
	}

	m := Module{
		tx:           db,
		universities: universities,
		logins:       logins,
		usos:         newUsosLogin(clients, newUsosStateRepository(db), universities),
		otp: newOTPLogin(
			newOTPRequestRepository(db),
			universities,
			sender,
			ratelimit.New(pool, "otp-send", otpSendLimit, otpSendWindow),
			newOTPHasher([]byte(cfg.OTPHashKey)),
			cfg.OTPTestEmails,
		),
		guard:             &guard{sessions: sessions, sessionTTL: defaultSessionTTL, now: time.Now},
		roles:             newRoleRepository(db),
		bans:              newBanRepository(db),
		catalogue:         catalogue,
		webRedirectURL:    cfg.AppWebURL + "/auth/done",
		mobileRedirectURL: cfg.AppMobileScheme,
	}

	if err := jobs.Register(runner, m.forgetIdentities, jobs.Options{Timeout: forgetIdentitiesTimeout, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("auth: %w", err)
	}
	if err := jobs.Register(runner, m.deleteInactiveUnverified, jobs.Options{Timeout: deleteInactiveTimeout, MaxAttempts: 3}); err != nil {
		return Module{}, fmt.Errorf("auth: %w", err)
	}
	if err := jobs.Schedule(runner, "auth-forget-identities", ForgetIdentitiesArgs{}, forgetIdentitiesEvery); err != nil {
		return Module{}, fmt.Errorf("auth: %w", err)
	}
	if err := jobs.Schedule(runner, "auth-delete-inactive-unverified", DeleteInactiveUnverifiedArgs{}, deleteInactiveEvery); err != nil {
		return Module{}, fmt.Errorf("auth: %w", err)
	}
	return m, nil
}

func (m Module) Register(api huma.API) {
	usos := &usosHandler{
		usos:              m.usos,
		logins:            m.logins,
		webRedirectURL:    m.webRedirectURL,
		mobileRedirectURL: m.mobileRedirectURL,
	}
	sessions := &sessionHandler{logins: m.logins}
	universities := &universitiesHandler{auth: m}
	otp := &otpHandler{otp: m.otp, logins: m.logins}
	invites := &inviteCodeHandler{auth: m}
	providers := &providerHandler{logins: m.logins}
	verification := &verificationHandler{usos: m.usos, otp: m.otp, logins: m.logins}
	roles := &roleHandler{auth: m}

	huma.Register(api, usosStartOperation, usos.start)
	huma.Register(api, usosCallbackOperation, usos.callback)
	huma.Register(api, exchangeOperation, sessions.exchange)
	huma.Register(api, universitiesOperation, universities.getUniversities)
	huma.Register(api, getUniversityOperation, universities.getUniversity)
	huma.Register(api, createUniversityOperation, universities.createUniversity)
	huma.Register(api, replaceUniversityOperation, universities.replaceUniversity)
	huma.Register(api, otpRequestOperation, otp.request)
	huma.Register(api, otpVerifyOperation, otp.verify)
	huma.Register(api, googleLoginOperation, providers.logInWithGoogle)
	huma.Register(api, appleLoginOperation, providers.logInWithApple)
	huma.Register(api, appleNotificationOperation, providers.receiveAppleNotification)
	huma.Register(api, startMyUsosVerificationOperation, verification.startMyUsosVerification)
	huma.Register(api, confirmMyUsosVerificationOperation, verification.confirmMyUsosVerification)
	huma.Register(api, verifyMyStudentEmailOperation, verification.verifyMyStudentEmail)
	huma.Register(api, getMyLinkedLoginsOperation, verification.getMyLinkedLogins)
	huma.Register(api, linkMyGoogleAccountOperation, verification.linkMyGoogleAccount)
	huma.Register(api, linkMyAppleAccountOperation, verification.linkMyAppleAccount)
	huma.Register(api, listPermissionsOperation, roles.listPermissions)
	huma.Register(api, listRolesOperation, roles.listRoles)
	huma.Register(api, createRoleOperation, roles.createRole)
	huma.Register(api, getRoleOperation, roles.getRole)
	huma.Register(api, updateRoleOperation, roles.updateRole)
	huma.Register(api, deleteRoleOperation, roles.deleteRole)
	huma.Register(api, listRoleMembersOperation, roles.listRoleMembers)
	huma.Register(api, assignRoleOperation, roles.assignRole)
	huma.Register(api, unassignRoleOperation, roles.unassignRole)
	huma.Register(api, getMyInviteCodeOperation, invites.getMyInviteCode)
	huma.Register(api, redeemInviteOperation, invites.redeemInvite)
}

func newUsosClients(cfg *config.Config) (map[UniversityID]usosClient, error) {
	callbackURL := cfg.BackendPublicURL + "/auth/usos/callback"
	clients := make(map[UniversityID]usosClient)

	for id, creds := range cfg.UsosConfigs {
		if creds.ConsumerKey == "" || creds.ConsumerSecret == "" {
			return nil, fmt.Errorf("auth: missing USOS credentials for %s", id)
		}
		clients[UniversityID(id)] = usos.NewClient(creds.BaseURL, creds.ConsumerKey, creds.ConsumerSecret, callbackURL)
	}

	return clients, nil
}
