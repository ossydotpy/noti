// project key rejected by control-plane endpoints and admin key rejected by runtime endpoints with 401
// read-scoped credential cannot mutate via Bearer or cookie with 403
// cookie mutation without valid CSRF token fails 403 and Bearer mutation succeeds without CSRF header
// expired session cookie rejected 401 and pre-revocation cookie retains old scope until expiry
// login with wrong revoked or expired admin key fails 401 and rate-limited login returns 429 with Retry-After
// Authorization header takes precedence over session cookie
// provider test-send returns delivery result without creating subscriber notification or delivery rows
// no control-plane response contains provider secret value or key hash and raw project key appears only on creation
// project provider template topic and project-key CRUD through control plane API
// provider create rejects unset secret env var and invalid config with 422
// instance health returns status and doctor report
// bare admin UI handler returns 503 problem and unmatched admin API route returns 404 problem
// CLI admin create list revoke restores access after all admin keys revoked

package integration_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/ossydotpy/noti/server/internal/adminui"
	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/httpapi"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type capturingProvider struct {
	sent    providers.Message
	secrets map[string]string
	calls   int
}

func (p *capturingProvider) Key() string {
	return "capture"
}

func (p *capturingProvider) Channel() string {
	return "push"
}

func (p *capturingProvider) ConfigSchema() *jsonschema.Schema {
	return nil
}

func (p *capturingProvider) SchemaDocument() []byte {
	return nil
}

func (p *capturingProvider) Send(_ context.Context, msg providers.Message, _ json.RawMessage, secrets map[string]string) (providers.Result, error) {
	p.calls++
	p.sent = msg
	p.secrets = secrets
	return providers.Result{ExternalID: "ext-test-1"}, nil
}

func seedAdminKeyRow(t *testing.T, queries *store.Queries, name string, scope string, expiresAt pgtype.Timestamptz, revokedAt pgtype.Timestamptz) (string, store.AdminKey) {
	t.Helper()
	raw, hash, prefix, err := apikey.GenerateForPrefix(apikey.AdminPrefix)
	if err != nil {
		t.Fatalf("generate admin key %s: %v", name, err)
	}
	row, err := queries.CreateAdminKey(context.Background(), store.CreateAdminKeyParams{
		KeyHash:   hash,
		KeyPrefix: prefix,
		Name:      name,
		Scope:     scope,
		ExpiresAt: expiresAt,
		RevokedAt: revokedAt,
	})
	if err != nil {
		t.Fatalf("seed admin key %s: %v", name, err)
	}
	if len(prefix) != len(apikey.AdminPrefix)+4 {
		t.Fatalf("admin key prefix %q length %d, want %d", prefix, len(prefix), len(apikey.AdminPrefix)+4)
	}
	return raw, row
}

func adminLogin(t *testing.T, client *http.Client, baseURL string, rawKey string) (int, http.Header, []byte) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"api_key": rawKey})
	return doRequest(t, client, http.MethodPost, baseURL+"/api/v1/admin/session/login", "", body, nil)
}

func TestAdminControlPlane(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL, for example postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable")
	}
	t.Setenv("NOTI_SAT_SECRET", testSATSecret)
	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	defer cleanupDB()
	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	pool := mustPool(t, testDBURL)
	defer pool.Close()
	queries := store.New(pool)

	fullKey, fullRow := seedAdminKeyRow(t, queries, "gabriel-laptop", "full", pgtype.Timestamptz{}, pgtype.Timestamptz{})
	readKey, _ := seedAdminKeyRow(t, queries, "reader-device", "read", pgtype.Timestamptz{}, pgtype.Timestamptz{})
	now := time.Now().UTC()
	revokedKey, _ := seedAdminKeyRow(t, queries, "revoked-device", "full", pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true})
	expiredKey, _ := seedAdminKeyRow(t, queries, "expired-device", "full", pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}, pgtype.Timestamptz{})

	capture := &capturingProvider{}
	registry := providers.NewRegistry(capture, providers.NewExpoProvider())
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{SkipUnknownJobCheck: true})
	if err != nil {
		t.Fatalf("construct river client: %v", err)
	}
	newAdminServer := func(isDev bool) *httptest.Server {
		return httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{
			Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry,
			SATSecret: testSATSecret, IsDev: isDev,
			RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000},
		}))
	}
	server := newAdminServer(true)
	defer server.Close()
	client := &http.Client{Timeout: 10 * time.Second}

	var projectKeyRaw string
	var projectKeyHash string

	t.Run("instance health returns status and doctor report", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/instance/health", fullKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("instance health: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		statusReport := decodeObjectValue(t, decoded["status"])
		database := decodeObjectValue(t, statusReport["database"])
		if database["reachable"] != true {
			t.Fatalf("instance health database.reachable: got %v, want true (%s)", database["reachable"], body)
		}
		migrations := decodeObjectValue(t, statusReport["migrations"])
		if migrations["up_to_date"] != true {
			t.Fatalf("instance health migrations.up_to_date: got %v, want true (%s)", migrations["up_to_date"], body)
		}
		doctor := decodeObjectValue(t, decoded["doctor"])
		if doctor["ok"] != true {
			t.Fatalf("instance health doctor.ok: got %v, want true (%s)", doctor["ok"], body)
		}
	})

	t.Run("project key rejected by control-plane endpoints and admin key rejected by runtime endpoints with 401", func(t *testing.T) {
		_, keyProjectKey := seedProjectKey(t, queries, "Cross Project", "cross-project")
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", keyProjectKey, nil, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("project key to control plane: got status %d, want 401 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", fullKey, nil, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("admin key to runtime: got status %d, want 401 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", revokedKey, nil, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("revoked admin key: got status %d, want 401 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", expiredKey, nil, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("expired admin key: got status %d, want 401 (%s)", status, body)
		}
	})

	t.Run("project provider template topic and project-key CRUD through control plane API", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", fullKey, []byte(`{"slug":"crud-app","name":"CRUD App"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("create project: got status %d, want 201 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", fullKey, []byte(`{"slug":"crud-app","name":"Again"}`), nil)
		if status != http.StatusConflict {
			t.Fatalf("duplicate project: got status %d, want 409 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/admin/projects/crud-app", fullKey, []byte(`{"name":"CRUD Renamed"}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["name"] != "CRUD Renamed" {
			t.Fatalf("rename project: got status %d body %s, want 200 CRUD Renamed", status, body)
		}
		t.Setenv("NOTI_TEST_ADMIN_EXPO_SECRET", "sentinel-expo-secret-value")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/providers", fullKey, []byte(`{"type":"expo","name":"main","priority":1,"config":{},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_EXPO_SECRET"}}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("create provider: got status %d, want 201 (%s)", status, body)
		}
		if strings.Contains(string(body), "sentinel-expo-secret-value") {
			t.Fatalf("create provider response leaks secret value: %s", body)
		}
		provider := decodeObject(t, body)
		if decodeObjectValue(t, provider["secret_status"])["access_token"] != "set" {
			t.Fatalf("provider secret_status: got %v, want access_token set (%s)", provider["secret_status"], body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/crud-app/providers/expo/main", fullKey, []byte(`{"priority":5,"is_active":false,"config":{},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_EXPO_SECRET"}}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["priority"] != float64(5) {
			t.Fatalf("update provider: got status %d body %s, want 200 priority 5", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/crud-app/templates/welcome", fullKey, []byte(`{"channel":"*","description":"Welcome","content":{"title":"Hi","body":"Hello"},"variables":{"user_name":"Grace"}}`), nil)
		if status != http.StatusCreated || decodeObject(t, body)["version"] != float64(1) {
			t.Fatalf("create template: got status %d body %s, want 201 v1", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/crud-app/templates/welcome", fullKey, []byte(`{"channel":"*","description":"Welcome","content":{"title":"Hi","body":"Hello"},"variables":{"user_name":"Grace"}}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["version"] != float64(1) {
			t.Fatalf("identical template put: got status %d body %s, want 200 v1", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/crud-app/templates/welcome", fullKey, []byte(`{"channel":"*","description":"Welcome","content":{"title":"Hi","body":"Hello again"},"variables":{"user_name":"Grace"}}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["version"] != float64(2) {
			t.Fatalf("changed template put: got status %d body %s, want 200 v2", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/crud-app/templates/welcome", fullKey, []byte(`{"channel":"*","description":"New description","content":{"title":"Hi","body":"Hello again"},"variables":{"user_name":"Grace"}}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["version"] != float64(2) || decodeObject(t, body)["description"] != "New description" {
			t.Fatalf("description-only template put: got status %d body %s, want 200 v2 New description", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/crud-app/templates/feed_notice", fullKey, []byte(`{"channel":"in_app","content":{"title":"Hi","body":"Hello"}}`), nil)
		if status != http.StatusCreated || decodeObject(t, body)["channel"] != "in_app" {
			t.Fatalf("create in-app template: got status %d body %s, want 201 in_app", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/topics", fullKey, []byte(`{"name":"Announcements","description":"News"}`), nil)
		if status != http.StatusCreated || decodeObject(t, body)["slug"] != "announcements" {
			t.Fatalf("create topic: got status %d body %s, want 201 announcements", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/admin/projects/crud-app/topics/announcements", fullKey, []byte(`{"name":"News","description":"Product news"}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["name"] != "News" {
			t.Fatalf("update topic: got status %d body %s, want 200 News", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/admin/projects/crud-app/topics/announcements", fullKey, []byte(`{"description":"Desc only"}`), nil)
		if status != http.StatusOK || decodeObject(t, body)["name"] != "News" || decodeObject(t, body)["description"] != "Desc only" {
			t.Fatalf("description-only topic update: got status %d body %s, want 200 News Desc only", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/api-keys", fullKey, []byte(`{"name":"server-key"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("create project API key: got status %d, want 201 (%s)", status, body)
		}
		createdKey := decodeObject(t, body)
		projectKeyRaw = stringField(t, createdKey, "api_key")
		if !strings.HasPrefix(projectKeyRaw, "ns_live_") {
			t.Fatalf("created project API key %q does not start with ns_live_", projectKeyRaw)
		}
		prefix := stringField(t, createdKey, "key_prefix")
		projectRow := mustProjectIDForSlug(t, queries, "crud-app")
		stored, err := queries.ListAPIKeysByPrefix(context.Background(), store.ListAPIKeysByPrefixParams{ProjectID: projectRow, KeyPrefix: prefix})
		if err != nil || len(stored) != 1 {
			t.Fatalf("read stored created key: rows=%d err=%v", len(stored), err)
		}
		projectKeyHash = stored[0].KeyHash
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects/crud-app/api-keys", fullKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("list project API keys: got status %d, want 200 (%s)", status, body)
		}
		if strings.Contains(string(body), projectKeyRaw) || strings.Contains(string(body), projectKeyHash) || strings.Contains(string(body), "key_hash") {
			t.Fatalf("list project API keys leaks raw key or hash: %s", body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", projectKeyRaw, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("runtime with created project key: got status %d, want 200 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/admin/projects/crud-app/api-keys/"+prefix, fullKey, nil, nil)
		if status != http.StatusNoContent {
			t.Fatalf("revoke project API key: got status %d, want 204 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", projectKeyRaw, nil, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("runtime with revoked project key: got status %d, want 401 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/admin/projects/crud-app/providers/expo/main", fullKey, nil, nil)
		if status != http.StatusNoContent {
			t.Fatalf("delete provider: got status %d, want 204 (%s)", status, body)
		}
	})

	t.Run("provider create rejects unset secret env var and invalid config with 422", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/providers", fullKey, []byte(`{"type":"expo","name":"unset1","config":{},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_UNSET_SECRET_XYZ"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("unset secret provider: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["secret_env_refs"]; !present {
			t.Fatalf("unset secret provider: fields missing secret_env_refs (%s)", body)
		}
		t.Setenv("NOTI_TEST_ADMIN_EXPO_SECRET", "sentinel-expo-secret-value")
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/providers", fullKey, []byte(`{"type":"expo","name":"badcfg","config":{"endpoint":123},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_EXPO_SECRET"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("invalid config provider: got status %d, want 422 (%s)", status, body)
		}
		fields = problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["config"]; !present {
			t.Fatalf("invalid config provider: fields missing config (%s)", body)
		}
		if strings.Contains(string(body), "sentinel-expo-secret-value") {
			t.Fatalf("invalid config provider response leaks secret value: %s", body)
		}
	})

	t.Run("read-scoped credential cannot mutate via Bearer or cookie with 403", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", fullKey, []byte(`{"slug":"read-app","name":"Read App"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed read-app project: got status %d, want 201 (%s)", status, body)
		}
		t.Setenv("NOTI_TEST_ADMIN_READ_EXPO_SECRET", "sentinel-read-secret")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/read-app/providers", fullKey, []byte(`{"type":"expo","name":"push-main","config":{},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_READ_EXPO_SECRET"}}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed read-app provider: got status %d, want 201 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPut, server.URL+"/api/v1/admin/projects/read-app/templates/welcome", fullKey, []byte(`{"channel":"*","content":{"body":"Hello"}}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed read-app template: got status %d, want 201 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/read-app/topics", fullKey, []byte(`{"name":"Announcements"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed read-app topic: got status %d, want 201 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/read-app/api-keys", fullKey, []byte(`{"name":"reader-key"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed read-app project key: got status %d, want 201 (%s)", status, body)
		}
		prefix := stringField(t, decodeObject(t, body), "key_prefix")
		t.Setenv("NOTI_TEST_ADMIN_READ_CAPTURE_SECRET", "sentinel-read-capture")
		insertProvider(t, pool, mustProjectIDForSlug(t, queries, "read-app"), "capture", "push-test", "push", `{}`, `{"api_key":"NOTI_TEST_ADMIN_READ_CAPTURE_SECRET"}`)

		mutations := []struct {
			label  string
			method string
			path   string
			body   []byte
		}{
			{"create project", http.MethodPost, "/api/v1/admin/projects", []byte(`{"slug":"read-new","name":"Nope"}`)},
			{"rename project", http.MethodPatch, "/api/v1/admin/projects/read-app", []byte(`{"name":"Nope"}`)},
			{"create provider", http.MethodPost, "/api/v1/admin/projects/read-app/providers", []byte(`{"type":"expo","name":"nope","config":{},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_READ_EXPO_SECRET"}}`)},
			{"update provider", http.MethodPut, "/api/v1/admin/projects/read-app/providers/expo/push-main", []byte(`{"priority":9,"config":{},"secret_env_refs":{"access_token":"NOTI_TEST_ADMIN_READ_EXPO_SECRET"}}`)},
			{"delete provider", http.MethodDelete, "/api/v1/admin/projects/read-app/providers/capture/push-test", nil},
			{"put template", http.MethodPut, "/api/v1/admin/projects/read-app/templates/welcome", []byte(`{"channel":"*","content":{"body":"Nope"}}`)},
			{"create topic", http.MethodPost, "/api/v1/admin/projects/read-app/topics", []byte(`{"name":"Nope"}`)},
			{"update topic", http.MethodPatch, "/api/v1/admin/projects/read-app/topics/announcements", []byte(`{"name":"Nope"}`)},
			{"create project API key", http.MethodPost, "/api/v1/admin/projects/read-app/api-keys", []byte(`{"name":"nope"}`)},
			{"revoke project API key", http.MethodDelete, "/api/v1/admin/projects/read-app/api-keys/" + prefix, nil},
			{"provider test-send", http.MethodPost, "/api/v1/admin/projects/read-app/providers/capture/push-test/test-send", []byte(`{"to":"x","body":"y"}`)},
		}

		loginStatus, loginHeader, loginBody := adminLogin(t, client, server.URL, readKey)
		if loginStatus != http.StatusOK {
			t.Fatalf("read login: got status %d, want 200 (%s)", loginStatus, loginBody)
		}
		cookie := sessionCookieHeader(t, loginHeader)
		csrf := stringField(t, decodeObject(t, loginBody), "csrf_token")

		for _, mutation := range mutations {
			status, _, body = doRequest(t, client, mutation.method, server.URL+mutation.path, readKey, mutation.body, nil)
			if status != http.StatusForbidden {
				t.Fatalf("read bearer %s: got status %d, want 403 (%s)", mutation.label, status, body)
			}
			status, _, body = doRequest(t, client, mutation.method, server.URL+mutation.path, "", mutation.body, map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
			if status != http.StatusForbidden {
				t.Fatalf("read cookie %s: got status %d, want 403 (%s)", mutation.label, status, body)
			}
		}

		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("read bearer list projects: got status %d, want 200 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/session/logout", "", []byte(`{}`), map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
		if status != http.StatusNoContent {
			t.Fatalf("read cookie logout: got status %d, want 204 (%s)", status, body)
		}
	})

	t.Run("cookie mutation without valid CSRF token fails 403 and Bearer mutation succeeds without CSRF header", func(t *testing.T) {
		status, header, body := adminLogin(t, client, server.URL, fullKey)
		if status != http.StatusOK {
			t.Fatalf("full login: got status %d, want 200 (%s)", status, body)
		}
		cookieHeader := header.Get("Set-Cookie")
		if !strings.Contains(cookieHeader, "HttpOnly") || !strings.Contains(cookieHeader, "SameSite=Lax") {
			t.Fatalf("login Set-Cookie %q missing HttpOnly or SameSite=Lax", cookieHeader)
		}
		if strings.Contains(cookieHeader, "Secure") {
			t.Fatalf("login Set-Cookie %q has Secure in dev server", cookieHeader)
		}
		cookie := sessionCookieHeader(t, header)
		csrf := stringField(t, decodeObject(t, body), "csrf_token")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", "", []byte(`{"slug":"csrf-app","name":"CSRF App"}`), map[string]string{"Cookie": cookie})
		if status != http.StatusForbidden {
			t.Fatalf("cookie mutation without CSRF: got status %d, want 403 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", "", []byte(`{"slug":"csrf-app","name":"CSRF App"}`), map[string]string{"Cookie": cookie, "X-CSRF-Token": "bogus-token"})
		if status != http.StatusForbidden {
			t.Fatalf("cookie mutation with bogus CSRF: got status %d, want 403 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", fullKey, []byte(`{"slug":"csrf-app","name":"CSRF App"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("bearer mutation without CSRF: got status %d, want 201 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/session/whoami", "", nil, map[string]string{"Cookie": cookie})
		if status != http.StatusOK || decodeObject(t, body)["csrf_token"] != csrf {
			t.Fatalf("cookie whoami: got status %d body %s, want 200 with csrf token", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/session/whoami", fullKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("bearer whoami: got status %d, want 200 (%s)", status, body)
		}
		if _, present := decodeObject(t, body)["csrf_token"]; present {
			t.Fatalf("bearer whoami carries csrf_token: %s", body)
		}
		prodServer := newAdminServer(false)
		defer prodServer.Close()
		status, header, body = adminLogin(t, client, prodServer.URL, fullKey)
		if status != http.StatusOK {
			t.Fatalf("prod login: got status %d, want 200 (%s)", status, body)
		}
		if !strings.Contains(header.Get("Set-Cookie"), "Secure") {
			t.Fatalf("prod login Set-Cookie %q missing Secure", header.Get("Set-Cookie"))
		}
	})

	t.Run("Authorization header takes precedence over session cookie", func(t *testing.T) {
		status, header, body := adminLogin(t, client, server.URL, fullKey)
		if status != http.StatusOK {
			t.Fatalf("precedence login: got status %d, want 200 (%s)", status, body)
		}
		cookie := sessionCookieHeader(t, header)
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/session/whoami", readKey, nil, map[string]string{"Cookie": cookie})
		if status != http.StatusOK || decodeObject(t, body)["scope"] != "read" {
			t.Fatalf("bearer-over-cookie whoami: got status %d body %s, want 200 read scope", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/session/whoami", revokedKey, nil, map[string]string{"Cookie": cookie})
		if status != http.StatusUnauthorized {
			t.Fatalf("invalid bearer over valid cookie: got status %d, want 401 (%s)", status, body)
		}
	})

	t.Run("expired session cookie rejected 401 and pre-revocation cookie retains old scope until expiry", func(t *testing.T) {
		mac := hmac.New(sha256.New, []byte(testSATSecret))
		mac.Write([]byte("noti-admin-session"))
		claims := jwt.MapClaims{
			"sub":        fullRow.ID.String(),
			"aud":        "admin",
			"iss":        "noti",
			"iat":        time.Now().Add(-3 * time.Hour).Unix(),
			"exp":        time.Now().Add(-time.Hour).Unix(),
			"scope":      "full",
			"csrf_token": "expired-csrf-token",
			"name":       fullRow.Name,
			"prefix":     fullRow.KeyPrefix,
			"type":       "admin_session",
		}
		expiredToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(mac.Sum(nil))
		if err != nil {
			t.Fatalf("sign expired session: %v", err)
		}
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", "", nil, map[string]string{"Cookie": "noti_admin_session=" + expiredToken})
		if status != http.StatusUnauthorized {
			t.Fatalf("expired session cookie: got status %d, want 401 (%s)", status, body)
		}
		lagKey, lagRow := seedAdminKeyRow(t, queries, "lag-device", "full", pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, header, body := adminLogin(t, client, server.URL, lagKey)
		if status != http.StatusOK {
			t.Fatalf("lag login: got status %d, want 200 (%s)", status, body)
		}
		cookie := sessionCookieHeader(t, header)
		csrf := stringField(t, decodeObject(t, body), "csrf_token")
		if _, err := queries.RevokeAdminKeyByID(context.Background(), lagRow.ID); err != nil {
			t.Fatalf("revoke lag key: %v", err)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", lagKey, nil, nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("revoked lag bearer: got status %d, want 401 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/projects", "", nil, map[string]string{"Cookie": cookie})
		if status != http.StatusOK {
			t.Fatalf("pre-revocation cookie read: got status %d, want 200 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects", "", []byte(`{"slug":"lag-app","name":"Lag App"}`), map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
		if status != http.StatusCreated {
			t.Fatalf("pre-revocation cookie retains full scope: got status %d, want 201 (%s)", status, body)
		}
	})

	t.Run("login with wrong revoked or expired admin key fails 401 and rate-limited login returns 429 with Retry-After", func(t *testing.T) {
		unknown, _, _, err := apikey.GenerateForPrefix(apikey.AdminPrefix)
		if err != nil {
			t.Fatalf("generate unknown admin key: %v", err)
		}
		for label, key := range map[string]string{"wrong": unknown, "revoked": revokedKey, "expired": expiredKey} {
			status, _, body := adminLogin(t, client, server.URL, key)
			if status != http.StatusUnauthorized {
				t.Fatalf("%s admin login: got status %d, want 401 (%s)", label, status, body)
			}
		}
		limitedServer := newAdminServer(true)
		defer limitedServer.Close()
		for attempt := 0; attempt < 10; attempt++ {
			status, _, _ := adminLogin(t, client, limitedServer.URL, unknown)
			if status != http.StatusUnauthorized {
				t.Fatalf("rate limit attempt %d: got status %d, want 401", attempt+1, status)
			}
		}
		status, header, body := adminLogin(t, client, limitedServer.URL, unknown)
		if status != http.StatusTooManyRequests {
			t.Fatalf("rate limited login: got status %d, want 429 (%s)", status, body)
		}
		if header.Get("Retry-After") == "" {
			t.Fatalf("rate limited login missing Retry-After header (%s)", body)
		}
	})

	t.Run("provider test-send returns delivery result without creating subscriber notification or delivery rows", func(t *testing.T) {
		projectRow := mustProjectIDForSlug(t, queries, "crud-app")
		t.Setenv("NOTI_TEST_ADMIN_CAPTURE_SECRET", "sentinel-capture-secret-value")
		insertProvider(t, pool, projectRow, "capture", "test-push", "push", `{}`, `{"api_key":"NOTI_TEST_ADMIN_CAPTURE_SECRET"}`)
		var subscribersBefore, notificationsBefore, deliveriesBefore int
		if err := pool.QueryRow(context.Background(), "SELECT (SELECT count(*) FROM subscribers), (SELECT count(*) FROM notifications), (SELECT count(*) FROM deliveries)").Scan(&subscribersBefore, &notificationsBefore, &deliveriesBefore); err != nil {
			t.Fatalf("count rows before test-send: %v", err)
		}
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/providers/capture/test-push/test-send", fullKey, []byte(`{"to":"ExponentPushToken[test]","title":"Test title","body":"Test body","data":{"k":"v"}}`), nil)
		if status != http.StatusOK {
			t.Fatalf("provider test-send: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["external_id"] != "ext-test-1" || decoded["status"] != "sent" {
			t.Fatalf("provider test-send result: got %s, want sent ext-test-1", body)
		}
		if strings.Contains(string(body), "sentinel-capture-secret-value") {
			t.Fatalf("provider test-send response leaks secret value: %s", body)
		}
		if capture.calls != 1 {
			t.Fatalf("capture provider calls: got %d, want 1", capture.calls)
		}
		if capture.sent.To != "ExponentPushToken[test]" || capture.sent.Title != "Test title" || capture.sent.Body != "Test body" || capture.sent.Data["k"] != "v" {
			t.Fatalf("capture provider message: got %+v", capture.sent)
		}
		if capture.secrets["api_key"] != "sentinel-capture-secret-value" {
			t.Fatalf("capture provider secrets not resolved from env refs: %v", capture.secrets)
		}
		var subscribersAfter, notificationsAfter, deliveriesAfter int
		if err := pool.QueryRow(context.Background(), "SELECT (SELECT count(*) FROM subscribers), (SELECT count(*) FROM notifications), (SELECT count(*) FROM deliveries)").Scan(&subscribersAfter, &notificationsAfter, &deliveriesAfter); err != nil {
			t.Fatalf("count rows after test-send: %v", err)
		}
		if subscribersAfter != subscribersBefore || notificationsAfter != notificationsBefore || deliveriesAfter != deliveriesBefore {
			t.Fatalf("test-send created rows: before sub=%d notif=%d deliv=%d after sub=%d notif=%d deliv=%d", subscribersBefore, notificationsBefore, deliveriesBefore, subscribersAfter, notificationsAfter, deliveriesAfter)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/admin/projects/crud-app/providers/capture/test-push/test-send", readKey, []byte(`{"to":"x","body":"y"}`), nil)
		if status != http.StatusForbidden {
			t.Fatalf("read-scoped test-send: got status %d, want 403 (%s)", status, body)
		}
	})

	t.Run("bare admin UI handler returns 503 problem and unmatched admin API route returns 404 problem", func(t *testing.T) {
		bare := httptest.NewServer(adminui.NewHandler(fstest.MapFS{}))
		defer bare.Close()
		resp, err := client.Get(bare.URL + "/admin")
		if err != nil {
			t.Fatalf("bare admin handler request: %v", err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("bare admin route: got status %d, want 503 (%s)", resp.StatusCode, body)
		}
		if !strings.Contains(string(body), "application/problem+json") && !strings.Contains(resp.Header.Get("Content-Type"), "application/problem+json") {
			t.Fatalf("bare admin route content type %q is not problem+json (%s)", resp.Header.Get("Content-Type"), body)
		}
		withIndex := httptest.NewServer(adminui.NewHandler(fstest.MapFS{"index.html": {Data: []byte("<html><body>admin-spa-shell</body></html>")}}))
		defer withIndex.Close()
		resp, err = client.Get(withIndex.URL + "/admin/some/route")
		if err != nil {
			t.Fatalf("admin SPA fallback request: %v", err)
		}
		body, _ = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "admin-spa-shell") {
			t.Fatalf("admin SPA fallback: got status %d body %s, want 200 shell", resp.StatusCode, body)
		}
		resp, err = client.Get(withIndex.URL + "/admin/assets/gone.js")
		if err != nil {
			t.Fatalf("admin missing asset request: %v", err)
		}
		body, _ = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("admin missing asset: got status %d, want 404 (%s)", resp.StatusCode, body)
		}
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/admin/nope", fullKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("unmatched admin API route: got status %d, want 404 (%s)", status, body)
		}
		if strings.Contains(string(body), "admin-spa-shell") {
			t.Fatalf("unmatched admin API route returned SPA shell: %s", body)
		}
	})

	t.Run("CLI admin create list revoke restores access after all admin keys revoked", func(t *testing.T) {
		binary := buildBinary(t)
		rows, err := queries.ListAdminKeys(context.Background())
		if err != nil {
			t.Fatalf("list admin keys before break-glass: %v", err)
		}
		for _, row := range rows {
			_, _ = queries.RevokeAdminKeyByID(context.Background(), row.ID)
		}
		status, _, body := adminLogin(t, client, server.URL, fullKey)
		if status != http.StatusUnauthorized {
			t.Fatalf("login after revoking all keys: got status %d, want 401 (%s)", status, body)
		}
		created := resourceRunExpectSuccess(t, binary, testDBURL, nil, "admin", "create", "--name", "recovery-laptop", "--scope", "full")
		recovered := strings.TrimSpace(created.stdout)
		if !strings.HasPrefix(recovered, "ns_admin_") {
			t.Fatalf("admin create stdout %q does not look like a raw ns_admin_ key", recovered)
		}
		status, _, body = adminLogin(t, client, server.URL, recovered)
		if status != http.StatusOK {
			t.Fatalf("login with recovered key: got status %d, want 200 (%s)", status, body)
		}
		listed := resourceRunExpectSuccess(t, binary, testDBURL, nil, "admin", "list", "--json")
		if strings.Contains(listed.stdout, recovered) || strings.Contains(listed.stdout, "key_hash") {
			t.Fatalf("admin list leaks raw key or hash: %q", listed.stdout)
		}
		listRows := resourceParseJSONRows(t, listed.stdout)
		recoveryRow := resourceFindRow(listRows, "name", "recovery-laptop")
		if recoveryRow == nil {
			t.Fatalf("admin list --json missing recovery-laptop row: %q", listed.stdout)
		}
		prefix := fmt.Sprint(recoveryRow["key_prefix"])
		revoked := resourceRunExpectSuccess(t, binary, testDBURL, nil, "admin", "revoke", "--prefix", prefix)
		if !strings.Contains(revoked.stdout, "revoked "+prefix) {
			t.Fatalf("admin revoke stdout %q does not name revoked prefix", revoked.stdout)
		}
		status, _, body = adminLogin(t, client, server.URL, recovered)
		if status != http.StatusUnauthorized {
			t.Fatalf("login after CLI revoke: got status %d, want 401 (%s)", status, body)
		}
	})
}

func sessionCookieHeader(t *testing.T, header http.Header) string {
	t.Helper()
	for _, value := range header.Values("Set-Cookie") {
		if strings.HasPrefix(value, "noti_admin_session=") {
			parts := strings.Split(value, ";")
			return strings.TrimSpace(parts[0])
		}
	}
	t.Fatalf("missing noti_admin_session cookie in %v", header.Values("Set-Cookie"))
	return ""
}

func mustProjectIDForSlug(t *testing.T, queries *store.Queries, slug string) pgtype.UUID {
	t.Helper()
	project, err := queries.GetProjectBySlug(context.Background(), slug)
	if err != nil {
		t.Fatalf("get project %s: %v", slug, err)
	}
	return project.ID
}
