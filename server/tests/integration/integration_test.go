// NOTI_TEST_DATABASE_URL unset fails the suite instead of running against a guessed database
// throwaway database creation or migration failure aborts the suite before any subtest runs
package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/ossydotpy/noti/server/internal/apikey"
	"github.com/ossydotpy/noti/server/internal/httpapi"
	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type seededKeys struct {
	valid     string
	revoked   string
	expired   string
	unknown   string
	projectID pgtype.UUID
}

const welcomeTemplateID = "11111111-1111-1111-1111-111111111111"
const smsOnlyTemplateID = "22222222-2222-2222-2222-222222222222"
const validationWelcomeTemplateID = "33333333-3333-3333-3333-333333333333"
const validationSMSOnlyTemplateID = "44444444-4444-4444-4444-444444444444"
const defaultsTemplateID = "77777777-7777-7777-7777-777777777777"
const testSATSecret = "test-sat-secret-integration-only"

func TestIntegration(t *testing.T) {
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL, for example postgres://noti:noti@127.0.0.1:5432/noti?sslmode=disable")
	}

	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	defer cleanupDB()

	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migrations through noti migrate code path: %v", err)
	}

	pool := mustPool(t, testDBURL)
	defer pool.Close()
	queries := store.New(pool)
	keys := seedAPIKeys(t, pool, queries)
	_, otherKey := seedProjectKey(t, queries, "Other Project", "other-project")
	listProjectID, listKey := seedProjectKey(t, queries, "List Project", "list-project")
	validationProjectID, validationKey := seedProjectKey(t, queries, "Validation Project", "validation-project")

	t.Setenv("NOTI_TEST_FAKE_SECRET", "fake-secret-value")
	registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"), providers.NewFakeProvider("fake-sms", "sms"), providers.NewExpoProvider())
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{SkipUnknownJobCheck: true})
	if err != nil {
		t.Fatalf("construct river client: %v", err)
	}
	server := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000}}))
	defer server.Close()
	client := &http.Client{Timeout: 10 * time.Second}

	deadPool := mustPool(t, "postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable&connect_timeout=2")
	defer deadPool.Close()
	deadRiverClient, err := river.NewClient(riverpgxv5.New(deadPool), &river.Config{SkipUnknownJobCheck: true})
	if err != nil {
		t.Fatalf("construct dead river client: %v", err)
	}
	deadServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: deadPool, Queries: store.New(deadPool), RiverClient: deadRiverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000}}))
	defer deadServer.Close()

	insertProvider(t, pool, keys.projectID, "fake", "main-push", "push", `{}`, `{"api_key":"NOTI_TEST_FAKE_SECRET"}`)
	insertProvider(t, pool, keys.projectID, "fake-sms", "main-sms", "sms", `{}`, `{}`)
	insertTemplate(t, pool, keys.projectID, welcomeTemplateID, "welcome", "*", `{"title":"Hi {{subscriber.first_name}}","body":"Welcome {{user.name}}","data_payload":{"deep":{"greet":"Hello {{user.name}}"}},"image_url":"https://example.com/welcome.png"}`)
	insertTemplate(t, pool, keys.projectID, smsOnlyTemplateID, "sms-only", "sms", `{"title":"SMS title","body":"SMS body"}`)
	insertTemplateWithVariables(t, pool, keys.projectID, defaultsTemplateID, "defaults", "*", `{"title":"Hi {{user.name}}","body":"{{note}} | {{user.name}} | {{user.tier}}","data_payload":{"greeting":"Hello {{user.name}}"}}`, `{"note":"saved","user":{"name":"Ada","tier":"gold"},"tags":["a","b"]}`)

	runHealthAndAuth(t, client, server, deadServer, keys, pool, queries)
	sub1ID := runSubscribers(t, client, server, pool, queries, keys, otherKey, listProjectID, listKey)
	runDevices(t, client, server, pool, keys, otherKey, sub1ID)
	runNotifications(t, client, server, pool, queries, keys, otherKey, validationProjectID, validationKey)
	runTopicSend(t, client, server, pool, keys)
	runBroadcasts(t, client, server, pool, queries, keys, otherKey)
	runSendToInactiveSubscriber(t, client, server, keys)
	runDelivery(t, client, pool, queries, registry)
	runSessions(t, client, server, pool, keys)
	runSATMiddleware(t, client, server, pool, keys)
	runFeed(t, client, server, pool, queries, keys)
	runSubscriberTopics(t, client, server, pool, keys)
	runMaintenanceAndRateLimits(t, client, pool, queries, riverClient, registry, keys)
	runSessionEdgeCases(t, client, server, pool, keys)
	runServeAndMigrateCLI(t)
}

func createThrowawayDatabase(t *testing.T, base string) (string, func()) {
	t.Helper()
	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parse NOTI_TEST_DATABASE_URL: %v", err)
	}
	admin := *parsed
	admin.Path = "/postgres"
	adminPool := mustPool(t, admin.String())
	dbName := fmt.Sprintf("noti_test_%d", time.Now().UnixNano())
	if _, err := adminPool.Exec(context.Background(), fmt.Sprintf("CREATE DATABASE %s", dbName)); err != nil {
		adminPool.Close()
		t.Fatalf("create throwaway database: %v", err)
	}
	testURL := *parsed
	testURL.Path = "/" + dbName
	cleanup := func() {
		_, _ = adminPool.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
		adminPool.Close()
	}
	return testURL.String(), cleanup
}

func mustPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		t.Fatalf("parse database URL: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	return pool
}

func seedAPIKeys(t *testing.T, pool *pgxpool.Pool, queries *store.Queries) seededKeys {
	t.Helper()
	ctx := context.Background()
	project, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: "Test Project", Slug: "test-project"})
	if err != nil {
		t.Fatalf("seed project: %v", err)
	}
	now := time.Now().UTC()
	makeKey := func(name string, expiresAt, revokedAt pgtype.Timestamptz) string {
		raw, hash, prefix, err := apikey.Generate()
		if err != nil {
			t.Fatalf("generate %s key: %v", name, err)
		}
		if _, err := queries.CreateAPIKey(ctx, store.CreateAPIKeyParams{
			ProjectID: project.ID,
			KeyHash:   hash,
			KeyPrefix: prefix,
			Name:      name,
			ExpiresAt: expiresAt,
			RevokedAt: revokedAt,
		}); err != nil {
			t.Fatalf("seed %s API key: %v", name, err)
		}
		return raw
	}
	keys := seededKeys{
		projectID: project.ID,
		valid:     makeKey("valid", pgtype.Timestamptz{}, pgtype.Timestamptz{}),
		revoked:   makeKey("revoked", pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}),
		expired:   makeKey("expired", pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}, pgtype.Timestamptz{}),
	}
	unknown, _, _, err := apikey.Generate()
	if err != nil {
		t.Fatalf("generate unknown key: %v", err)
	}
	keys.unknown = unknown
	var rowCount int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM api_keys").Scan(&rowCount); err != nil {
		t.Fatalf("count seeded API keys: %v", err)
	}
	if rowCount != 3 {
		t.Fatalf("seeded %d API keys, want 3", rowCount)
	}
	return keys
}

func seedProjectKey(t *testing.T, queries *store.Queries, name string, slug string) (pgtype.UUID, string) {
	t.Helper()
	ctx := context.Background()
	project, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: name, Slug: slug})
	if err != nil {
		t.Fatalf("seed project %s: %v", slug, err)
	}
	rawKey, keyHash, keyPrefix, err := apikey.Generate()
	if err != nil {
		t.Fatalf("generate %s key: %v", slug, err)
	}
	if _, err := queries.CreateAPIKey(ctx, store.CreateAPIKeyParams{
		ProjectID: project.ID,
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		Name:      "valid",
	}); err != nil {
		t.Fatalf("seed %s API key: %v", slug, err)
	}
	return project.ID, rawKey
}

func insertProvider(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, providerType string, name string, channel string, config string, secretRefs string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "INSERT INTO providers (project_id, provider_type, name, channel, priority, is_active, config, secret_env_refs) VALUES ($1, $2, $3, $4, 0, true, $5::jsonb, $6::jsonb)", projectID, providerType, name, channel, config, secretRefs); err != nil {
		t.Fatalf("insert provider %s: %v", name, err)
	}
}

func insertTemplate(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, id string, name string, channel string, content string) {
	t.Helper()
	insertTemplateWithVariables(t, pool, projectID, id, name, channel, content, "{}")
}

func insertTemplateWithVariables(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, id string, name string, channel string, content string, variables string) {
	t.Helper()
	templateID, valid := parseTestUUID(id)
	if !valid {
		t.Fatalf("parse template id %s", id)
	}
	if _, err := pool.Exec(context.Background(), "INSERT INTO templates (id, project_id, name, channel, content, variables, version) VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, 1)", templateID, projectID, name, channel, content, variables); err != nil {
		t.Fatalf("insert template %s: %v", name, err)
	}
}

func parseTestUUID(value string) (pgtype.UUID, bool) {
	var parsed pgtype.UUID
	if err := parsed.Scan(value); err != nil {
		return pgtype.UUID{}, false
	}
	return parsed, true
}

func insertTopic(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, slug string) pgtype.UUID {
	t.Helper()
	var topicID pgtype.UUID
	if err := pool.QueryRow(context.Background(), "INSERT INTO topics (project_id, slug, name) VALUES ($1, $2, $2) RETURNING id", projectID, slug).Scan(&topicID); err != nil {
		t.Fatalf("insert topic %s: %v", slug, err)
	}
	return topicID
}

func insertSubscription(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, topicID pgtype.UUID, subscriberID string, unsubscribed bool) {
	t.Helper()
	parsedID, valid := parseTestUUID(subscriberID)
	if !valid {
		t.Fatalf("parse subscriber id %s", subscriberID)
	}
	unsubscribedAt := pgtype.Timestamptz{}
	if unsubscribed {
		unsubscribedAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	}
	if _, err := pool.Exec(context.Background(), "INSERT INTO topic_subscriptions (project_id, topic_id, subscriber_id, unsubscribed_at) VALUES ($1, $2, $3, $4)", projectID, topicID, parsedID, unsubscribedAt); err != nil {
		t.Fatalf("insert topic subscription: %v", err)
	}
}

func countNotifications(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE project_id = $1", projectID).Scan(&count); err != nil {
		t.Fatalf("count notifications: %v", err)
	}
	return count
}

func countRiverJobsForNotification(t *testing.T, pool *pgxpool.Pool, notificationID string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM river_job WHERE kind = 'process_notification' AND args ->> 'notification_id' = $1", notificationID).Scan(&count); err != nil {
		t.Fatalf("count river jobs for %s: %v", notificationID, err)
	}
	return count
}

func countAllRiverJobs(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM river_job").Scan(&count); err != nil {
		t.Fatalf("count river jobs: %v", err)
	}
	return count
}

func doRequest(t *testing.T, client *http.Client, method string, url string, apiKey string, body []byte, headers map[string]string) (int, http.Header, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, reader)
	if err != nil {
		t.Fatalf("build %s %s: %v", method, url, err)
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s body: %v", method, url, err)
	}
	return resp.StatusCode, resp.Header, responseBody
}

func decodeObject(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode JSON object %s: %v", body, err)
	}
	return decoded
}

func decodeObjectValue(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode JSON value %v: %v", value, err)
	}
	return decodeObject(t, encoded)
}

func stringField(t *testing.T, decoded map[string]any, field string) string {
	t.Helper()
	value, ok := decoded[field].(string)
	if !ok || value == "" {
		t.Fatalf("field %q: got %v, want non-empty string in %v", field, decoded[field], decoded)
	}
	return value
}

func problemFields(t *testing.T, header http.Header, body []byte, wantStatus int, wantCode string) map[string]any {
	t.Helper()
	if ct := header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type %q is not application/problem+json (%s)", ct, body)
	}
	problem := decodeObject(t, body)
	if problem["status"] != float64(wantStatus) {
		t.Fatalf("problem %s status is %v, want %d", body, problem["status"], wantStatus)
	}
	if problem["code"] != wantCode {
		t.Fatalf("problem %s code is %v, want %s", body, problem["code"], wantCode)
	}
	fields, ok := problem["fields"].(map[string]any)
	if !ok {
		t.Fatalf("problem %s missing fields object", body)
	}
	return fields
}

func assertValidationField(t *testing.T, status int, header http.Header, body []byte, field string) {
	t.Helper()
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("validation for %s: got status %d, want 422 (%s)", field, status, body)
	}
	fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
	if _, present := fields[field]; !present {
		t.Fatalf("validation for %s: fields missing %q (%s)", field, field, body)
	}
}

func assertExactProblemBytes(t *testing.T, status int, header http.Header, body []byte, wantStatus int, wantCode string, withFields bool) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("got status %d, want %d (%s)", status, wantStatus, body)
	}
	if ct := header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type %q is not application/problem+json (%s)", ct, body)
	}
	problem := decodeObject(t, body)
	wantKeys := map[string]bool{"type": true, "title": true, "status": true, "detail": true, "code": true}
	if withFields {
		wantKeys["fields"] = true
	}
	if len(problem) != len(wantKeys) {
		t.Fatalf("problem %s has %d keys, want exactly %v", body, len(problem), wantKeys)
	}
	for key := range problem {
		if !wantKeys[key] {
			t.Fatalf("problem %s carries unexpected key %q", body, key)
		}
	}
	if problem["status"] != float64(wantStatus) {
		t.Fatalf("problem %s status is %v, want %d", body, problem["status"], wantStatus)
	}
	if problem["code"] != wantCode {
		t.Fatalf("problem %s code is %v, want %s", body, problem["code"], wantCode)
	}
}

func assertProblemCodeBytes(t *testing.T, status int, header http.Header, body []byte, wantStatus int, wantCode string) {
	t.Helper()
	if status != wantStatus {
		t.Fatalf("got status %d, want %d (%s)", status, wantStatus, body)
	}
	if ct := header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type %q is not application/problem+json (%s)", ct, body)
	}
	problem := decodeObject(t, body)
	if problem["status"] != float64(wantStatus) {
		t.Fatalf("problem %s status is %v, want %d", body, problem["status"], wantStatus)
	}
	if problem["code"] != wantCode {
		t.Fatalf("problem %s code is %v, want %s", body, problem["code"], wantCode)
	}
}

func get(t *testing.T, client *http.Client, url string, authorization string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	return resp
}

func assertProblem(t *testing.T, resp *http.Response, wantStatus int, wantCode string) {
	t.Helper()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("Content-Type %q is not application/problem+json", ct)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read problem body: %v", err)
	}
	var problem map[string]any
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("problem body is not JSON: %v (%s)", err, body)
	}
	for _, field := range []string{"type", "title", "status", "detail", "code"} {
		value, ok := problem[field]
		if !ok || value == nil || value == "" {
			t.Fatalf("problem %s missing field %q", body, field)
		}
	}
	if problem["type"] != "about:blank" {
		t.Fatalf("problem %s type is %v, want about:blank", body, problem["type"])
	}
	if problem["status"] != float64(wantStatus) {
		t.Fatalf("problem %s status is %v, want %d", body, problem["status"], wantStatus)
	}
	if problem["code"] != wantCode {
		t.Fatalf("problem %s code is %v, want %s", body, problem["code"], wantCode)
	}
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

func serverRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("working directory: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func buildBinary(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "noti")
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binary, "./cmd/noti")
	cmd.Dir = serverRoot(t)
	cmd.Env = os.Environ()
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build noti binary: %v\n%s", err, output)
	}
	return binary
}

type fastRetryPolicy struct{}

func (fastRetryPolicy) NextRetry(_ *rivertype.JobRow) time.Time {
	return time.Now().UTC().Add(200 * time.Millisecond)
}

func startExecutionServer(t *testing.T, pool *pgxpool.Pool, queries *store.Queries, registry *providers.Registry) (*httptest.Server, *river.Client[pgx.Tx], func()) {
	t.Helper()
	workers := jobs.NewWorkers(jobs.WorkerDeps{Pool: pool, Queries: queries, Registry: registry})
	riverClient, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:      map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers:     workers,
		RetryPolicy: fastRetryPolicy{},
		TestOnly:    true,
	})
	if err != nil {
		t.Fatalf("construct river execution client: %v", err)
	}
	if err := riverClient.Start(context.Background()); err != nil {
		t.Fatalf("start river execution client: %v", err)
	}
	server := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000}}))
	stop := func() {
		server.Close()
		stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = riverClient.Stop(stopCtx)
	}
	return server, riverClient, stop
}

func seedExecutionProject(t *testing.T, queries *store.Queries, slug string) (pgtype.UUID, string) {
	t.Helper()
	ctx := context.Background()
	project, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: slug, Slug: slug})
	if err != nil {
		t.Fatalf("seed execution project %s: %v", slug, err)
	}
	rawKey, keyHash, keyPrefix, err := apikey.Generate()
	if err != nil {
		t.Fatalf("generate execution key for %s: %v", slug, err)
	}
	if _, err := queries.CreateAPIKey(ctx, store.CreateAPIKeyParams{
		ProjectID: project.ID,
		KeyHash:   keyHash,
		KeyPrefix: keyPrefix,
		Name:      "valid",
	}); err != nil {
		t.Fatalf("seed execution API key for %s: %v", slug, err)
	}
	return project.ID, rawKey
}

func insertProviderWithPriority(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, providerType string, name string, channel string, priority int, config string, secretRefs string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), "INSERT INTO providers (project_id, provider_type, name, channel, priority, is_active, config, secret_env_refs) VALUES ($1, $2, $3, $4, $5, true, $6::jsonb, $7::jsonb) RETURNING id", projectID, providerType, name, channel, priority, config, secretRefs).Scan(&id); err != nil {
		t.Fatalf("insert provider %s: %v", name, err)
	}
	return id
}

func mustParseTestUUID(t *testing.T, value string) pgtype.UUID {
	t.Helper()
	parsed, valid := parseTestUUID(value)
	if !valid {
		t.Fatalf("parse UUID %q", value)
	}
	return parsed
}

func createSubscriberViaAPI(t *testing.T, client *http.Client, baseURL string, apiKey string, payload string) string {
	t.Helper()
	status, _, body := doRequest(t, client, http.MethodPost, baseURL+"/api/v1/subscribers", apiKey, []byte(payload), nil)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("create subscriber %s: got status %d (%s)", payload, status, body)
	}
	return stringField(t, decodeObject(t, body), "id")
}

func createDeviceViaAPI(t *testing.T, client *http.Client, baseURL string, apiKey string, externalID string, token string) string {
	t.Helper()
	payload := fmt.Sprintf(`{"push_token":%q,"platform":"android","subscriber_external_id":%q}`, token, externalID)
	status, _, body := doRequest(t, client, http.MethodPost, baseURL+"/api/v1/devices", apiKey, []byte(payload), nil)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("create device %s: got status %d (%s)", payload, status, body)
	}
	return stringField(t, decodeObject(t, body), "id")
}

func sendNotificationViaAPI(t *testing.T, client *http.Client, baseURL string, apiKey string, payload string) string {
	t.Helper()
	status, _, body := doRequest(t, client, http.MethodPost, baseURL+"/api/v1/notifications/send", apiKey, []byte(payload), nil)
	if status != http.StatusAccepted {
		t.Fatalf("send notification %s: got status %d (%s)", payload, status, body)
	}
	return stringField(t, decodeObject(t, body), "id")
}

func pollNotificationStatus(t *testing.T, queries *store.Queries, projectID pgtype.UUID, notificationID string, want string, timeout time.Duration) store.Notification {
	t.Helper()
	parsedID := mustParseTestUUID(t, notificationID)
	deadline := time.Now().Add(timeout)
	for {
		notification, err := queries.GetNotificationByID(context.Background(), store.GetNotificationByIDParams{ID: parsedID, ProjectID: projectID})
		if err == nil && notification.Status == want {
			return notification
		}
		if time.Now().After(deadline) {
			if err != nil {
				t.Fatalf("poll notification %s for status %s: last query error %v", notificationID, want, err)
			}
			t.Fatalf("poll notification %s for status %s: last status %q after %s", notificationID, want, notification.Status, timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func listDeliveriesForNotification(t *testing.T, queries *store.Queries, projectID pgtype.UUID, notificationID string) []store.Delivery {
	t.Helper()
	deliveries, err := queries.ListDeliveriesByNotification(context.Background(), store.ListDeliveriesByNotificationParams{NotificationID: mustParseTestUUID(t, notificationID), ProjectID: projectID})
	if err != nil {
		t.Fatalf("list deliveries for %s: %v", notificationID, err)
	}
	return deliveries
}

func countExecuteJobsForProject(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM river_job WHERE kind = 'execute_delivery' AND args ->> 'project_id' = $1", projectID.String()).Scan(&count); err != nil {
		t.Fatalf("count execute jobs: %v", err)
	}
	return count
}

func waitForRiverJobCompleted(t *testing.T, pool *pgxpool.Pool, jobID int64, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		var state string
		err := pool.QueryRow(context.Background(), "SELECT state FROM river_job WHERE id = $1", jobID).Scan(&state)
		if err == nil && state == "completed" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("wait for river job %d completed: last state %q err %v", jobID, state, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func doRawRequest(t *testing.T, client *http.Client, method string, url string, authorization string, body []byte) (int, http.Header, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, url, reader)
	if err != nil {
		t.Fatalf("build %s %s: %v", method, url, err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s body: %v", method, url, err)
	}
	return resp.StatusCode, resp.Header, responseBody
}

func hashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func mintSession(t *testing.T, client *http.Client, baseURL string, apiKey string, payload string) (int, http.Header, []byte) {
	t.Helper()
	return doRequest(t, client, http.MethodPost, baseURL+"/api/v1/in-app/sessions", apiKey, []byte(payload), nil)
}

func mintSATFor(t *testing.T, client *http.Client, baseURL string, apiKey string, externalID string) string {
	t.Helper()
	payload := fmt.Sprintf(`{"subscriber_external_id":%q}`, externalID)
	status, _, body := mintSession(t, client, baseURL, apiKey, payload)
	if status != http.StatusCreated {
		t.Fatalf("mint session for %s: got status %d (%s)", externalID, status, body)
	}
	return stringField(t, decodeObject(t, body), "access_token")
}

func refreshSessionViaAPI(t *testing.T, client *http.Client, baseURL string, rawSRT string) (int, http.Header, []byte) {
	t.Helper()
	payload := fmt.Sprintf(`{"refresh_token":%q}`, rawSRT)
	return doRequest(t, client, http.MethodPost, baseURL+"/api/v1/in-app/sessions/refresh", "", []byte(payload), nil)
}

func parseSATClaims(t *testing.T, rawSAT string, secret string) jwt.MapClaims {
	t.Helper()
	compact := strings.TrimPrefix(rawSAT, "ns_sat_")
	parsed, err := jwt.ParseWithClaims(compact, jwt.MapClaims{}, func(token *jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		t.Fatalf("parse SAT %q: %v", rawSAT, err)
	}
	if !parsed.Valid {
		t.Fatalf("SAT %q is not valid", rawSAT)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("SAT claims have unexpected type %T", parsed.Claims)
	}
	return claims
}

func craftSAT(t *testing.T, claims jwt.MapClaims, secret string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("sign crafted SAT: %v", err)
	}
	return "ns_sat_" + signed
}

func cloneClaims(claims jwt.MapClaims) jwt.MapClaims {
	cloned := jwt.MapClaims{}
	for key, value := range claims {
		cloned[key] = value
	}
	return cloned
}

func insertNotificationRow(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, subscriberID string) string {
	t.Helper()
	subscriberUUID := mustParseTestUUID(t, subscriberID)
	var notificationID string
	if err := pool.QueryRow(context.Background(), "INSERT INTO notifications (project_id, subscriber_id, channels) VALUES ($1, $2, '[\"in_app\"]'::jsonb) RETURNING id::text", projectID, subscriberUUID).Scan(&notificationID); err != nil {
		t.Fatalf("insert notification row: %v", err)
	}
	return notificationID
}

func insertScheduledNotificationRow(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, subscriberID string, scheduledAt time.Time) string {
	t.Helper()
	var notificationID string
	if err := pool.QueryRow(context.Background(), "INSERT INTO notifications (project_id, subscriber_id, channels, priority, status, title, body, data_payload, scheduled_at) VALUES ($1, $2, '[\"in_app\"]'::jsonb, 'normal', 'scheduled', 'Dispatch title', 'Dispatch body', '{}'::jsonb, $3) RETURNING id::text", projectID, mustParseTestUUID(t, subscriberID), scheduledAt).Scan(&notificationID); err != nil {
		t.Fatalf("insert scheduled notification row: %v", err)
	}
	return notificationID
}

func insertInAppRow(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, subscriberID string, title string, createdAt time.Time, readAt pgtype.Timestamptz, archivedAt pgtype.Timestamptz, expiresAt pgtype.Timestamptz) (string, string) {
	t.Helper()
	notificationID := insertNotificationRow(t, pool, projectID, subscriberID)
	subscriberUUID := mustParseTestUUID(t, subscriberID)
	notificationUUID := mustParseTestUUID(t, notificationID)
	var feedID string
	if err := pool.QueryRow(context.Background(), "INSERT INTO in_app_notifications (project_id, subscriber_id, notification_id, title, body, data_payload, category, read_at, archived_at, expires_at, created_at) VALUES ($1, $2, $3, $4, $4, '{\"k\":\"v\"}'::jsonb, 'info', $5, $6, $7, $8) RETURNING id::text", projectID, subscriberUUID, notificationUUID, title, readAt, archivedAt, expiresAt, createdAt).Scan(&feedID); err != nil {
		t.Fatalf("insert in-app row %s: %v", title, err)
	}
	return feedID, notificationID
}

func insertTopicRow(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, slug string, name string, description pgtype.Text) pgtype.UUID {
	t.Helper()
	var topicID pgtype.UUID
	if err := pool.QueryRow(context.Background(), "INSERT INTO topics (project_id, slug, name, description) VALUES ($1, $2, $3, $4) RETURNING id", projectID, slug, name, description).Scan(&topicID); err != nil {
		t.Fatalf("insert topic row %s: %v", slug, err)
	}
	return topicID
}

func topicSubscriberCount(t *testing.T, pool *pgxpool.Pool, topicID pgtype.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT subscriber_count FROM topics WHERE id = $1", topicID).Scan(&count); err != nil {
		t.Fatalf("read topic subscriber_count: %v", err)
	}
	return count
}

func feedTitles(t *testing.T, body []byte) []string {
	t.Helper()
	decoded := decodeObject(t, body)
	data, ok := decoded["data"].([]any)
	if !ok {
		t.Fatalf("feed body %s missing data array", body)
	}
	titles := []string{}
	for _, item := range data {
		titles = append(titles, stringField(t, decodeObjectValue(t, item), "title"))
	}
	return titles
}

func expoUpstream(responseBody string) (*httptest.Server, func() [][]byte) {
	var mu sync.Mutex
	bodies := [][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responseBody))
	}))
	recorded := func() [][]byte {
		mu.Lock()
		defer mu.Unlock()
		return append([][]byte(nil), bodies...)
	}
	return server, recorded
}
