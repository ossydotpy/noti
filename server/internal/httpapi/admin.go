package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

const adminSessionCookieName = "noti_admin_session"

type adminIdentity struct {
	KeyID     pgtype.UUID
	Name      string
	Prefix    string
	Scope     string
	ViaCookie bool
	CSRFToken string
	ExpiresAt *time.Time
}

const adminIdentityContextKey contextKey = "admin_identity"

func adminIdentityFromContext(ctx context.Context) (adminIdentity, bool) {
	value, ok := ctx.Value(adminIdentityContextKey).(adminIdentity)
	return value, ok
}

func adminIdentityOrProblem(ctx context.Context) (adminIdentity, error) {
	identity, ok := adminIdentityFromContext(ctx)
	if !ok {
		return adminIdentity{}, problem.New(http.StatusInternalServerError, "admin context missing")
	}
	return identity, nil
}

func sessionCookieString(token string, expiresAt time.Time, isDev bool) string {
	cookie := &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(controlplane.AdminSessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   !isDev,
	}
	return cookie.String()
}

func clearSessionCookieString(isDev bool) string {
	cookie := &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   !isDev,
	}
	return cookie.String()
}

func verifyAdminKey(ctx context.Context, queries *store.Queries, rawKey string) (store.AdminKey, time.Time, error) {
	if !strings.HasPrefix(rawKey, apikey.AdminPrefix) {
		return store.AdminKey{}, time.Time{}, problem.New(http.StatusUnauthorized, "invalid admin key")
	}
	row, err := queries.GetAdminKeyByHash(ctx, apikey.Hash(rawKey))
	if errors.Is(err, pgx.ErrNoRows) {
		return store.AdminKey{}, time.Time{}, problem.New(http.StatusUnauthorized, "invalid admin key")
	}
	if err != nil {
		return store.AdminKey{}, time.Time{}, problem.New(http.StatusServiceUnavailable, "database is not ready")
	}
	now := time.Now().UTC()
	switch apiKeyState(row.RevokedAt, row.ExpiresAt, now) {
	case lifecycle.APIKeyRevoked:
		return store.AdminKey{}, time.Time{}, problem.New(http.StatusUnauthorized, "admin key revoked")
	case lifecycle.APIKeyExpired:
		return store.AdminKey{}, time.Time{}, problem.New(http.StatusUnauthorized, "admin key expired")
	}
	return row, now, nil
}

func adminAuthMiddleware(queries *store.Queries, sessions *controlplane.SessionService, touch *apiKeyTouchTracker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "" {
				token, ok := parseBearerToken(r.Header.Get("Authorization"))
				if !ok {
					problem.Write(w, http.StatusUnauthorized, "invalid admin key")
					return
				}
				row, now, err := verifyAdminKey(r.Context(), queries, token)
				if err != nil {
					var failure *problem.Problem
					if errors.As(err, &failure) {
						problem.Respond(w, failure)
						return
					}
					problem.Write(w, http.StatusInternalServerError, "failed to verify admin key")
					return
				}
				if touch.shouldTouch(row.KeyHash, now) {
					_ = queries.TouchAdminKeyLastUsed(r.Context(), store.TouchAdminKeyLastUsedParams{
						ID: row.ID,
						At: pgtype.Timestamptz{Time: now, Valid: true},
					})
				}
				identity := adminIdentity{
					KeyID:     row.ID,
					Name:      row.Name,
					Prefix:    row.KeyPrefix,
					Scope:     row.Scope,
					ViaCookie: false,
				}
				ctx := context.WithValue(r.Context(), adminIdentityContextKey, identity)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			cookie, err := r.Cookie(adminSessionCookieName)
			if err != nil || cookie.Value == "" {
				problem.Write(w, http.StatusUnauthorized, "missing admin credential")
				return
			}
			session, err := sessions.Verify(cookie.Value)
			if errors.Is(err, controlplane.ErrSessionExpired) {
				problem.Write(w, http.StatusUnauthorized, "admin session expired")
				return
			}
			if err != nil {
				problem.Write(w, http.StatusUnauthorized, "invalid admin session")
				return
			}
			expiresAt := session.ExpiresAt
			identity := adminIdentity{
				KeyID:     session.KeyID,
				Name:      session.Name,
				Prefix:    session.Prefix,
				Scope:     session.Scope,
				ViaCookie: true,
				CSRFToken: session.CSRFToken,
				ExpiresAt: &expiresAt,
			}
			ctx := context.WithValue(r.Context(), adminIdentityContextKey, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func adminCSRFMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		identity, ok := adminIdentityFromContext(r.Context())
		if !ok || !identity.ViaCookie {
			next.ServeHTTP(w, r)
			return
		}
		provided := r.Header.Get("X-CSRF-Token")
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(identity.CSRFToken)) != 1 {
			problem.Write(w, http.StatusForbidden, "invalid CSRF token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func adminScopeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		identity, ok := adminIdentityFromContext(r.Context())
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if identity.Scope != controlplane.AdminScopeFull {
			problem.Write(w, http.StatusForbidden, "this admin key cannot change configuration")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func adminSendScopeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		identity, ok := adminIdentityFromContext(r.Context())
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if identity.Scope == controlplane.AdminScopeRead {
			problem.Write(w, http.StatusForbidden, "this admin key cannot send")
			return
		}
		next.ServeHTTP(w, r)
	})
}
