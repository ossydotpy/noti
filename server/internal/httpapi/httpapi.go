package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/adminui"
	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/inapp"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/ratelimit"
	"github.com/ossydotpy/noti/server/internal/store"
)

type RateLimits struct {
	MintPerMin    int
	RefreshPerMin int
	FeedPerMin    int
	SendPerMin    int
}

type RouterDeps struct {
	Pool        *pgxpool.Pool
	Queries     *store.Queries
	RiverClient *river.Client[pgx.Tx]
	Registry    *providers.Registry
	SATSecret   string
	IsDev       bool
	RateLimits  RateLimits
	Logger      *slog.Logger
}

type contextKey string

const (
	projectIDContextKey        contextKey = "project_id"
	apiKeyIDContextKey         contextKey = "api_key_id"
	subscriberContextKey       contextKey = "subscriber"
	clientIPContextKey         contextKey = "client_ip"
	userAgentContextKey        contextKey = "user_agent"
	requestIDContextKey        contextKey = "request_id"
	requestLogFieldsContextKey contextKey = "request_log_fields"
)

const requestIDHeader = "X-Request-Id"

type requestLogFields struct {
	projectID pgtype.UUID
	apiKeyID  pgtype.UUID
}

func RequestIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(requestIDContextKey).(string)
	return value
}

func requestLogFieldsFromContext(ctx context.Context) (*requestLogFields, bool) {
	value, ok := ctx.Value(requestLogFieldsContextKey).(*requestLogFields)
	return value, ok
}

func withPrincipalContext(ctx context.Context, projectID pgtype.UUID, apiKeyID pgtype.UUID) context.Context {
	ctx = context.WithValue(ctx, projectIDContextKey, projectID)
	if apiKeyID.Valid {
		ctx = context.WithValue(ctx, apiKeyIDContextKey, apiKeyID)
	}
	if fields, ok := requestLogFieldsFromContext(ctx); ok {
		fields.projectID = projectID
		fields.apiKeyID = apiKeyID
	}
	return ctx
}

func ProjectIDFromContext(ctx context.Context) (pgtype.UUID, bool) {
	value, ok := ctx.Value(projectIDContextKey).(pgtype.UUID)
	return value, ok
}

func APIKeyIDFromContext(ctx context.Context) (pgtype.UUID, bool) {
	value, ok := ctx.Value(apiKeyIDContextKey).(pgtype.UUID)
	return value, ok
}

func SubscriberFromContext(ctx context.Context) (store.Subscriber, bool) {
	value, ok := ctx.Value(subscriberContextKey).(store.Subscriber)
	return value, ok
}

func ClientIPFromContext(ctx context.Context) string {
	value, _ := ctx.Value(clientIPContextKey).(string)
	return value
}

func UserAgentFromContext(ctx context.Context) string {
	value, _ := ctx.Value(userAgentContextKey).(string)
	return value
}

func projectIDOrProblem(ctx context.Context) (pgtype.UUID, error) {
	projectID, ok := ProjectIDFromContext(ctx)
	if !ok {
		return pgtype.UUID{}, problem.New(http.StatusInternalServerError, "project context missing")
	}
	return projectID, nil
}

func subscriberOrProblem(ctx context.Context) (pgtype.UUID, store.Subscriber, error) {
	projectID, err := projectIDOrProblem(ctx)
	if err != nil {
		return pgtype.UUID{}, store.Subscriber{}, err
	}
	subscriber, ok := SubscriberFromContext(ctx)
	if !ok {
		return pgtype.UUID{}, store.Subscriber{}, problem.New(http.StatusInternalServerError, "subscriber context missing")
	}
	return projectID, subscriber, nil
}

func requestMetadataMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), clientIPContextKey, ratelimit.ClientIP(r))
		ctx = context.WithValue(ctx, userAgentContextKey, r.UserAgent())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func installObservability(router chi.Router, logger *slog.Logger) {
	router.Use(requestIDMiddleware)
	router.Use(observeRequests(logger))
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := usableRequestID(r.Header.Get(requestIDHeader))
		if requestID == "" {
			requestID = newRequestID()
		}
		w.Header().Set(requestIDHeader, requestID)
		ctx := context.WithValue(r.Context(), requestIDContextKey, requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func usableRequestID(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > 128 {
		return ""
	}
	for _, char := range trimmed {
		if char < 0x21 || char > 0x7e {
			return ""
		}
	}
	return trimmed
}

func newRequestID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(raw[:])
}

func probePath(path string) bool {
	return path == "/healthz" || path == "/readyz"
}

func levelForStatus(status int) slog.Level {
	if status >= http.StatusInternalServerError {
		return slog.LevelError
	}
	return slog.LevelInfo
}

func requestLogAttrs(r *http.Request, recorder *statusRecorder, fields *requestLogFields, started time.Time) []slog.Attr {
	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Int("status", recorder.statusCode()),
		slog.Int64("duration_ms", time.Since(started).Milliseconds()),
		slog.String("request_id", RequestIDFromContext(r.Context())),
	}
	if fields.projectID.Valid {
		attrs = append(attrs, slog.String("project_id", fields.projectID.String()))
	}
	if fields.apiKeyID.Valid {
		attrs = append(attrs, slog.String("api_key_id", fields.apiKeyID.String()))
	}
	return attrs
}

func observeRequests(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fields := &requestLogFields{}
			recorder := &statusRecorder{ResponseWriter: w}
			started := time.Now()
			ctx := context.WithValue(r.Context(), requestLogFieldsContextKey, fields)
			defer func() {
				recovered := recover()
				if recovered == nil && probePath(r.URL.Path) {
					return
				}
				if recovered != nil {
					if !recorder.wroteHeader {
						problem.Write(recorder, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
					}
					attrs := requestLogAttrs(r, recorder, fields, started)
					attrs = append(attrs, slog.Any("panic", recovered), slog.String("stack", string(debug.Stack())))
					logger.LogAttrs(ctx, slog.LevelError, "request panicked", attrs...)
					return
				}
				logger.LogAttrs(ctx, levelForStatus(recorder.statusCode()), "request completed", requestLogAttrs(r, recorder, fields, started)...)
			}()
			next.ServeHTTP(recorder, r.WithContext(ctx))
		})
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.wroteHeader = true
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}

func (r *statusRecorder) Flush() {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (r *statusRecorder) statusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

func writeRateLimited(w http.ResponseWriter, retryAfterSeconds int) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	problem.WriteCoded(w, http.StatusTooManyRequests, "too_many_requests", "too many requests")
}

func problemNotFound(w http.ResponseWriter, r *http.Request) {
	problem.Write(w, http.StatusNotFound, "route not found")
}

func problemMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	problem.Write(w, http.StatusMethodNotAllowed, "method not allowed")
}

func pathRateLimitMiddleware(allow func(string) (bool, int), method string, path string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != method || r.URL.Path != path {
				next.ServeHTTP(w, r)
				return
			}
			allowed, retryAfter := allow(ratelimit.ClientIP(r))
			if !allowed {
				writeRateLimited(w, retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func feedRateLimitMiddleware(limiter *ratelimit.Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retryAfter := limiter.Feed.Allow(ratelimit.ClientIP(r))
			if !allowed {
				writeRateLimited(w, retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func parseBearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	if token == "" || strings.Contains(token, " ") {
		return "", false
	}
	return token, true
}

func satMiddleware(service *inapp.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := parseBearerToken(r.Header.Get("Authorization"))
			if !ok {
				problem.WriteCoded(w, http.StatusUnauthorized, "invalid_token", "missing or malformed Authorization header")
				return
			}
			_, subscriber, err := service.VerifySAT(r.Context(), token)
			if errors.Is(err, inapp.ErrTokenExpired) {
				problem.WriteCoded(w, http.StatusUnauthorized, "token_expired", "token expired")
				return
			}
			if err != nil {
				problem.WriteCoded(w, http.StatusUnauthorized, "invalid_token", "invalid token")
				return
			}
			ctx := withPrincipalContext(r.Context(), subscriber.ProjectID, pgtype.UUID{})
			ctx = context.WithValue(ctx, subscriberContextKey, subscriber)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func normalizedRateLimits(limits RateLimits) RateLimits {
	if limits.MintPerMin <= 0 {
		limits.MintPerMin = 10
	}
	if limits.RefreshPerMin <= 0 {
		limits.RefreshPerMin = 30
	}
	if limits.FeedPerMin <= 0 {
		limits.FeedPerMin = 100
	}
	if limits.SendPerMin <= 0 {
		limits.SendPerMin = 600
	}
	return limits
}

func adminSendRateLimitMiddleware(bucket *ratelimit.Bucket) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isAdminSendPath(r.Method, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			identity, ok := adminIdentityFromContext(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			allowed, retryAfter := bucket.Allow("admin:" + identity.KeyID.String())
			if !allowed {
				writeRateLimited(w, retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func sendRateLimitMiddleware(bucket *ratelimit.Bucket) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isSendPath(r.Method, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			projectID, projectOK := ProjectIDFromContext(r.Context())
			apiKeyID, apiKeyOK := APIKeyIDFromContext(r.Context())
			if !projectOK || !apiKeyOK {
				next.ServeHTTP(w, r)
				return
			}
			allowed, retryAfter := bucket.Allow(projectID.String() + ":" + apiKeyID.String())
			if !allowed {
				writeRateLimited(w, retryAfter)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type apiKeyTouchTracker struct {
	mu        sync.Mutex
	lastTouch map[string]time.Time
}

func newAPIKeyTouchTracker() *apiKeyTouchTracker {
	return &apiKeyTouchTracker{lastTouch: map[string]time.Time{}}
}

func (t *apiKeyTouchTracker) shouldTouch(keyHash string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.lastTouch[keyHash]; ok && now.Sub(last) < time.Minute {
		return false
	}
	t.lastTouch[keyHash] = now
	return true
}

func apiKeyState(revokedAt pgtype.Timestamptz, expiresAt pgtype.Timestamptz, now time.Time) lifecycle.APIKeyState {
	var revoked *time.Time
	if revokedAt.Valid {
		revoked = &revokedAt.Time
	}
	var expires *time.Time
	if expiresAt.Valid {
		expires = &expiresAt.Time
	}
	return lifecycle.APIKeyStateFor(revoked, expires, now)
}

func apiKeyMiddleware(queries *store.Queries, touch *apiKeyTouchTracker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				problem.Write(w, http.StatusUnauthorized, "missing or malformed Authorization header")
				return
			}
			row, err := queries.GetAPIKeyByHash(r.Context(), apikey.Hash(token))
			if errors.Is(err, pgx.ErrNoRows) {
				problem.Write(w, http.StatusUnauthorized, "invalid API key")
				return
			}
			if err != nil {
				problem.Write(w, http.StatusServiceUnavailable, "database is not ready")
				return
			}
			now := time.Now().UTC()
			switch apiKeyState(row.RevokedAt, row.ExpiresAt, now) {
			case lifecycle.APIKeyRevoked:
				problem.Write(w, http.StatusUnauthorized, "API key revoked")
				return
			case lifecycle.APIKeyExpired:
				problem.Write(w, http.StatusUnauthorized, "API key expired")
				return
			}
			if touch.shouldTouch(row.KeyHash, now) {
				_ = queries.TouchAPIKeyLastUsed(r.Context(), store.TouchAPIKeyLastUsedParams{
					ID: row.ID,
					At: pgtype.Timestamptz{Time: now, Valid: true},
				})
			}
			ctx := withPrincipalContext(r.Context(), row.ProjectID, row.ID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(header string) (string, bool) {
	token, ok := parseBearerToken(header)
	if !ok || !strings.HasPrefix(token, apikey.LivePrefix) {
		return "", false
	}
	return token, true
}

func NewRouter(deps RouterDeps) http.Handler {
	pool := deps.Pool
	queries := deps.Queries
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	limits := normalizedRateLimits(deps.RateLimits)
	limiter := ratelimit.NewLimiter(limits.MintPerMin, limits.RefreshPerMin, limits.FeedPerMin)
	sendBucket := ratelimit.NewBucket(limits.SendPerMin)
	tokenService := inapp.NewService(queries, deps.SATSecret)
	problem.Install()
	router := chi.NewRouter()
	installObservability(router, logger)
	router.NotFound(problemNotFound)
	router.MethodNotAllowed(problemMethodNotAllowed)
	router.Use(requestMetadataMiddleware)
	router.Use(pathRateLimitMiddleware(limiter.Refresh.Allow, http.MethodPost, "/api/v1/in-app/sessions/refresh"))
	loginBucket := ratelimit.NewBucket(10)
	router.Use(pathRateLimitMiddleware(loginBucket.Allow, http.MethodPost, "/api/v1/admin/session/login"))

	router.Group(func(r chi.Router) {
		r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		})
		r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			if err := pool.Ping(ctx); err != nil {
				problem.Write(w, http.StatusServiceUnavailable, "database is not ready")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		})
	})

	var protected chi.Router
	touch := newAPIKeyTouchTracker()
	router.Group(func(r chi.Router) {
		r.Use(apiKeyMiddleware(queries, touch))
		r.Use(pathRateLimitMiddleware(limiter.Mint.Allow, http.MethodPost, "/api/v1/in-app/sessions"))
		r.Use(idempotencyMiddleware(queries))
		r.Use(sendRateLimitMiddleware(sendBucket))
		protected = r
	})

	var satGroup chi.Router
	router.Group(func(r chi.Router) {
		r.Use(satMiddleware(tokenService))
		r.Use(feedRateLimitMiddleware(limiter))
		satGroup = r
	})

	sessionService := controlplane.NewSessionService(deps.SATSecret)
	adminTouch := newAPIKeyTouchTracker()
	adminAuthenticated := func(r chi.Router) {
		r.Use(adminAuthMiddleware(queries, sessionService, adminTouch))
		r.Use(adminCSRFMiddleware)
	}
	var adminSessionGroup chi.Router
	router.Group(func(r chi.Router) {
		adminAuthenticated(r)
		adminSessionGroup = r
	})
	adminSendBucket := ratelimit.NewBucket(limits.SendPerMin)
	var adminConfigGroup chi.Router
	router.Group(func(r chi.Router) {
		adminAuthenticated(r)
		r.Use(adminScopeMiddleware)
		adminConfigGroup = r
	})
	var adminReadGroup chi.Router
	router.Group(func(r chi.Router) {
		adminAuthenticated(r)
		adminReadGroup = r
	})
	var adminSendGroup chi.Router
	router.Group(func(r chi.Router) {
		adminAuthenticated(r)
		r.Use(adminSendScopeMiddleware)
		r.Use(adminIdempotencyMiddleware(queries))
		r.Use(adminSendRateLimitMiddleware(adminSendBucket))
		adminSendGroup = r
	})

	uiHandler := adminui.Handler()
	router.Get("/admin", uiHandler.ServeHTTP)
	router.Get("/admin/*", uiHandler.ServeHTTP)

	baseConfig := huma.DefaultConfig("noti", "1.0.0")
	baseConfig.CreateHooks = nil
	baseConfig.Transformers = nil
	protectedConfig := baseConfig
	protectedConfig.OpenAPIPath = ""
	protectedConfig.DocsPath = ""
	protectedConfig.SchemasPath = ""
	satConfig := baseConfig
	satConfig.OpenAPIPath = ""
	satConfig.DocsPath = ""
	satConfig.SchemasPath = ""
	adminConfig := baseConfig
	adminConfig.OpenAPIPath = ""
	adminConfig.DocsPath = ""
	adminConfig.SchemasPath = ""
	publicConfig := baseConfig
	publicAPI := humachi.New(router, publicConfig)
	api := humachi.New(protected, protectedConfig)
	satAPI := humachi.New(satGroup, satConfig)
	adminConfigAPI := humachi.New(adminConfigGroup, adminConfig)
	adminReadAPI := humachi.New(adminReadGroup, adminConfig)
	adminSendAPI := humachi.New(adminSendGroup, adminConfig)
	adminSessionAPI := humachi.New(adminSessionGroup, adminConfig)
	registerAdminSessionHandlers(publicAPI, adminSessionAPI, deps, sessionService)
	registerAdminResourceHandlers(adminConfigAPI, deps)
	registerAdminSendHandlers(adminSendAPI, deps)
	registerAdminPreviewHandlers(adminSendAPI, deps)
	registerAdminNotificationActivityHandlers(adminReadAPI, deps)
	registerAdminNotificationBatchHandlers(adminReadAPI, deps)
	registerAdminBroadcastHandlers(adminSendAPI, adminReadAPI, deps)
	registerSubscriberHandlers(api, deps)
	registerDeviceHandlers(api, deps)
	registerNotificationHandlers(api, deps)
	registerBroadcastHandlers(api, deps)
	registerInAppSessionHandlers(api, deps, tokenService)
	registerRefreshSessionHandler(publicAPI, deps, tokenService)
	registerInAppHandlers(satAPI, deps)

	return router
}
