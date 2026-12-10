// readyz returns 503 when the database is unreachable
// protected route rejects a missing Authorization header with 401 problem+json
// protected route rejects malformed credentials (non-Bearer scheme / wrong ns_live_ prefix) with 401
// protected route rejects an unknown API key with 401
// protected route rejects a revoked API key with 401
// protected route rejects an expired API key with 401
// protected route with a valid API key passes auth and reaches the subscriber list handler
// openapi.json returns 200 without auth and contains the registered engine operations
// error envelope is exactly RFC 9457 keys on middleware 401 validation 422 and handler 404
// updated_at trigger advances a past sentinel timestamp on any update
// subscriber create returns 201 and captures the new subscriber id
// subscriber upsert with omitted fields returns 200 and leaves omitted fields unchanged
// subscriber explicit null clears email phone_number first_name and last_name
// subscriber explicit null data clears to an empty object
// subscriber explicit null timezone locale or is_active returns 422 field errors
// subscriber missing or empty external_id returns 422 fields.external_id
// subscriber GET from another project returns 404
// cross-project child row referencing another project's parent is rejected by composite FK
// subscriber list cursor pagination returns two pages with no overlap and null next_cursor at the end
// subscriber list filters are case-insensitive exact matches on external_id email and phone_number
// subscriber list includes inactive subscribers and inactive GET returns 200
// device create by subscriber_external_id returns 201
// device create by subscriber_id returns 201
// device create with neither subscriber reference returns 422 naming both fields
// device create with both subscriber references returns 422 naming both fields
// device create with an unsupported platform returns 422 fields.platform
// device create with missing push_token returns 422 fields.push_token
// device create for an absent subscriber returns 404
// device token re-register transfers ownership returns 200 and a single row
// device soft delete returns 204 and excludes the device from subscriber devices
// device delete absent or cross-project returns 404
// device re-register of a deleted token reactivates it and returns 200
// send inline content returns 202 pending with a process_notification river job and rendered fields stored
// send scheduled in the future returns scheduled status with zero river jobs
// send scheduled in the past returns pending with a river job enqueued
// notification GET from another project returns 404
// send validation reports all violated handler rules in one 422 fields object
// send with an unknown priority returns 422 with fields.priority
// send with an unknown channel returns 422 with fields.channels
// send with an empty priority returns 422 with fields.priority
// send with an unconfigured channel returns 422 naming the sms channel
// send with only a schema-invalid provider config returns 422 naming the sms channel
// send with a provider referencing an unset secret env var returns 422 naming the sms channel
// send with a template channel mismatch returns 422 fields.template_name
// send with an unknown template_id returns 422 fields.template_id
// send with an unknown template_name returns 422 fields.template_name
// send with two content sources returns 422 fields.content and fields.template_name
// send inline content with empty title and body returns 422 fields.content
// send inline rendering substitutes title body and nested data_payload including missing variables
// send from a template renders title body and nested data_payload from template variables
// idempotency replay returns a byte-identical body with no new notification or job
// idempotency same key with a different body returns 409 idempotency_key_conflict
// idempotency expired key reuse creates a fresh notification
// same idempotency key in two projects creates independent notifications and replays only within its own project
// topics send creates one pending notification per active recipient with jobs enqueued
// topics send with an unknown slug returns 404
// topics send with zero recipients returns 202 with empty notification_ids and replays byte-identically
// broadcast to all creates one rendered notification per active subscriber and completes
// broadcast fanout re-run after completion creates no duplicate notifications
// broadcast create idempotency replay returns the same broadcast and conflict on a different body
// broadcast scheduled in the future enqueues a scheduled fanout job with no notifications yet
// broadcast with an unsupported audience type returns 422 fields.audience
// broadcast GET from another project returns 404
// broadcast with zero eligible subscribers completes with zero notifications
// broadcast from a template renders per subscriber at fanout
// broadcast sms only alerts subscribers with a phone number
// broadcast audience excludes subscribers created after the fanout cutoff
// broadcast cancel stops fanout with no notifications created
// broadcasts list cursor pagination returns two pages with no overlap
// broadcast reaper marks a stuck broadcast failed
// send to an inactive subscriber returns 422 fields.subscriber_external_id
// fanout_push_to_two_devices_via_fake_provider_all_sent_notification_completed_with_counts_and_completed_at
// fanout_in_app_completes_inline_delivery_delivered_and_feed_row_with_override_category
// fanout_zero_deliveries_marks_notification_failed
// fanout_sms_without_phone_creates_no_delivery_and_fails_notification
// expo_end_to_end_via_httptest_upstream_sent_with_ticket_id_as_provider_msg_id
// expo_device_not_registered_fails_delivery_deactivates_device_and_fails_notification
// expo_invalid_credentials_fails_without_deactivating_device
// mixed_outcomes_roll_up_completed_with_success_and_failure_counts
// retryable_failure_retries_then_succeeds_with_retry_count_advanced
// retryable_exhaustion_marks_delivery_failed_terminal
// failover_creates_new_delivery_on_next_provider_and_completes
// fallback_to_sms_after_push_terminal_failure_creates_one_sms_delivery_and_completes
// fallback_to_sms_skipped_when_sms_already_requested
// concurrent_delivery_completions_roll_up_exact_counts
// duplicate_process_job_after_completion_creates_no_new_deliveries
// mint SAT happy path returns 201 Bearer pair with valid SAT claims and hashed SRT row
// mint for unknown subscriber returns 404 not_found
// mint for inactive subscriber returns 404 not_found
// mint expiry requests over server maxima are capped in response JWT and stored SRT
// refresh rotates to a new pair and reuse of the old SRT returns 401 invalid_token
// refresh with garbage expired or revoked SRT returns 401 invalid_token
// revoke returns count of live refresh tokens and blocks their refresh while unknown subscriber returns 404
// outstanding SAT remains valid for feed reads after revoke-all
// SAT middleware rejects missing header with 401 invalid_token
// SAT middleware rejects non-Bearer scheme with 401 invalid_token
// SAT middleware rejects an ns_live_ API key with 401 invalid_token
// SAT middleware rejects a bad-signature token with 401 invalid_token
// SAT middleware rejects an expired token with 401 token_expired
// SAT middleware rejects wrong audience with 401 invalid_token
// SAT middleware rejects wrong issuer with 401 invalid_token
// SAT middleware rejects a token missing the in_app scope with 401 invalid_token
// SAT middleware rejects a token whose subscriber was deactivated after mint with 401 invalid_token
// feed returns only own non-archived non-expired rows newest first
// feed read filter returns only read or only unread rows
// feed cursor pagination with limit pages without overlap and rejects bad limit and bad cursor with 422
// feed malformed read parameter returns 422 fields.read
// unread-count returns exact count and decreases after mark-read
// mark-read sets read_at and seen_at idempotently preserving first timestamps
// mark-read of another subscriber item or archived item returns 404
// same external_id in two projects: SAT feeds disjoint, cross-project mark-read and topic subscribe return 404
// subscriber topics list returns subscribed topics with is_subscribed true
// topic subscribe new returns 201 with count incremented and repeat returns 200 already subscribed detail with count unchanged
// topic unsubscribe returns 200 with count decremented and re-subscribe reactivates with count incremented
// topic unsubscribe when not subscribed returns 404 not_subscribed
// topic subscribe for unknown slug returns 404
// topic subscribe with invalid source returns 422 fields.source
// mint rate limit returns 429 too_many_requests with Retry-After after bucket exhausted
// scheduled_dispatch_moves_due_notifications_to_pending_and_enqueues_processing
// scheduled_dispatch_double_run_dispatches_each_notification_exactly_once
// in_app_archiver_archives_expired_and_stale_rows_only
// idempotency_cleanup_deletes_only_expired_keys
// send_rate_limit_returns_429_with_retry_after_after_injected_budget_exhausted
// inactive_subscriber_matrix
// refresh_for_inactive_subscriber_returns_401_and_does_not_rotate
// sat_jti_present_and_same_second_mints_differ
// serve fails fast when NOTI_DATABASE_URL is unset
// serve fails fast in dev when NOTI_SAT_SECRET is unset
// migrate does not require NOTI_SAT_SECRET outside dev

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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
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

	t.Run("readyz returns 503 when the database is unreachable", func(t *testing.T) {
		resp := get(t, client, deadServer.URL+"/readyz", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("GET /readyz with unreachable DB: got status %d, want 503", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusServiceUnavailable, "not_ready")
	})

	t.Run("protected route rejects a missing Authorization header with 401 problem+json", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("missing Authorization: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route rejects malformed credentials (non-Bearer scheme / wrong ns_live_ prefix) with 401", func(t *testing.T) {
		for _, header := range []string{"Token " + keys.valid, "Bearer ns_test_" + strings.TrimPrefix(keys.valid, "ns_live_"), "Bearer ", "ns_live_abc"} {
			resp := get(t, client, server.URL+"/api/v1/subscribers", header)
			if resp.StatusCode != http.StatusUnauthorized {
				drain(resp)
				t.Fatalf("malformed Authorization %q: got status %d, want 401", header, resp.StatusCode)
			}
			assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
			drain(resp)
		}
	})

	t.Run("protected route rejects an unknown API key with 401", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "Bearer "+keys.unknown)
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unknown API key: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route rejects a revoked API key with 401", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "Bearer "+keys.revoked)
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("revoked API key: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route rejects an expired API key with 401", func(t *testing.T) {
		resp := get(t, client, server.URL+"/api/v1/subscribers", "Bearer "+keys.expired)
		defer drain(resp)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expired API key: got status %d, want 401", resp.StatusCode)
		}
		assertProblem(t, resp, http.StatusUnauthorized, "unauthorized")
	})

	t.Run("protected route with a valid API key passes auth and reaches the subscriber list handler", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("valid API key list: got status %d, want 200 (%s)", status, body)
		}
		status, _, body = doRawRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", "bearer "+keys.valid, nil)
		if status != http.StatusOK {
			t.Fatalf("lowercase bearer scheme with valid key: got status %d, want 200 (%s)", status, body)
		}
	})

	t.Run("openapi.json returns 200 without auth and contains the registered engine operations", func(t *testing.T) {
		resp := get(t, client, server.URL+"/openapi.json", "")
		defer drain(resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /openapi.json without auth: got status %d, want 200", resp.StatusCode)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read openapi body: %v", err)
		}
		var spec map[string]any
		if err := json.Unmarshal(body, &spec); err != nil {
			t.Fatalf("openapi body is not JSON: %v (%s)", err, body)
		}
		paths, ok := spec["paths"].(map[string]any)
		if !ok {
			t.Fatalf("openapi spec has no paths object: %s", body)
		}
		for _, path := range []string{"/api/v1/subscribers", "/api/v1/subscribers/{id}", "/api/v1/devices", "/api/v1/devices/{id}", "/api/v1/notifications/send", "/api/v1/notifications/{id}", "/api/v1/topics/{slug}/send", "/api/v1/broadcasts", "/api/v1/broadcasts/{id}", "/api/v1/broadcasts/{id}/cancel"} {
			if _, present := paths[path]; !present {
				t.Fatalf("openapi paths %v does not contain %s", paths, path)
			}
		}
	})

	t.Run("error envelope is exactly RFC 9457 keys on middleware 401 validation 422 and handler 404", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers", "", nil, nil)
		assertExactProblemBytes(t, status, header, body, http.StatusUnauthorized, "unauthorized", false)
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"email":"x@y.z"}`), nil)
		assertExactProblemBytes(t, status, header, body, http.StatusUnprocessableEntity, "validation_failed", true)
		status, header, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/99999999-9999-9999-9999-999999999999", keys.valid, nil, nil)
		assertExactProblemBytes(t, status, header, body, http.StatusNotFound, "not_found", false)
	})

	t.Run("updated_at trigger advances a past sentinel timestamp on any update", func(t *testing.T) {
		ctx := context.Background()
		project, err := queries.CreateProject(ctx, store.CreateProjectParams{Name: "Trigger Project", Slug: "trigger-project"})
		if err != nil {
			t.Fatalf("seed trigger project: %v", err)
		}
		sentinel := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
		if _, err := pool.Exec(ctx, "INSERT INTO subscribers (project_id, external_id, updated_at) VALUES ($1, $2, $3)", project.ID, "trigger-probe", sentinel); err != nil {
			t.Fatalf("insert subscriber with sentinel updated_at: %v", err)
		}
		var stored time.Time
		if err := pool.QueryRow(ctx, "SELECT updated_at FROM subscribers WHERE project_id = $1 AND external_id = $2", project.ID, "trigger-probe").Scan(&stored); err != nil {
			t.Fatalf("read sentinel updated_at: %v", err)
		}
		if !stored.Equal(sentinel) {
			t.Fatalf("sentinel updated_at: got %v, want %v", stored, sentinel)
		}
		if _, err := pool.Exec(ctx, "UPDATE subscribers SET locale = 'fr-FR' WHERE project_id = $1 AND external_id = $2", project.ID, "trigger-probe"); err != nil {
			t.Fatalf("update subscriber row: %v", err)
		}
		var advanced time.Time
		if err := pool.QueryRow(ctx, "SELECT updated_at FROM subscribers WHERE project_id = $1 AND external_id = $2", project.ID, "trigger-probe").Scan(&advanced); err != nil {
			t.Fatalf("read updated_at after update: %v", err)
		}
		if !advanced.After(sentinel) {
			t.Fatalf("updated_at after update: got %v, want after sentinel %v", advanced, sentinel)
		}
		if advanced.Before(time.Now().Add(-time.Minute)) {
			t.Fatalf("updated_at after update: got %v, want near now", advanced)
		}
	})

	var sub1ID string
	t.Run("subscriber create returns 201 and captures the new subscriber id", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"sub-1","first_name":"Ada","last_name":"Lovelace","email":"Ada@Example.com","phone_number":"+15550001","timezone":"Europe/London","locale":"en-GB","data":{"tier":"gold"}}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("create subscriber: got status %d, want 201 (%s)", status, body)
		}
		sub1ID = stringField(t, decodeObject(t, body), "id")
	})

	t.Run("subscriber upsert with omitted fields returns 200 and leaves omitted fields unchanged", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"sub-1","phone_number":"+15550002"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("upsert omitted fields: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["phone_number"] != "+15550002" || decoded["email"] != "Ada@Example.com" || decoded["first_name"] != "Ada" || decoded["timezone"] != "Europe/London" || decoded["locale"] != "en-GB" {
			t.Fatalf("omitted fields changed unexpectedly: %s", body)
		}
		data := decodeObjectValue(t, decoded["data"])
		if data["tier"] != "gold" {
			t.Fatalf("omitted data changed unexpectedly: %s", body)
		}
	})

	t.Run("subscriber explicit null clears email phone_number first_name and last_name", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"sub-1","email":null,"phone_number":null,"first_name":null,"last_name":null}`), nil)
		if status != http.StatusOK {
			t.Fatalf("explicit null clears: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		for _, field := range []string{"email", "phone_number", "first_name", "last_name"} {
			if decoded[field] != nil {
				t.Fatalf("explicit null field %s: got %v, want null (%s)", field, decoded[field], body)
			}
		}
		if decoded["timezone"] != "Europe/London" {
			t.Fatalf("explicit null clear changed timezone: %s", body)
		}
	})

	t.Run("subscriber explicit null data clears to an empty object", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"sub-1","data":{"tier":"silver"}}`), nil)
		if status != http.StatusOK {
			t.Fatalf("set data: got status %d, want 200 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"sub-1","data":null}`), nil)
		if status != http.StatusOK {
			t.Fatalf("null data: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		data := decodeObjectValue(t, decoded["data"])
		if len(data) != 0 {
			t.Fatalf("null data did not clear to empty object: %s", body)
		}
	})

	t.Run("subscriber explicit null timezone locale or is_active returns 422 field errors", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"sub-1","timezone":null,"locale":null,"is_active":null}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("null non-nullable fields: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"timezone", "locale", "is_active"} {
			if _, present := fields[field]; !present {
				t.Fatalf("null non-nullable fields %s missing %q", body, field)
			}
		}
	})

	t.Run("subscriber missing or empty external_id returns 422 fields.external_id", func(t *testing.T) {
		for _, payload := range []string{`{"email":"x@y.z"}`, `{"external_id":""}`} {
			status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(payload), nil)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("missing external_id %s: got status %d, want 422", payload, status)
			}
			fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
			if _, present := fields["external_id"]; !present {
				t.Fatalf("missing external_id %s: fields %s missing external_id", payload, body)
			}
		}
	})

	t.Run("subscriber GET from another project returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/"+sub1ID, otherKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("cross-project GET subscriber: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("cross-project child rows are rejected by composite foreign keys", func(t *testing.T) {
		projectAID, keyA := seedProjectKey(t, queries, "FK Alpha", "fk-alpha")
		projectBID, keyB := seedProjectKey(t, queries, "FK Beta", "fk-beta")
		subAID := createSubscriberViaAPI(t, client, server.URL, keyA, `{"external_id":"fk-user"}`)
		subBID := createSubscriberViaAPI(t, client, server.URL, keyB, `{"external_id":"fk-user"}`)
		subAUUID := mustParseTestUUID(t, subAID)
		subBUUID := mustParseTestUUID(t, subBID)
		topicBID := insertTopicRow(t, pool, projectBID, "fk-news", "FK News", pgtype.Text{})
		insertTemplate(t, pool, projectBID, "55555555-5555-5555-5555-555555555555", "fk-welcome", "*", `{}`)
		notificationBID := insertNotificationRow(t, pool, projectBID, subBID)
		expectFKViolation := func(label string, sql string, args ...any) {
			t.Helper()
			if _, err := pool.Exec(context.Background(), sql, args...); err == nil {
				t.Fatalf("%s: cross-project insert succeeded, want foreign key violation", label)
			} else if !strings.Contains(err.Error(), "foreign key") {
				t.Fatalf("%s: got error %v, want foreign key violation", label, err)
			}
		}
		expectFKViolation("device for subscriber of another project",
			"INSERT INTO devices (project_id, subscriber_id, push_token, platform) VALUES ($1, $2, 'fk-cross-token', 'ios')", projectAID, subBUUID)
		expectFKViolation("topic subscription for topic of another project",
			"INSERT INTO topic_subscriptions (project_id, topic_id, subscriber_id) VALUES ($1, $2, $3)", projectAID, topicBID, subAUUID)
		expectFKViolation("notification with template of another project",
			"INSERT INTO notifications (project_id, subscriber_id, channels, template_id) VALUES ($1, $2, '[\"push\"]'::jsonb, '55555555-5555-5555-5555-555555555555')", projectAID, subAUUID)
		expectFKViolation("delivery for notification of another project",
			"INSERT INTO deliveries (project_id, notification_id, subscriber_id, channel) VALUES ($1, $2, $3, 'in_app')", projectAID, mustParseTestUUID(t, notificationBID), subAUUID)
		expectFKViolation("refresh token for subscriber of another project",
			"INSERT INTO subscriber_refresh_tokens (project_id, subscriber_id, token_hash, expires_at) VALUES ($1, $2, 'fk-cross-hash', now() + interval '1 day')", projectAID, subBUUID)
		if _, err := pool.Exec(context.Background(), "INSERT INTO devices (project_id, subscriber_id, push_token, platform) VALUES ($1, $2, 'fk-valid-token', 'ios')", projectAID, subAUUID); err != nil {
			t.Fatalf("same-project device insert: got error %v, want success", err)
		}
	})

	t.Run("subscriber list cursor pagination returns two pages with no overlap and null next_cursor at the end", func(t *testing.T) {
		for _, payload := range []string{
			`{"external_id":"lp-1","email":"Case@Test.com","phone_number":"+100"}`,
			`{"external_id":"lp-2","email":"two@test.com","phone_number":"+200"}`,
			`{"external_id":"lp-3","email":"three@test.com","phone_number":"+300"}`,
		} {
			status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", listKey, []byte(payload), nil)
			if status != http.StatusCreated {
				t.Fatalf("seed list subscriber %s: got status %d (%s)", payload, status, body)
			}
		}
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers?limit=2", listKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("list page one: got status %d (%s)", status, body)
		}
		pageOne := decodeObject(t, body)
		pageOneData, ok := pageOne["data"].([]any)
		if !ok || len(pageOneData) != 2 {
			t.Fatalf("list page one: got %v, want 2 rows (%s)", pageOne["data"], body)
		}
		nextCursor, ok := pageOne["next_cursor"].(string)
		if !ok || nextCursor == "" {
			t.Fatalf("list page one next_cursor: got %v, want non-empty string", pageOne["next_cursor"])
		}
		seen := map[string]bool{}
		for _, item := range pageOneData {
			row := decodeObjectValue(t, item)
			seen[stringField(t, row, "external_id")] = true
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers?limit=2&cursor="+url.QueryEscape(nextCursor), listKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("list page two: got status %d (%s)", status, body)
		}
		pageTwo := decodeObject(t, body)
		pageTwoData, ok := pageTwo["data"].([]any)
		if !ok || len(pageTwoData) != 1 {
			t.Fatalf("list page two: got %v, want 1 row (%s)", pageTwo["data"], body)
		}
		if pageTwo["next_cursor"] != nil {
			t.Fatalf("list page two next_cursor: got %v, want null", pageTwo["next_cursor"])
		}
		for _, item := range pageTwoData {
			row := decodeObjectValue(t, item)
			externalID := stringField(t, row, "external_id")
			if seen[externalID] {
				t.Fatalf("list pagination overlapped on %q", externalID)
			}
			seen[externalID] = true
		}
		if len(seen) != 3 {
			t.Fatalf("list pagination union: got %v, want 3 subscribers", seen)
		}
	})

	t.Run("subscriber list filters are case-insensitive exact matches on external_id email and phone_number", func(t *testing.T) {
		cases := []struct {
			query string
			want  string
		}{
			{"external_id=LP-1", "lp-1"},
			{"email=case@test.com", "lp-1"},
			{"phone_number=%2B100", "lp-1"},
		}
		for _, tc := range cases {
			status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers?"+tc.query, listKey, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("list filter %s: got status %d (%s)", tc.query, status, body)
			}
			decoded := decodeObject(t, body)
			data, ok := decoded["data"].([]any)
			if !ok || len(data) != 1 {
				t.Fatalf("list filter %s: got %v, want 1 row", tc.query, decoded["data"])
			}
			row := decodeObjectValue(t, data[0])
			if row["external_id"] != tc.want {
				t.Fatalf("list filter %s: got external_id %v, want %s", tc.query, row["external_id"], tc.want)
			}
		}
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers?email=nomatch@test.com", listKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("list filter nomatch: got status %d (%s)", status, body)
		}
		data, ok := decodeObject(t, body)["data"].([]any)
		if !ok || len(data) != 0 {
			t.Fatalf("list filter nomatch: got %v, want empty", decodeObject(t, body)["data"])
		}
	})

	t.Run("subscriber list includes inactive subscribers and inactive GET returns 200", func(t *testing.T) {
		var inactiveID string
		if err := pool.QueryRow(context.Background(), "INSERT INTO subscribers (project_id, external_id, is_active) VALUES ($1, 'lp-inactive', false) RETURNING id::text", listProjectID).Scan(&inactiveID); err != nil {
			t.Fatalf("seed inactive subscriber: %v", err)
		}
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers?external_id=lp-inactive", listKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("list inactive filter: got status %d (%s)", status, body)
		}
		data, ok := decodeObject(t, body)["data"].([]any)
		if !ok || len(data) != 1 {
			t.Fatalf("inactive subscriber not listed: %v", decodeObject(t, body)["data"])
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/"+inactiveID, listKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("inactive GET: got status %d, want 200 (%s)", status, body)
		}
	})

	var device2ID string
	t.Run("device create by subscriber_external_id returns 201", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-1","platform":"android","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("create device by external id: got status %d, want 201 (%s)", status, body)
		}
	})

	t.Run("device create by subscriber_id returns 201", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(fmt.Sprintf(`{"push_token":"token-2","platform":"ios","subscriber_id":%q}`, sub1ID)), nil)
		if status != http.StatusCreated {
			t.Fatalf("create device by subscriber id: got status %d, want 201 (%s)", status, body)
		}
		device2ID = stringField(t, decodeObject(t, body), "id")
	})

	t.Run("device create with neither subscriber reference returns 422 naming both fields", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-neither","platform":"web"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device neither reference: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"subscriber_external_id", "subscriber_id"} {
			if _, present := fields[field]; !present {
				t.Fatalf("device neither reference: fields missing %q (%s)", field, body)
			}
		}
	})

	t.Run("device create with both subscriber references returns 422 naming both fields", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(fmt.Sprintf(`{"push_token":"token-both","platform":"web","subscriber_external_id":"sub-1","subscriber_id":%q}`, sub1ID)), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device both references: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"subscriber_external_id", "subscriber_id"} {
			if _, present := fields[field]; !present {
				t.Fatalf("device both references: fields missing %q (%s)", field, body)
			}
		}
	})

	t.Run("device create with an unsupported platform returns 422 fields.platform", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-platform","platform":"windows","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device bad platform: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["platform"]; !present {
			t.Fatalf("device bad platform: fields missing platform (%s)", body)
		}
	})

	t.Run("device create with missing push_token returns 422 fields.push_token", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"platform":"web","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device missing token: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["push_token"]; !present {
			t.Fatalf("device missing token: fields missing push_token (%s)", body)
		}
	})

	t.Run("device create for an absent subscriber returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-ghost","platform":"web","subscriber_external_id":"ghost"}`), nil)
		if status != http.StatusNotFound {
			t.Fatalf("device absent subscriber external: got status %d, want 404 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-ghost-2","platform":"web","subscriber_id":"99999999-9999-9999-9999-999999999999"}`), nil)
		if status != http.StatusNotFound {
			t.Fatalf("device absent subscriber id: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("device token re-register transfers ownership returns 200 and a single row", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"device-owner-two","first_name":"Second"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed second device owner: got status %d (%s)", status, body)
		}
		ownerTwoID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-1","platform":"ios","subscriber_external_id":"device-owner-two"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("transfer device token: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["subscriber_id"] != ownerTwoID || decoded["platform"] != "ios" {
			t.Fatalf("transferred device mismatch: %s", body)
		}
		var rows int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM devices WHERE project_id = $1 AND push_token = 'token-1'", keys.projectID).Scan(&rows); err != nil {
			t.Fatalf("count transferred token rows: %v", err)
		}
		if rows != 1 {
			t.Fatalf("transferred token rows: got %d, want 1", rows)
		}
		if ownerTwoID == "" || sub1ID == "" {
			t.Fatalf("device owner ids missing")
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/"+sub1ID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("get previous owner: got status %d (%s)", status, body)
		}
		for _, item := range decodeObject(t, body)["devices"].([]any) {
			if decodeObjectValue(t, item)["push_token"] == "token-1" {
				t.Fatalf("previous owner still lists transferred token: %s", body)
			}
		}
	})

	t.Run("device soft delete returns 204 and excludes the device from subscriber devices", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/"+device2ID, keys.valid, nil, nil)
		if status != http.StatusNoContent {
			t.Fatalf("delete device: got status %d, want 204 (%s)", status, body)
		}
		if len(bytes.TrimSpace(body)) != 0 {
			t.Fatalf("delete device body: got %q, want empty", body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/"+sub1ID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("get owner after delete: got status %d (%s)", status, body)
		}
		for _, item := range decodeObject(t, body)["devices"].([]any) {
			if decodeObjectValue(t, item)["push_token"] == "token-2" {
				t.Fatalf("deleted device still listed: %s", body)
			}
		}
		status, _, body = doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/"+device2ID, keys.valid, nil, nil)
		if status != http.StatusNoContent {
			t.Fatalf("delete archived device again: got status %d, want 204 (%s)", status, body)
		}
	})

	t.Run("device delete absent or cross-project returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/99999999-9999-9999-9999-999999999999", keys.valid, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("delete absent device: got status %d, want 404 (%s)", status, body)
		}
		var token1ID string
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM devices WHERE project_id = $1 AND push_token = 'token-1'", keys.projectID).Scan(&token1ID); err != nil {
			t.Fatalf("lookup token-1 id: %v", err)
		}
		status, _, body = doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/"+token1ID, otherKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("delete cross-project device: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("device re-register of a deleted token reactivates it and returns 200", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-2","platform":"web","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("re-register deleted token: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if stringField(t, decoded, "id") != device2ID {
			t.Fatalf("re-registered token id: got %q, want original %q (%s)", decoded["id"], device2ID, body)
		}
		if decoded["is_active"] != true || decoded["platform"] != "web" {
			t.Fatalf("re-registered token not reactivated: %s", body)
		}
	})

	var renderUserID string
	var firstNotificationID string
	t.Run("send inline content returns 202 pending with a process_notification river job and rendered fields stored", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"render-user","first_name":"Ada","email":"render@example.com"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed render user: got status %d (%s)", status, body)
		}
		renderUserID = stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(`{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Hi {{subscriber.first_name}}","body":"Hello {{user.name}}","data_payload":{"k":"{{user.name}}"}},"template_variables":{"user":{"name":"Grace"}}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("send inline: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		firstNotificationID = stringField(t, decoded, "id")
		if decoded["status"] != "pending" || decoded["title"] != "Hi Ada" || decoded["body"] != "Hello Grace" || decoded["subscriber_id"] != renderUserID {
			t.Fatalf("send inline response mismatch: %s", body)
		}
		if jobs := countRiverJobsForNotification(t, pool, firstNotificationID); jobs != 1 {
			t.Fatalf("river jobs for notification: got %d, want 1", jobs)
		}
	})

	t.Run("send scheduled in the future returns scheduled status with zero river jobs", func(t *testing.T) {
		scheduledAt := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
		payload := fmt.Sprintf(`{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Later","body":"Future"},"scheduled_at":%q}`, scheduledAt)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
		if status != http.StatusAccepted {
			t.Fatalf("send scheduled future: got status %d (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["status"] != "scheduled" {
			t.Fatalf("send scheduled future status: got %v, want scheduled (%s)", decoded["status"], body)
		}
		if jobs := countRiverJobsForNotification(t, pool, stringField(t, decoded, "id")); jobs != 0 {
			t.Fatalf("scheduled future river jobs: got %d, want 0", jobs)
		}
	})

	t.Run("send scheduled in the past returns pending with a river job enqueued", func(t *testing.T) {
		scheduledAt := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
		payload := fmt.Sprintf(`{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Now","body":"Due"},"scheduled_at":%q}`, scheduledAt)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
		if status != http.StatusAccepted {
			t.Fatalf("send scheduled past: got status %d (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["status"] != "pending" {
			t.Fatalf("send scheduled past status: got %v, want pending (%s)", decoded["status"], body)
		}
		if jobs := countRiverJobsForNotification(t, pool, stringField(t, decoded, "id")); jobs != 1 {
			t.Fatalf("scheduled past river jobs: got %d, want 1", jobs)
		}
	})

	t.Run("notification GET from another project returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/notifications/"+firstNotificationID, otherKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("cross-project notification GET: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("send validation reports all violated handler rules in one 422 fields object", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", validationKey, []byte(`{"external_id":"val-user","first_name":"Val"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed validation user: got status %d (%s)", status, body)
		}
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"ghost","channels":["sms","sms"],"priority":"high","fallback_to_sms":true,"in_app":{"category":"info"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("multi-rule validation: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"channels", "fallback_to_sms", "in_app", "subscriber_external_id", "content"} {
			if _, present := fields[field]; !present {
				t.Fatalf("multi-rule validation: fields missing %q (%s)", field, body)
			}
		}
	})

	t.Run("send with an unknown priority returns 422 with fields.priority", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"priority":"urgent","content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("unknown priority: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["priority"]; !present {
			t.Fatalf("unknown priority: fields missing priority (%s)", body)
		}
	})

	t.Run("send with an unknown channel returns 422 with fields.channels", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["fax"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("unknown channel: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["channels"]; !present {
			t.Fatalf("unknown channel: fields missing channels (%s)", body)
		}
	})

	t.Run("send with an empty priority returns 422 with fields.priority", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"priority":"","content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("empty priority: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["priority"]; !present {
			t.Fatalf("empty priority: fields missing priority (%s)", body)
		}
	})

	t.Run("send with an unconfigured channel returns 422 naming the sms channel", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["sms"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("unconfigured sms: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if !strings.Contains(fmt.Sprint(fields["channels"]), "'sms'") {
			t.Fatalf("unconfigured sms: channels field %q does not name sms (%s)", fields["channels"], body)
		}
	})

	t.Run("send with only a schema-invalid provider config returns 422 naming the sms channel", func(t *testing.T) {
		insertProvider(t, pool, validationProjectID, "expo", "invalid-sms", "sms", `{"endpoint":123}`, `{}`)
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["sms"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("schema-invalid provider: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if !strings.Contains(fmt.Sprint(fields["channels"]), "'sms'") {
			t.Fatalf("schema-invalid provider: channels field %q does not name sms (%s)", fields["channels"], body)
		}
	})

	t.Run("send with a provider referencing an unset secret env var returns 422 naming the sms channel", func(t *testing.T) {
		insertProvider(t, pool, validationProjectID, "fake-sms", "unset-secret-sms", "sms", `{}`, `{"api_key":"NOTI_TEST_UNSET_SECRET_XYZ"}`)
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["sms"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("unset secret provider: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if !strings.Contains(fmt.Sprint(fields["channels"]), "'sms'") {
			t.Fatalf("unset secret provider: channels field %q does not name sms (%s)", fields["channels"], body)
		}
		insertProvider(t, pool, validationProjectID, "fake", "valid-push", "push", `{}`, `{}`)
		insertProvider(t, pool, validationProjectID, "fake-sms", "valid-sms", "sms", `{}`, `{}`)
		insertTemplate(t, pool, validationProjectID, validationWelcomeTemplateID, "welcome", "*", `{"title":"W","body":"B"}`)
		insertTemplate(t, pool, validationProjectID, validationSMSOnlyTemplateID, "sms-only", "sms", `{"title":"S","body":"B"}`)
	})

	t.Run("send with a template channel mismatch returns 422 fields.template_name", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"template_name":"sms-only"}`), nil)
		assertValidationField(t, status, header, body, "template_name")
	})

	t.Run("send with an unknown template_id returns 422 fields.template_id", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"template_id":"99999999-9999-9999-9999-999999999999"}`), nil)
		assertValidationField(t, status, header, body, "template_id")
	})

	t.Run("send with an unknown template_name returns 422 fields.template_name", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"template_name":"nope-template"}`), nil)
		assertValidationField(t, status, header, body, "template_name")
	})

	t.Run("send with two content sources returns 422 fields.content and fields.template_name", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"content":{"title":"T","body":"B"},"template_name":"welcome"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("two content sources: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"content", "template_name"} {
			if _, present := fields[field]; !present {
				t.Fatalf("two content sources: fields missing %q (%s)", field, body)
			}
		}
	})

	t.Run("send inline content with empty title and body returns 422 fields.content", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", validationKey, []byte(`{"subscriber_external_id":"val-user","channels":["push"],"content":{"title":"","body":""}}`), nil)
		assertValidationField(t, status, header, body, "content")
	})

	t.Run("send inline rendering substitutes title body and nested data_payload including missing variables", func(t *testing.T) {
		payload := `{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Hi {{ subscriber.first_name }}","body":"Dear {{user.name}} code {{user.code}} [{{missing}}]","data_payload":{"nested":{"greet":"Hello {{user.name}}"},"list":["{{subscriber.external_id}}",42],"plain":"keep"}},"template_variables":{"user":{"name":"Grace","code":42}}}`
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
		if status != http.StatusAccepted {
			t.Fatalf("inline rendering send: got status %d (%s)", status, body)
		}
		notificationID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/notifications/"+notificationID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("inline rendering GET: got status %d (%s)", status, body)
		}
		fetched := decodeObject(t, body)
		if fetched["title"] != "Hi Ada" {
			t.Fatalf("inline rendering title: got %v (%s)", fetched["title"], body)
		}
		if fetched["body"] != "Dear Grace code 42 []" {
			t.Fatalf("inline rendering body: got %v (%s)", fetched["body"], body)
		}
		dataPayload := decodeObjectValue(t, fetched["data_payload"])
		nested := decodeObjectValue(t, dataPayload["nested"])
		if nested["greet"] != "Hello Grace" || dataPayload["plain"] != "keep" {
			t.Fatalf("inline rendering data_payload: %s", body)
		}
		list, ok := dataPayload["list"].([]any)
		if !ok || len(list) != 2 || list[0] != "render-user" || list[1] != float64(42) {
			t.Fatalf("inline rendering data_payload list: %s", body)
		}
	})

	t.Run("send from a template renders title body and nested data_payload from template variables", func(t *testing.T) {
		payload := fmt.Sprintf(`{"subscriber_external_id":"render-user","channels":["push"],"template_id":%q,"template_variables":{"user":{"name":"Lin"}}}`, welcomeTemplateID)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
		if status != http.StatusAccepted {
			t.Fatalf("template rendering send: got status %d (%s)", status, body)
		}
		notificationID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/notifications/"+notificationID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("template rendering GET: got status %d (%s)", status, body)
		}
		fetched := decodeObject(t, body)
		if fetched["title"] != "Hi Ada" || fetched["body"] != "Welcome Lin" || fetched["image_url"] != "https://example.com/welcome.png" || fetched["template_id"] != welcomeTemplateID {
			t.Fatalf("template rendering mismatch: %s", body)
		}
		dataPayload := decodeObjectValue(t, fetched["data_payload"])
		deep := decodeObjectValue(t, dataPayload["deep"])
		if deep["greet"] != "Hello Lin" {
			t.Fatalf("template rendering data_payload: %s", body)
		}
	})

	t.Run("idempotency replay returns a byte-identical body with no new notification or job", func(t *testing.T) {
		payload := []byte(`{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Idem","body":"Replay me"}}`)
		headers := map[string]string{"Idempotency-Key": "idem-replay-1"}
		status, _, firstBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("idempotency first send: got status %d (%s)", status, firstBody)
		}
		firstID := stringField(t, decodeObject(t, firstBody), "id")
		notificationsBefore := countNotifications(t, pool, keys.projectID)
		jobsBefore := countAllRiverJobs(t, pool)
		status, _, replayBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("idempotency replay: got status %d (%s)", status, replayBody)
		}
		if !bytes.Equal(firstBody, replayBody) {
			t.Fatalf("idempotency replay body differs:\nfirst:  %s\nreplay: %s", firstBody, replayBody)
		}
		if stringField(t, decodeObject(t, replayBody), "id") != firstID {
			t.Fatalf("idempotency replay id: got %v, want %s", decodeObject(t, replayBody)["id"], firstID)
		}
		if after := countNotifications(t, pool, keys.projectID); after != notificationsBefore {
			t.Fatalf("idempotency replay created notifications: before %d after %d", notificationsBefore, after)
		}
		if after := countAllRiverJobs(t, pool); after != jobsBefore {
			t.Fatalf("idempotency replay created jobs: before %d after %d", jobsBefore, after)
		}
	})

	t.Run("idempotency same key with a different body returns 409 idempotency_key_conflict", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(`{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Changed","body":"Different"}}`), map[string]string{"Idempotency-Key": "idem-replay-1"})
		if status != http.StatusConflict {
			t.Fatalf("idempotency conflict: got status %d, want 409 (%s)", status, body)
		}
		assertProblemCodeBytes(t, status, header, body, http.StatusConflict, "idempotency_key_conflict")
	})

	t.Run("idempotency expired key reuse creates a fresh notification", func(t *testing.T) {
		payload := []byte(`{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Expire","body":"Reuse me"}}`)
		headers := map[string]string{"Idempotency-Key": "idem-expire-1"}
		status, _, firstBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("idempotency expire first: got status %d (%s)", status, firstBody)
		}
		firstID := stringField(t, decodeObject(t, firstBody), "id")
		if _, err := pool.Exec(context.Background(), "UPDATE idempotency_keys SET expires_at = now() - interval '1 hour' WHERE project_id = $1 AND key = 'idem-expire-1'", keys.projectID); err != nil {
			t.Fatalf("backdate idempotency claim: %v", err)
		}
		status, _, secondBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("idempotency expire reuse: got status %d (%s)", status, secondBody)
		}
		secondID := stringField(t, decodeObject(t, secondBody), "id")
		if secondID == firstID {
			t.Fatalf("idempotency expire reuse returned original notification %s", firstID)
		}
	})

	t.Run("same idempotency key in two projects is independent", func(t *testing.T) {
		projectAID, keyA := seedProjectKey(t, queries, "Idem Alpha", "idem-alpha")
		projectBID, keyB := seedProjectKey(t, queries, "Idem Beta", "idem-beta")
		createSubscriberViaAPI(t, client, server.URL, keyA, `{"external_id":"idem-twin-user"}`)
		createSubscriberViaAPI(t, client, server.URL, keyB, `{"external_id":"idem-twin-user"}`)
		payload := []byte(`{"subscriber_external_id":"idem-twin-user","channels":["in_app"],"content":{"title":"Twin","body":"Same key"}}`)
		headers := map[string]string{"Idempotency-Key": "idem-cross-project-1"}
		status, _, firstBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keyA, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("twin idempotency first send in alpha: got status %d (%s)", status, firstBody)
		}
		firstID := stringField(t, decodeObject(t, firstBody), "id")
		if stringField(t, decodeObject(t, firstBody), "project_id") != projectAID.String() {
			t.Fatalf("twin idempotency alpha notification project mismatch: %s", firstBody)
		}
		status, _, secondBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keyB, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("twin idempotency first send in beta: got status %d (%s)", status, secondBody)
		}
		secondID := stringField(t, decodeObject(t, secondBody), "id")
		if secondID == firstID {
			t.Fatalf("same idempotency key across projects replayed notification %s from alpha in beta", firstID)
		}
		if stringField(t, decodeObject(t, secondBody), "project_id") != projectBID.String() {
			t.Fatalf("twin idempotency beta notification project mismatch: %s", secondBody)
		}
		if got := countNotifications(t, pool, projectAID); got != 1 {
			t.Fatalf("alpha notifications: got %d, want 1", got)
		}
		if got := countNotifications(t, pool, projectBID); got != 1 {
			t.Fatalf("beta notifications: got %d, want 1", got)
		}
		status, _, replayBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keyA, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("twin idempotency replay in alpha: got status %d (%s)", status, replayBody)
		}
		if replayID := stringField(t, decodeObject(t, replayBody), "id"); replayID != firstID {
			t.Fatalf("twin idempotency replay in alpha: got notification %s, want %s", replayID, firstID)
		}
	})

	t.Run("topics send creates one pending notification per active recipient with jobs enqueued", func(t *testing.T) {
		topicRecipients := []struct {
			payload string
			slug    string
		}{
			{`{"external_id":"topic-a","first_name":"Ann"}`, "topic-a"},
			{`{"external_id":"topic-b","first_name":"Bob","is_active":false}`, "topic-b"},
			{`{"external_id":"topic-c","first_name":"Cat"}`, "topic-c"},
			{`{"external_id":"topic-d","first_name":"Dan"}`, "topic-d"},
		}
		idsByExternal := map[string]string{}
		for _, recipient := range topicRecipients {
			status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(recipient.payload), nil)
			if status != http.StatusCreated {
				t.Fatalf("seed topic subscriber %s: got status %d (%s)", recipient.slug, status, body)
			}
			idsByExternal[recipient.slug] = stringField(t, decodeObject(t, body), "id")
		}
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'topic-d'", keys.projectID); err != nil {
			t.Fatalf("deactivate topic-d: %v", err)
		}
		topicID := insertTopic(t, pool, keys.projectID, "announcements")
		insertSubscription(t, pool, keys.projectID, topicID, idsByExternal["topic-a"], false)
		insertSubscription(t, pool, keys.projectID, topicID, idsByExternal["topic-b"], false)
		insertSubscription(t, pool, keys.projectID, topicID, idsByExternal["topic-c"], true)
		insertSubscription(t, pool, keys.projectID, topicID, idsByExternal["topic-d"], false)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/topics/announcements/send", keys.valid, []byte(`{"channels":["push"],"content":{"title":"News","body":"Hello topic"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("topics send: got status %d (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["topic_slug"] != "announcements" || decoded["subscriber_count"] != float64(1) {
			t.Fatalf("topics send response mismatch: %s", body)
		}
		ids, ok := decoded["notification_ids"].([]any)
		if !ok || len(ids) != 1 {
			t.Fatalf("topics send notification_ids: got %v, want 1 (%s)", decoded["notification_ids"], body)
		}
		for _, item := range ids {
			notificationID, ok := item.(string)
			if !ok {
				t.Fatalf("topics send notification_id type %T", item)
			}
			status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/notifications/"+notificationID, keys.valid, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("topics notification GET %s: got status %d (%s)", notificationID, status, body)
			}
			if decodeObject(t, body)["status"] != "pending" {
				t.Fatalf("topics notification %s not pending: %s", notificationID, body)
			}
			if jobs := countRiverJobsForNotification(t, pool, notificationID); jobs != 1 {
				t.Fatalf("topics notification %s river jobs: got %d, want 1", notificationID, jobs)
			}
		}
	})

	t.Run("topics send with an unknown slug returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/topics/no-such-topic/send", keys.valid, []byte(`{"channels":["push"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusNotFound {
			t.Fatalf("topics unknown slug: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("topics send with zero recipients returns 202 with empty notification_ids and replays byte-identically", func(t *testing.T) {
		insertTopic(t, pool, keys.projectID, "empty-topic")
		payload := []byte(`{"channels":["push"],"content":{"title":"Nobody","body":"Empty"}}`)
		headers := map[string]string{"Idempotency-Key": "zero-topic-key"}
		status, _, firstBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/topics/empty-topic/send", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("topics zero recipients: got status %d (%s)", status, firstBody)
		}
		decoded := decodeObject(t, firstBody)
		ids, ok := decoded["notification_ids"].([]any)
		if !ok || ids == nil || len(ids) != 0 || decoded["subscriber_count"] != float64(0) {
			t.Fatalf("topics zero recipients response: %s", firstBody)
		}
		status, _, replayBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/topics/empty-topic/send", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("topics zero recipients replay: got status %d (%s)", status, replayBody)
		}
		if !bytes.Equal(firstBody, replayBody) {
			t.Fatalf("topics zero recipients replay body differs:\nfirst:  %s\nreplay: %s", firstBody, replayBody)
		}
	})

	t.Run("broadcast to all creates one rendered notification per active subscriber and completes", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-all")
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"bc-a","first_name":"Ann"}`)
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"bc-b","first_name":"Bob"}`)
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"bc-c","first_name":"Cat","is_active":false}`)
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"bc-d","first_name":"Dan"}`)
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'bc-d'", projectID); err != nil {
			t.Fatalf("deactivate bc-d: %v", err)
		}
		status, _, body := doRequest(t, client, http.MethodPost, execServer.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"Hi {{subscriber.first_name}}","body":"All"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("broadcast create: got status %d (%s)", status, body)
		}
		created := decodeObject(t, body)
		broadcastID := stringField(t, created, "id")
		if created["audience_type"] != "all" || created["subscriber_count"] != float64(2) || created["status"] != "pending" || created["notifications_created"] != float64(0) {
			t.Fatalf("broadcast create response mismatch: %s", body)
		}
		deadline := time.Now().Add(15 * time.Second)
		var current map[string]any
		for time.Now().Before(deadline) {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("broadcast get: got status %d (%s)", status, body)
			}
			current = decodeObject(t, body)
			if current["status"] == "completed" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if current["status"] != "completed" || current["notifications_created"] != float64(2) || current["completed_at"] == nil {
			t.Fatalf("broadcast did not complete: %v", current)
		}
		var titles []string
		rows, err := pool.Query(context.Background(), "SELECT n.title FROM notifications n JOIN subscribers s ON s.id = n.subscriber_id WHERE n.broadcast_id = $1 ORDER BY s.external_id ASC", broadcastID)
		if err != nil {
			t.Fatalf("list broadcast notifications: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var title string
			if err := rows.Scan(&title); err != nil {
				t.Fatalf("scan broadcast notification title: %v", err)
			}
			titles = append(titles, title)
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("iterate broadcast notifications: %v", err)
		}
		if len(titles) != 2 || titles[0] != "Hi Ann" || titles[1] != "Hi Bob" {
			t.Fatalf("broadcast notification titles: got %v, want [Hi Ann Hi Bob]", titles)
		}
	})

	t.Run("broadcast fanout re-run after completion creates no duplicate notifications", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-rerun")
		execServer, execClient, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"rerun-a","first_name":"Ann"}`)
		status, _, body := doRequest(t, client, http.MethodPost, execServer.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		deadline := time.Now().Add(15 * time.Second)
		for {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("broadcast get: got status %d (%s)", status, body)
			}
			if decodeObject(t, body)["status"] == "completed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("broadcast did not complete in time: %s", body)
			}
			time.Sleep(100 * time.Millisecond)
		}
		if _, err := execClient.Insert(context.Background(), jobs.BroadcastFanOutJobArgs{BroadcastID: broadcastID, ProjectID: projectID.String()}, &river.InsertOpts{MaxAttempts: 1}); err != nil {
			t.Fatalf("insert duplicate fanout job: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
		var notificationCount int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE broadcast_id = $1", broadcastID).Scan(&notificationCount); err != nil {
			t.Fatalf("count broadcast notifications: %v", err)
		}
		if notificationCount != 1 {
			t.Fatalf("duplicate fanout notifications: got %d, want 1", notificationCount)
		}
	})

	t.Run("broadcast create idempotency replay returns the same broadcast and conflict on a different body", func(t *testing.T) {
		payload := []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`)
		headers := map[string]string{"Idempotency-Key": "broadcast-key-1"}
		status, _, firstBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("broadcast first send: got status %d (%s)", status, firstBody)
		}
		firstID := stringField(t, decodeObject(t, firstBody), "id")
		status, _, replayBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", keys.valid, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("broadcast replay: got status %d (%s)", status, replayBody)
		}
		if !bytes.Equal(firstBody, replayBody) || stringField(t, decodeObject(t, replayBody), "id") != firstID {
			t.Fatalf("broadcast replay mismatch: first %s replay %s", firstBody, replayBody)
		}
		status, _, conflictBody := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", keys.valid, []byte(`{"channels":["in_app"],"content":{"title":"Other","body":"B"}}`), headers)
		if status != http.StatusConflict {
			t.Fatalf("broadcast conflict: got status %d (%s)", status, conflictBody)
		}
		problem := decodeObject(t, conflictBody)
		if problem["code"] != "idempotency_key_conflict" {
			t.Fatalf("broadcast conflict code: got %v (%s)", problem["code"], conflictBody)
		}
	})

	t.Run("broadcast scheduled in the future enqueues a scheduled fanout job with no notifications yet", func(t *testing.T) {
		_, key := seedExecutionProject(t, queries, "broadcast-scheduled")
		createSubscriberViaAPI(t, client, server.URL, key, `{"external_id":"sched-a","first_name":"Ann"}`)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"},"scheduled_at":"2999-01-01T00:00:00Z"}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("broadcast scheduled create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		var jobScheduledAt time.Time
		var notificationCount int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE broadcast_id = $1", broadcastID).Scan(&notificationCount); err != nil {
			t.Fatalf("count scheduled broadcast notifications: %v", err)
		}
		if notificationCount != 0 {
			t.Fatalf("scheduled broadcast notifications: got %d, want 0", notificationCount)
		}
		if err := pool.QueryRow(context.Background(), "SELECT scheduled_at FROM river_job WHERE kind = 'broadcast_fan_out' AND args->>'broadcast_id' = $1", broadcastID).Scan(&jobScheduledAt); err != nil {
			t.Fatalf("find scheduled fanout job: %v", err)
		}
		if !jobScheduledAt.After(time.Now().UTC()) {
			t.Fatalf("fanout job scheduled_at: got %v, want future", jobScheduledAt)
		}
	})

	t.Run("broadcast with an unsupported audience type returns 422 fields.audience", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", keys.valid, []byte(`{"audience":{"type":"topic"},"channels":["in_app"],"content":{"title":"T","body":"B"}}`), nil)
		assertValidationField(t, status, header, body, "audience")
	})

	t.Run("broadcast GET from another project returns 404", func(t *testing.T) {
		_, key := seedExecutionProject(t, queries, "broadcast-owner")
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("broadcast create for get test: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/broadcasts/"+broadcastID, otherKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("broadcast cross-project get: got status %d (%s)", status, body)
		}
	})

	t.Run("broadcast with zero eligible subscribers completes with zero notifications", func(t *testing.T) {
		_, key := seedExecutionProject(t, queries, "broadcast-zero")
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		status, _, body := doRequest(t, client, http.MethodPost, execServer.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("zero broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		deadline := time.Now().Add(15 * time.Second)
		for {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("zero broadcast get: got status %d (%s)", status, body)
			}
			current := decodeObject(t, body)
			if current["status"] == "completed" {
				if current["subscriber_count"] != float64(0) || current["notifications_created"] != float64(0) {
					t.Fatalf("zero broadcast completed counts: %v", current)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("zero broadcast did not complete in time: %s", body)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})

	t.Run("broadcast from a template renders per subscriber at fanout", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-template")
		insertTemplate(t, pool, projectID, "66666666-6666-6666-6666-666666666666", "bc-welcome", "*", `{"title":"Hi {{subscriber.first_name}}","body":"Deal {{deal}}"}`)
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"tmpl-a","first_name":"Ann"}`)
		status, _, body := doRequest(t, client, http.MethodPost, execServer.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"template_name":"bc-welcome","template_variables":{"deal":"Sale"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("template broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		deadline := time.Now().Add(15 * time.Second)
		for {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("template broadcast get: got status %d (%s)", status, body)
			}
			if decodeObject(t, body)["status"] == "completed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("template broadcast did not complete in time: %s", body)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var title, notificationBody string
		if err := pool.QueryRow(context.Background(), "SELECT title, body FROM notifications WHERE broadcast_id = $1", broadcastID).Scan(&title, &notificationBody); err != nil {
			t.Fatalf("read template broadcast notification: %v", err)
		}
		if title != "Hi Ann" || notificationBody != "Deal Sale" {
			t.Fatalf("template broadcast rendered: got title %q body %q, want Hi Ann / Deal Sale", title, notificationBody)
		}
	})

	t.Run("broadcast sms only alerts subscribers with a phone number", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-sms-reachable")
		insertProvider(t, pool, projectID, "fake-sms", "main-sms", "sms", `{}`, `{}`)
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry(providers.NewFakeProvider("fake-sms", "sms")))
		defer stop()
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"sms-a","phone_number":"+15550000001"}`)
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"sms-b"}`)
		status, _, body := doRequest(t, client, http.MethodPost, execServer.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["sms"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("sms broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		if got := decodeObject(t, body)["subscriber_count"]; got != float64(1) {
			t.Fatalf("sms broadcast accept count: got %v, want 1 (%s)", got, body)
		}
		deadline := time.Now().Add(15 * time.Second)
		for {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("sms broadcast get: got status %d (%s)", status, body)
			}
			current := decodeObject(t, body)
			if current["status"] == "completed" {
				if current["notifications_created"] != float64(1) {
					t.Fatalf("sms broadcast completed counts: %v", current)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("sms broadcast did not complete in time: %s", body)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var externalID string
		if err := pool.QueryRow(context.Background(), "SELECT s.external_id FROM notifications n JOIN subscribers s ON s.id = n.subscriber_id WHERE n.broadcast_id = $1", broadcastID).Scan(&externalID); err != nil {
			t.Fatalf("read sms broadcast recipient: %v", err)
		}
		if externalID != "sms-a" {
			t.Fatalf("sms broadcast recipient: got %q, want sms-a", externalID)
		}
	})

	t.Run("broadcast audience excludes subscribers created after the fanout cutoff", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-cutoff")
		createSubscriberViaAPI(t, client, server.URL, key, `{"external_id":"cut-a","first_name":"Ann"}`)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("cutoff broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		if _, err := pool.Exec(context.Background(), "UPDATE broadcasts SET audience_cutoff_at = now() WHERE id = $1", broadcastID); err != nil {
			t.Fatalf("pin broadcast cutoff: %v", err)
		}
		createSubscriberViaAPI(t, client, server.URL, key, `{"external_id":"cut-b","first_name":"Bob"}`)
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		deadline := time.Now().Add(15 * time.Second)
		for {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("cutoff broadcast get: got status %d (%s)", status, body)
			}
			current := decodeObject(t, body)
			if current["status"] == "completed" {
				if current["notifications_created"] != float64(1) || current["subscriber_count"] != float64(1) {
					t.Fatalf("cutoff broadcast completed counts: %v", current)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("cutoff broadcast did not complete in time: %s", body)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var notificationCount int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE broadcast_id = $1 AND project_id = $2", broadcastID, projectID).Scan(&notificationCount); err != nil {
			t.Fatalf("count cutoff notifications: %v", err)
		}
		if notificationCount != 1 {
			t.Fatalf("cutoff notifications: got %d, want 1", notificationCount)
		}
	})

	t.Run("broadcast cancel stops fanout with no notifications created", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-cancel")
		createSubscriberViaAPI(t, client, server.URL, key, `{"external_id":"cancel-a","first_name":"Ann"}`)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("cancel broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts/"+broadcastID+"/cancel", key, nil, nil)
		if status != http.StatusOK || decodeObject(t, body)["status"] != "cancelled" {
			t.Fatalf("cancel broadcast: got status %d (%s)", status, body)
		}
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		time.Sleep(500 * time.Millisecond)
		var notificationCount int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM notifications WHERE broadcast_id = $1 AND project_id = $2", broadcastID, projectID).Scan(&notificationCount); err != nil {
			t.Fatalf("count cancelled broadcast notifications: %v", err)
		}
		if notificationCount != 0 {
			t.Fatalf("cancelled broadcast notifications: got %d, want 0", notificationCount)
		}
		status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
		if status != http.StatusOK || decodeObject(t, body)["status"] != "cancelled" {
			t.Fatalf("cancelled broadcast get after fanout job: got status %d (%s)", status, body)
		}
	})

	t.Run("broadcasts list cursor pagination returns two pages with no overlap", func(t *testing.T) {
		_, key := seedExecutionProject(t, queries, "broadcast-list")
		payload := []byte(`{"channels":["in_app"],"content":{"title":"T","body":"B"}}`)
		ids := map[string]bool{}
		for i := 0; i < 2; i++ {
			status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/broadcasts", key, payload, nil)
			if status != http.StatusAccepted {
				t.Fatalf("list broadcast create %d: got status %d (%s)", i, status, body)
			}
			ids[stringField(t, decodeObject(t, body), "id")] = true
		}
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/broadcasts?limit=1", key, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("broadcasts list page one: got status %d (%s)", status, body)
		}
		pageOne := decodeObject(t, body)
		pageOneData, ok := pageOne["data"].([]any)
		if !ok || len(pageOneData) != 1 || pageOne["next_cursor"] == nil {
			t.Fatalf("broadcasts list page one shape: %s", body)
		}
		cursor, ok := pageOne["next_cursor"].(string)
		if !ok || cursor == "" {
			t.Fatalf("broadcasts list page one cursor: %s", body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/broadcasts?limit=1&cursor="+cursor, key, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("broadcasts list page two: got status %d (%s)", status, body)
		}
		pageTwo := decodeObject(t, body)
		pageTwoData, ok := pageTwo["data"].([]any)
		if !ok || len(pageTwoData) != 1 || pageTwo["next_cursor"] != nil {
			t.Fatalf("broadcasts list page two shape: %s", body)
		}
		firstID := pageOneData[0].(map[string]any)["id"].(string)
		secondID := pageTwoData[0].(map[string]any)["id"].(string)
		if firstID == secondID || !ids[firstID] || !ids[secondID] {
			t.Fatalf("broadcasts list pages overlap or miss: %q %q want %v", firstID, secondID, ids)
		}
	})

	t.Run("broadcast reaper marks a stuck broadcast failed", func(t *testing.T) {
		projectID, _ := seedExecutionProject(t, queries, "broadcast-stuck")
		broadcast, err := queries.CreateBroadcast(context.Background(), store.CreateBroadcastParams{
			ProjectID:         projectID,
			AudienceType:      "all",
			Channels:          []byte(`["in_app"]`),
			Priority:          "normal",
			DataPayload:       []byte(`{}`),
			TemplateVariables: []byte(`{}`),
		})
		if err != nil {
			t.Fatalf("seed stuck broadcast: %v", err)
		}
		if _, err := pool.Exec(context.Background(), "UPDATE broadcasts SET updated_at = now() - interval '1 hour' WHERE id = $1", broadcast.ID); err != nil {
			t.Fatalf("age stuck broadcast: %v", err)
		}
		_, execClient, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		if _, err := execClient.Insert(context.Background(), jobs.BroadcastReaperJobArgs{}, &river.InsertOpts{MaxAttempts: 1}); err != nil {
			t.Fatalf("insert reaper job: %v", err)
		}
		deadline := time.Now().Add(15 * time.Second)
		for {
			var status string
			if err := pool.QueryRow(context.Background(), "SELECT status FROM broadcasts WHERE id = $1", broadcast.ID).Scan(&status); err != nil {
				t.Fatalf("read stuck broadcast status: %v", err)
			}
			if status == "failed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("stuck broadcast status: got %q, want failed", status)
			}
			time.Sleep(100 * time.Millisecond)
		}
	})

	t.Run("send to an inactive subscriber returns 422 fields.subscriber_external_id", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"inactive-send-user","is_active":false}`)
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(`{"subscriber_external_id":"inactive-send-user","channels":["push"],"content":{"title":"T","body":"B"}}`), nil)
		assertValidationField(t, status, header, body, "subscriber_external_id")
	})

	t.Run("fanout_push_to_two_devices_via_fake_provider_all_sent_notification_completed_with_counts_and_completed_at", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-push-1"}
		registry := providers.NewRegistry(pushFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-fanout-push")
		providerID := insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-fanout-push-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q,"phone_number":"+15550101"}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-token-a")
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-token-b")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Hello","body":"Fanout push"}}`, externalID))
		done := pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		if done.DeliveryCount != 2 || done.SuccessCount != 2 || done.FailureCount != 0 {
			t.Fatalf("fanout push rollup counts: delivery=%d success=%d failure=%d, want 2/2/0", done.DeliveryCount, done.SuccessCount, done.FailureCount)
		}
		if !done.CompletedAt.Valid {
			t.Fatalf("fanout push completed_at not set on completed notification")
		}
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 2 {
			t.Fatalf("fanout push deliveries: got %d, want 2", len(deliveries))
		}
		for _, delivery := range deliveries {
			if delivery.Status != "sent" {
				t.Fatalf("fanout push delivery %s status: got %q, want sent", delivery.ID, delivery.Status)
			}
			if !delivery.ProviderID.Valid || delivery.ProviderID.String() != providerID.String() {
				t.Fatalf("fanout push delivery %s provider: got %v, want %s", delivery.ID, delivery.ProviderID, providerID)
			}
		}
		recorded := map[string]bool{}
		for _, message := range pushFake.Messages() {
			recorded[message.To] = true
		}
		if !recorded["exec-token-a"] || !recorded["exec-token-b"] {
			t.Fatalf("fanout push fake recorded tokens: got %v, want both exec-token-a and exec-token-b", recorded)
		}
	})

	t.Run("fanout_in_app_completes_inline_delivery_delivered_and_feed_row_with_override_category", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-fanout-inapp")
		externalID := "exec-inapp-user"
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		payload := fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["in_app"],"content":{"title":"Feed title","body":"Feed body","data_payload":{"k":"v"}},"in_app":{"category":"promo","action_url":"https://example.com/open","expires_at":"2030-01-01T00:00:00Z"}}`, externalID)
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, payload)
		done := pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		if !done.InAppCategory.Valid || done.InAppCategory.String != "promo" {
			t.Fatalf("in_app notification category override: got %v, want promo", done.InAppCategory)
		}
		if !done.InAppActionUrl.Valid || done.InAppActionUrl.String != "https://example.com/open" {
			t.Fatalf("in_app notification action_url override: got %v, want https://example.com/open", done.InAppActionUrl)
		}
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 1 || deliveries[0].Channel != "in_app" || deliveries[0].Status != "delivered" {
			t.Fatalf("in_app deliveries: got %+v, want one delivered in_app", deliveries)
		}
		subscriberUUID := mustParseTestUUID(t, subscriberID)
		var title string
		var body string
		var category string
		var actionURL pgtype.Text
		var expiresAt pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), "SELECT title, body, category, action_url, expires_at FROM in_app_notifications WHERE project_id = $1 AND subscriber_id = $2", projectID, subscriberUUID).Scan(&title, &body, &category, &actionURL, &expiresAt); err != nil {
			t.Fatalf("read in_app feed row: %v", err)
		}
		if title != "Feed title" || body != "Feed body" || category != "promo" || !actionURL.Valid || actionURL.String != "https://example.com/open" || !expiresAt.Valid {
			t.Fatalf("in_app feed row mismatch: title=%q body=%q category=%q action_url=%v expires_at=%v", title, body, category, actionURL, expiresAt)
		}
		if jobs := countExecuteJobsForProject(t, pool, projectID); jobs != 0 {
			t.Fatalf("in_app execute_delivery jobs for project: got %d, want 0", jobs)
		}
	})

	t.Run("fanout_zero_deliveries_marks_notification_failed", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-zero"}
		registry := providers.NewRegistry(pushFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-fanout-zero")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-zero-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Hello","body":"No devices"}}`, externalID))
		done := pollNotificationStatus(t, queries, projectID, notificationID, "failed", 30*time.Second)
		if done.DeliveryCount != 0 || !done.CompletedAt.Valid {
			t.Fatalf("zero fanout notification: delivery=%d completed_at valid=%v, want 0 and set", done.DeliveryCount, done.CompletedAt.Valid)
		}
		if deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID); len(deliveries) != 0 {
			t.Fatalf("zero fanout deliveries: got %d, want 0", len(deliveries))
		}
	})

	t.Run("fanout_sms_without_phone_creates_no_delivery_and_fails_notification", func(t *testing.T) {
		smsFake := providers.NewFakeProvider("fake-sms", "sms")
		smsFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-sms"}
		registry := providers.NewRegistry(smsFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-sms-nophone")
		insertProviderWithPriority(t, pool, projectID, "fake-sms", "main-sms", "sms", 0, `{}`, `{}`)
		externalID := "exec-sms-nophone-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["sms"],"content":{"title":"Hello","body":"No phone"}}`, externalID))
		done := pollNotificationStatus(t, queries, projectID, notificationID, "failed", 30*time.Second)
		if done.DeliveryCount != 0 {
			t.Fatalf("sms no-phone delivery_count: got %d, want 0", done.DeliveryCount)
		}
		if deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID); len(deliveries) != 0 {
			t.Fatalf("sms no-phone deliveries: got %d, want 0", len(deliveries))
		}
	})

	t.Run("expo_end_to_end_via_httptest_upstream_sent_with_ticket_id_as_provider_msg_id", func(t *testing.T) {
		t.Setenv("NOTI_TEST_EXPO_SECRET", "expo-secret-value")
		upstream, recordedBodies := expoUpstream(`{"data":[{"status":"ok","id":"ticket-expo-1"}]}`)
		defer upstream.Close()
		registry := providers.NewRegistry(providers.NewExpoProvider())
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-expo-ok")
		config := fmt.Sprintf(`{"endpoint":%q}`, upstream.URL+"/push")
		insertProviderWithPriority(t, pool, projectID, "expo", "main-expo", "push", 0, config, `{"access_token":"NOTI_TEST_EXPO_SECRET"}`)
		externalID := "exec-expo-ok-user"
		token := "ExponentPushToken[expo-token-ok]"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, token)
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Expo title","body":"Expo body"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 1 || deliveries[0].Status != "sent" {
			t.Fatalf("expo deliveries: got %+v, want one sent", deliveries)
		}
		if !deliveries[0].ProviderMsgID.Valid || deliveries[0].ProviderMsgID.String != "ticket-expo-1" {
			t.Fatalf("expo provider_msg_id: got %v, want ticket-expo-1", deliveries[0].ProviderMsgID)
		}
		bodies := recordedBodies()
		if len(bodies) != 1 {
			t.Fatalf("expo upstream requests: got %d, want 1", len(bodies))
		}
		payload := decodeObject(t, bodies[0])
		if payload["to"] != token || payload["title"] != "Expo title" || payload["body"] != "Expo body" || payload["priority"] != "normal" {
			t.Fatalf("expo upstream payload mismatch: %s", bodies[0])
		}
	})

	t.Run("expo_device_not_registered_fails_delivery_deactivates_device_and_fails_notification", func(t *testing.T) {
		t.Setenv("NOTI_TEST_EXPO_SECRET", "expo-secret-value")
		upstream, _ := expoUpstream(`{"data":{"status":"error","message":"device not registered","details":{"error":"DeviceNotRegistered"}}}`)
		defer upstream.Close()
		registry := providers.NewRegistry(providers.NewExpoProvider())
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-expo-unregistered")
		config := fmt.Sprintf(`{"endpoint":%q}`, upstream.URL+"/push")
		insertProviderWithPriority(t, pool, projectID, "expo", "main-expo", "push", 0, config, `{"access_token":"NOTI_TEST_EXPO_SECRET"}`)
		externalID := "exec-expo-unregistered-user"
		token := "ExponentPushToken[expo-token-gone]"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		deviceID := createDeviceViaAPI(t, client, execServer.URL, key, externalID, token)
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Expo title","body":"Expo body"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "failed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 1 || deliveries[0].Status != "failed" {
			t.Fatalf("expo unregistered deliveries: got %+v, want one failed", deliveries)
		}
		if !deliveries[0].ErrorCode.Valid || deliveries[0].ErrorCode.String != "registration-token-not-registered" {
			t.Fatalf("expo unregistered error_code: got %v, want registration-token-not-registered", deliveries[0].ErrorCode)
		}
		deviceUUID := mustParseTestUUID(t, deviceID)
		var isActive bool
		if err := pool.QueryRow(context.Background(), "SELECT is_active FROM devices WHERE id = $1", deviceUUID).Scan(&isActive); err != nil {
			t.Fatalf("read expo device after deactivation: %v", err)
		}
		if isActive {
			t.Fatalf("expo device deactivation: is_active=%v, want false", isActive)
		}
	})

	t.Run("expo_invalid_credentials_fails_without_deactivating_device", func(t *testing.T) {
		t.Setenv("NOTI_TEST_EXPO_SECRET", "expo-secret-value")
		upstream, _ := expoUpstream(`{"data":{"status":"error","message":"bad credentials","details":{"error":"InvalidCredentials"}}}`)
		defer upstream.Close()
		registry := providers.NewRegistry(providers.NewExpoProvider())
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-expo-badcreds")
		config := fmt.Sprintf(`{"endpoint":%q}`, upstream.URL+"/push")
		insertProviderWithPriority(t, pool, projectID, "expo", "main-expo", "push", 0, config, `{"access_token":"NOTI_TEST_EXPO_SECRET"}`)
		externalID := "exec-expo-badcreds-user"
		token := "ExponentPushToken[expo-token-creds]"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		deviceID := createDeviceViaAPI(t, client, execServer.URL, key, externalID, token)
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Expo title","body":"Expo body"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "failed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 1 || deliveries[0].Status != "failed" {
			t.Fatalf("expo bad creds deliveries: got %+v, want one failed", deliveries)
		}
		if !deliveries[0].ErrorCode.Valid || deliveries[0].ErrorCode.String != "invalid-credentials" {
			t.Fatalf("expo bad creds error_code: got %v, want invalid-credentials", deliveries[0].ErrorCode)
		}
		deviceUUID := mustParseTestUUID(t, deviceID)
		var isActive bool
		if err := pool.QueryRow(context.Background(), "SELECT is_active FROM devices WHERE id = $1", deviceUUID).Scan(&isActive); err != nil {
			t.Fatalf("read expo device after bad creds: %v", err)
		}
		if !isActive {
			t.Fatalf("expo bad creds device must stay active: is_active=%v, want true", isActive)
		}
	})

	t.Run("mixed_outcomes_roll_up_completed_with_success_and_failure_counts", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendFunc = func(message providers.Message) providers.Result {
			if message.To == "exec-mixed-good" {
				return providers.Result{Status: "sent", ExternalID: "ext-mixed-good"}
			}
			return providers.Result{Status: "failed", ErrorCode: "bad-token", ErrorMessage: "bad-token"}
		}
		registry := providers.NewRegistry(pushFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-mixed")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-mixed-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-mixed-good")
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-mixed-bad")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Mixed","body":"Mixed outcomes"}}`, externalID))
		done := pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		if done.DeliveryCount != 2 || done.SuccessCount != 1 || done.FailureCount != 1 {
			t.Fatalf("mixed rollup counts: delivery=%d success=%d failure=%d, want 2/1/1", done.DeliveryCount, done.SuccessCount, done.FailureCount)
		}
	})

	t.Run("retryable_failure_retries_then_succeeds_with_retry_count_advanced", func(t *testing.T) {
		var attempts atomic.Int32
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendFunc = func(message providers.Message) providers.Result {
			if attempts.Add(1) <= 2 {
				return providers.Result{Status: "failed", ErrorCode: "temp-fail", ErrorMessage: "temp-fail", Retryable: true}
			}
			return providers.Result{Status: "sent", ExternalID: "ext-after-retry"}
		}
		registry := providers.NewRegistry(pushFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-retry-ok")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-retry-ok-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-retry-token")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Retry","body":"Retry then send"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "completed", 90*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 1 || deliveries[0].Status != "sent" {
			t.Fatalf("retry-then-sent deliveries: got %+v, want one sent", deliveries)
		}
		if deliveries[0].RetryCount != 2 {
			t.Fatalf("retry-then-sent retry_count: got %d, want 2", deliveries[0].RetryCount)
		}
	})

	t.Run("retryable_exhaustion_marks_delivery_failed_terminal", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendFunc = func(message providers.Message) providers.Result {
			return providers.Result{Status: "failed", ErrorCode: "always-temp", ErrorMessage: "always-temp", Retryable: true}
		}
		registry := providers.NewRegistry(pushFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-retry-exhaust")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-retry-exhaust-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-exhaust-token")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Retry","body":"Retry exhausted"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "failed", 90*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 1 || deliveries[0].Status != "failed" {
			t.Fatalf("retry exhaustion deliveries: got %+v, want one failed", deliveries)
		}
		if deliveries[0].RetryCount != 5 {
			t.Fatalf("retry exhaustion retry_count: got %d, want 5", deliveries[0].RetryCount)
		}
	})

	t.Run("failover_creates_new_delivery_on_next_provider_and_completes", func(t *testing.T) {
		primaryFake := providers.NewFakeProvider("fake-p0", "push")
		primaryFake.SendResult = providers.Result{Status: "failed", ErrorCode: "p0-down", ErrorMessage: "p0-down"}
		secondaryFake := providers.NewFakeProvider("fake-p1", "push")
		secondaryFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-failover"}
		registry := providers.NewRegistry(primaryFake, secondaryFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-failover")
		primaryID := insertProviderWithPriority(t, pool, projectID, "fake-p0", "primary", "push", 0, `{}`, `{}`)
		secondaryID := insertProviderWithPriority(t, pool, projectID, "fake-p1", "secondary", "push", 1, `{}`, `{}`)
		externalID := "exec-failover-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-failover-token")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Failover","body":"Uses second provider"}}`, externalID))
		done := pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		if done.SuccessCount != 1 || done.FailureCount != 1 {
			t.Fatalf("failover rollup counts: success=%d failure=%d, want 1/1", done.SuccessCount, done.FailureCount)
		}
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(deliveries) != 2 {
			t.Fatalf("failover deliveries: got %d, want 2", len(deliveries))
		}
		byProvider := map[string]store.Delivery{}
		for _, delivery := range deliveries {
			byProvider[delivery.ProviderID.String()] = delivery
		}
		primaryDelivery, primaryOK := byProvider[primaryID.String()]
		secondaryDelivery, secondaryOK := byProvider[secondaryID.String()]
		if !primaryOK || primaryDelivery.Status != "failed" {
			t.Fatalf("failover primary delivery: got %+v (found=%v), want failed on primary", primaryDelivery, primaryOK)
		}
		if !secondaryOK || secondaryDelivery.Status != "sent" {
			t.Fatalf("failover secondary delivery: got %+v (found=%v), want sent on secondary", secondaryDelivery, secondaryOK)
		}
	})

	t.Run("fallback_to_sms_after_push_terminal_failure_creates_one_sms_delivery_and_completes", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendResult = providers.Result{Status: "failed", ErrorCode: "push-down", ErrorMessage: "push-down"}
		smsFake := providers.NewFakeProvider("fake-sms", "sms")
		smsFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-fallback-sms"}
		registry := providers.NewRegistry(pushFake, smsFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-fallback")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		insertProviderWithPriority(t, pool, projectID, "fake-sms", "main-sms", "sms", 0, `{}`, `{}`)
		externalID := "exec-fallback-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q,"phone_number":"+15550400"}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-fallback-token")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"fallback_to_sms":true,"content":{"title":"Fallback","body":"Push fails, sms sends"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		smsCount := 0
		for _, delivery := range deliveries {
			if delivery.Channel == "sms" {
				smsCount++
				if delivery.Status != "sent" {
					t.Fatalf("fallback sms delivery status: got %q, want sent", delivery.Status)
				}
			}
		}
		if smsCount != 1 {
			t.Fatalf("fallback sms deliveries: got %d, want exactly 1 (all: %+v)", smsCount, deliveries)
		}
	})

	t.Run("fallback_to_sms_skipped_when_sms_already_requested", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendResult = providers.Result{Status: "failed", ErrorCode: "push-down", ErrorMessage: "push-down"}
		smsFake := providers.NewFakeProvider("fake-sms", "sms")
		smsFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-requested-sms"}
		registry := providers.NewRegistry(pushFake, smsFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-fallback-skip")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		insertProviderWithPriority(t, pool, projectID, "fake-sms", "main-sms", "sms", 0, `{}`, `{}`)
		externalID := "exec-fallback-skip-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q,"phone_number":"+15550401"}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-fallback-skip-token")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push","sms"],"fallback_to_sms":true,"content":{"title":"Fallback","body":"Requested sms already sends"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
		smsCount := 0
		for _, delivery := range deliveries {
			if delivery.Channel == "sms" {
				smsCount++
			}
		}
		if smsCount != 1 {
			t.Fatalf("fallback-skipped sms deliveries: got %d, want 1 (all: %+v)", smsCount, deliveries)
		}
	})

	t.Run("concurrent_delivery_completions_roll_up_exact_counts", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-concurrent"}
		registry := providers.NewRegistry(pushFake)
		execServer, _, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-concurrent")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-concurrent-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		for i := 1; i <= 5; i++ {
			createDeviceViaAPI(t, client, execServer.URL, key, externalID, fmt.Sprintf("exec-concurrent-token-%d", i))
		}
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Concurrent","body":"Five devices"}}`, externalID))
		done := pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		if done.SuccessCount != 5 || done.DeliveryCount != 5 {
			t.Fatalf("concurrent rollup counts: delivery=%d success=%d failure=%d, want 5/5/0", done.DeliveryCount, done.SuccessCount, done.FailureCount)
		}
	})

	t.Run("duplicate_process_job_after_completion_creates_no_new_deliveries", func(t *testing.T) {
		pushFake := providers.NewFakeProvider("fake", "push")
		pushFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-duplicate"}
		registry := providers.NewRegistry(pushFake)
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-duplicate")
		insertProviderWithPriority(t, pool, projectID, "fake", "main-push", "push", 0, `{}`, `{}`)
		externalID := "exec-duplicate-user"
		createSubscriberViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"external_id":%q}`, externalID))
		createDeviceViaAPI(t, client, execServer.URL, key, externalID, "exec-duplicate-token")
		notificationID := sendNotificationViaAPI(t, client, execServer.URL, key, fmt.Sprintf(`{"subscriber_external_id":%q,"channels":["push"],"content":{"title":"Duplicate","body":"Processed twice"}}`, externalID))
		pollNotificationStatus(t, queries, projectID, notificationID, "completed", 30*time.Second)
		before := listDeliveriesForNotification(t, queries, projectID, notificationID)
		inserted, err := execClient.Insert(context.Background(), jobs.ProcessNotificationJobArgs{NotificationID: notificationID, ProjectID: projectID.String()}, &river.InsertOpts{MaxAttempts: 5})
		if err != nil {
			t.Fatalf("insert duplicate process job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		after := listDeliveriesForNotification(t, queries, projectID, notificationID)
		if len(after) != len(before) {
			t.Fatalf("duplicate process job deliveries: before %d after %d, want unchanged", len(before), len(after))
		}
	})

	var sessionUserID, firstSAT, firstSRT string
	t.Run("mint SAT happy path returns 201 Bearer pair with valid SAT claims and hashed SRT row", func(t *testing.T) {
		sessionUserID = createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"session-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint session: got status %d, want 201 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		wantKeys := []string{"access_token", "refresh_token", "token_type", "expires_in", "subscriber_id", "external_id"}
		for _, key := range wantKeys {
			if _, present := decoded[key]; !present {
				t.Fatalf("mint session body %s missing key %q", body, key)
			}
		}
		firstSAT = stringField(t, decoded, "access_token")
		firstSRT = stringField(t, decoded, "refresh_token")
		if !strings.HasPrefix(firstSAT, "ns_sat_") {
			t.Fatalf("access token %q missing ns_sat_ prefix", firstSAT)
		}
		if !strings.HasPrefix(firstSRT, "ns_srt_") {
			t.Fatalf("refresh token %q missing ns_srt_ prefix", firstSRT)
		}
		if decoded["token_type"] != "Bearer" || decoded["expires_in"] != float64(900) || decoded["subscriber_id"] != sessionUserID || decoded["external_id"] != "session-user" {
			t.Fatalf("mint session fields mismatch: %s", body)
		}
		claims := parseSATClaims(t, firstSAT, testSATSecret)
		if claims["sub"] != sessionUserID || claims["ext_id"] != "session-user" || claims["pid"] != keys.projectID.String() || claims["aud"] != "in_app" || claims["iss"] != "noti" || claims["type"] != "sat" {
			t.Fatalf("SAT claims mismatch: %v", claims)
		}
		scope, ok := claims["scope"].([]any)
		if !ok || len(scope) != 1 || scope[0] != "in_app" {
			t.Fatalf("SAT scope mismatch: %v", claims["scope"])
		}
		exp, _ := claims["exp"].(float64)
		iat, _ := claims["iat"].(float64)
		if exp-iat != 900 {
			t.Fatalf("SAT lifetime: got exp-iat %v, want 900", exp-iat)
		}
		var hashedRows int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(firstSRT)).Scan(&hashedRows); err != nil {
			t.Fatalf("count hashed SRT rows: %v", err)
		}
		if hashedRows != 1 {
			t.Fatalf("hashed SRT rows: got %d, want 1", hashedRows)
		}
		var rawRows int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM subscriber_refresh_tokens WHERE token_hash = $1", firstSRT).Scan(&rawRows); err != nil {
			t.Fatalf("count raw SRT rows: %v", err)
		}
		if rawRows != 0 {
			t.Fatalf("raw SRT rows: got %d, want 0 (SRT must be stored hashed)", rawRows)
		}
	})

	t.Run("mint for unknown subscriber returns 404 not_found", func(t *testing.T) {
		status, header, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"ghost-user"}`)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("mint for inactive subscriber returns 404 not_found", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"inactive-user","is_active":false}`)
		status, header, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"inactive-user"}`)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("mint expiry requests over server maxima are capped in response JWT and stored SRT", func(t *testing.T) {
		before := time.Now().UTC()
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user","expires_in":99999,"refresh_expires_in":99999999}`)
		after := time.Now().UTC()
		if status != http.StatusCreated {
			t.Fatalf("mint capped expiry: got status %d, want 201 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["expires_in"] != float64(3600) {
			t.Fatalf("capped expires_in: got %v, want 3600 (%s)", decoded["expires_in"], body)
		}
		claims := parseSATClaims(t, stringField(t, decoded, "access_token"), testSATSecret)
		exp, _ := claims["exp"].(float64)
		iat, _ := claims["iat"].(float64)
		if exp-iat != 3600 {
			t.Fatalf("capped SAT lifetime: got exp-iat %v, want 3600", exp-iat)
		}
		var expiresAt time.Time
		if err := pool.QueryRow(context.Background(), "SELECT expires_at FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(stringField(t, decoded, "refresh_token"))).Scan(&expiresAt); err != nil {
			t.Fatalf("read stored SRT expiry: %v", err)
		}
		earliest := before.Add(7776000 * time.Second).Add(-10 * time.Second)
		latest := after.Add(7776000 * time.Second).Add(10 * time.Second)
		if expiresAt.Before(earliest) || expiresAt.After(latest) {
			t.Fatalf("stored SRT expiry: got %v, want within [%v, %v]", expiresAt, earliest, latest)
		}
	})

	t.Run("refresh rotates to a new pair and reuse of the old SRT returns 401 invalid_token", func(t *testing.T) {
		status, _, body := refreshSessionViaAPI(t, client, server.URL, firstSRT)
		if status != http.StatusOK {
			t.Fatalf("refresh happy path: got status %d, want 200 (%s)", status, body)
		}
		rotated := decodeObject(t, body)
		rotatedSAT := stringField(t, rotated, "access_token")
		rotatedSRT := stringField(t, rotated, "refresh_token")
		if rotatedSRT == firstSRT || rotatedSAT == "" {
			t.Fatalf("refresh did not rotate token pair: %s", body)
		}
		parseSATClaims(t, rotatedSAT, testSATSecret)
		if rotated["subscriber_id"] != sessionUserID || rotated["external_id"] != "session-user" || rotated["token_type"] != "Bearer" || rotated["expires_in"] != float64(900) {
			t.Fatalf("refresh response mismatch: %s", body)
		}
		status, header, body := refreshSessionViaAPI(t, client, server.URL, firstSRT)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, _, body = refreshSessionViaAPI(t, client, server.URL, rotatedSRT)
		if status != http.StatusOK {
			t.Fatalf("second rotation with new SRT: got status %d, want 200 (%s)", status, body)
		}
		second := decodeObject(t, body)
		if stringField(t, second, "refresh_token") == rotatedSRT {
			t.Fatalf("second rotation did not rotate token pair: %s", body)
		}
	})

	t.Run("refresh with garbage expired or revoked SRT returns 401 invalid_token", func(t *testing.T) {
		status, header, body := refreshSessionViaAPI(t, client, server.URL, "ns_srt_garbage-value")
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, _, body = mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint for expired SRT case: got status %d (%s)", status, body)
		}
		expiredSRT := stringField(t, decodeObject(t, body), "refresh_token")
		if _, err := pool.Exec(context.Background(), "UPDATE subscriber_refresh_tokens SET expires_at = now() - interval '1 hour' WHERE token_hash = $1", hashRefreshToken(expiredSRT)); err != nil {
			t.Fatalf("backdate SRT expiry: %v", err)
		}
		status, header, body = refreshSessionViaAPI(t, client, server.URL, expiredSRT)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, _, body = mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint for revoked SRT case: got status %d (%s)", status, body)
		}
		revokedSRT := stringField(t, decodeObject(t, body), "refresh_token")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"session-user"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("revoke for revoked SRT case: got status %d (%s)", status, body)
		}
		status, header, body = refreshSessionViaAPI(t, client, server.URL, revokedSRT)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("revoke returns count of live refresh tokens and blocks their refresh while unknown subscriber returns 404", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"revoke-user"}`)
		_, _, bodyOne := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"revoke-user"}`)
		_, _, bodyTwo := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"revoke-user"}`)
		srtOne := stringField(t, decodeObject(t, bodyOne), "refresh_token")
		srtTwo := stringField(t, decodeObject(t, bodyTwo), "refresh_token")
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"revoke-user"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("revoke sessions: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["revoked_count"] != float64(2) || decoded["external_id"] != "revoke-user" || decoded["subscriber_id"] == nil || decoded["subscriber_id"] == "" {
			t.Fatalf("revoke response mismatch: %s", body)
		}
		for _, rawSRT := range []string{srtOne, srtTwo} {
			status, _, body = refreshSessionViaAPI(t, client, server.URL, rawSRT)
			if status != http.StatusUnauthorized {
				t.Fatalf("refresh after revoke: got status %d, want 401 (%s)", status, body)
			}
			if decodeObject(t, body)["code"] != "invalid_token" {
				t.Fatalf("refresh after revoke code: got %s, want invalid_token", body)
			}
		}
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"ghost-user"}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("outstanding SAT remains valid for feed reads after revoke-all", func(t *testing.T) {
		sat := mintSATFor(t, client, server.URL, keys.valid, "revoke-user")
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"revoke-user"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("revoke before feed check: got status %d (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", sat, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed with SAT after revoke-all: got status %d, want 200 (%s)", status, body)
		}
	})

	createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"matrix-user"}`)
	var matrixSAT string
	var matrixClaims jwt.MapClaims

	t.Run("SAT middleware rejects missing header with 401 invalid_token", func(t *testing.T) {
		matrixSAT = mintSATFor(t, client, server.URL, keys.valid, "matrix-user")
		matrixClaims = parseSATClaims(t, matrixSAT, testSATSecret)
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", matrixSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed with valid SAT: got status %d, want 200 (%s)", status, body)
		}
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", "", nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects non-Bearer scheme with 401 invalid_token", func(t *testing.T) {
		status, header, body := doRawRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", "Token "+matrixSAT, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects an ns_live_ API key with 401 invalid_token", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", keys.valid, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects a bad-signature token with 401 invalid_token", func(t *testing.T) {
		forged := craftSAT(t, cloneClaims(matrixClaims), "wrong-secret-value")
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects an expired token with 401 token_expired", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		nowSeconds := float64(time.Now().Unix())
		claims["iat"] = nowSeconds - 7200
		claims["exp"] = nowSeconds - 3600
		expired := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", expired, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "token_expired")
	})

	t.Run("SAT middleware rejects wrong audience with 401 invalid_token", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		claims["aud"] = "other_audience"
		forged := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects wrong issuer with 401 invalid_token", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		claims["iss"] = "other-issuer"
		forged := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects a token missing the in_app scope with 401 invalid_token", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		delete(claims, "scope")
		forged := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects a token whose subscriber was deactivated after mint with 401 invalid_token", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"matrix-off-user"}`)
		sat := mintSATFor(t, client, server.URL, keys.valid, "matrix-off-user")
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'matrix-off-user'", keys.projectID); err != nil {
			t.Fatalf("deactivate matrix subscriber: %v", err)
		}
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", sat, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	var feedASAT, feedBSAT string
	t.Run("feed returns only own non-archived non-expired rows newest first", func(t *testing.T) {
		feedAID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-user-a"}`)
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-user-b"}`)
		feedASAT = mintSATFor(t, client, server.URL, keys.valid, "feed-user-a")
		feedBSAT = mintSATFor(t, client, server.URL, keys.valid, "feed-user-b")
		feedBID := ""
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM subscribers WHERE project_id = $1 AND external_id = 'feed-user-b'", keys.projectID).Scan(&feedBID); err != nil {
			t.Fatalf("lookup feed user b: %v", err)
		}
		now := time.Now().UTC()
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-old", now.Add(-30*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-mid", now.Add(-20*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		_, newestNotificationID := insertInAppRow(t, pool, keys.projectID, feedAID, "A-new", now.Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-archived", now.Add(-1*time.Minute), pgtype.Timestamptz{}, nowTS, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-expired", now.Add(-5*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-time.Minute), Valid: true})
		insertInAppRow(t, pool, keys.projectID, feedBID, "B-row", now.Add(-2*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", feedASAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed for user a: got status %d, want 200 (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "A-new,A-mid,A-old" {
			t.Fatalf("feed for user a titles: got %q, want A-new,A-mid,A-old (%s)", joined, body)
		}
		first := decodeObjectValue(t, decodeObject(t, body)["data"].([]any)[0])
		if first["notification"] != newestNotificationID {
			t.Fatalf("feed item notification: got %v, want %s", first["notification"], newestNotificationID)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", feedBSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed for user b: got status %d, want 200 (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "B-row" {
			t.Fatalf("feed for user b titles: got %q, want B-row (%s)", joined, body)
		}
	})

	t.Run("feed read filter returns only read or only unread rows", func(t *testing.T) {
		var feedAID string
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM subscribers WHERE project_id = $1 AND external_id = 'feed-user-a'", keys.projectID).Scan(&feedAID); err != nil {
			t.Fatalf("lookup feed user a: %v", err)
		}
		now := time.Now().UTC()
		insertInAppRow(t, pool, keys.projectID, feedAID, "A-read", now.Add(-15*time.Minute), pgtype.Timestamptz{Time: now.Add(-14 * time.Minute), Valid: true}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?read=true", feedASAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed read=true: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "A-read" {
			t.Fatalf("feed read=true titles: got %q, want A-read (%s)", joined, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?read=false", feedASAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed read=false: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "A-new,A-mid,A-old" {
			t.Fatalf("feed read=false titles: got %q, want A-new,A-mid,A-old (%s)", joined, body)
		}
	})

	t.Run("feed cursor pagination with limit pages without overlap and rejects bad limit and bad cursor with 422", func(t *testing.T) {
		pageUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-page-user"}`)
		pageSAT := mintSATFor(t, client, server.URL, keys.valid, "feed-page-user")
		now := time.Now().UTC()
		insertInAppRow(t, pool, keys.projectID, pageUserID, "page-1", now.Add(-30*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, pageUserID, "page-2", now.Add(-20*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, pageUserID, "page-3", now.Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?limit=2", pageSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed page one: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "page-3,page-2" {
			t.Fatalf("feed page one titles: got %q, want page-3,page-2 (%s)", joined, body)
		}
		cursorValue, ok := decodeObject(t, body)["next_cursor"].(string)
		if !ok || cursorValue == "" {
			t.Fatalf("feed page one next_cursor: got %v, want non-empty string (%s)", decodeObject(t, body)["next_cursor"], body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?limit=2&cursor="+url.QueryEscape(cursorValue), pageSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed page two: got status %d (%s)", status, body)
		}
		if joined := strings.Join(feedTitles(t, body), ","); joined != "page-1" {
			t.Fatalf("feed page two titles: got %q, want page-1 (%s)", joined, body)
		}
		if decodeObject(t, body)["next_cursor"] != nil {
			t.Fatalf("feed page two next_cursor: got %v, want null (%s)", decodeObject(t, body)["next_cursor"], body)
		}
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?limit=0", pageSAT, nil, nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("feed bad limit: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["limit"]; !present {
			t.Fatalf("feed bad limit: fields missing limit (%s)", body)
		}
		status, header, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?cursor=not-a-cursor", pageSAT, nil, nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("feed bad cursor: got status %d, want 422 (%s)", status, body)
		}
		fields = problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["cursor"]; !present {
			t.Fatalf("feed bad cursor: fields missing cursor (%s)", body)
		}
	})

	t.Run("feed malformed read parameter returns 422 fields.read", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app?read=maybe", feedASAT, nil, nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("feed malformed read: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["read"]; !present {
			t.Fatalf("feed malformed read: fields missing read (%s)", body)
		}
	})

	t.Run("unread-count returns exact count and decreases after mark-read", func(t *testing.T) {
		unreadUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-unread-user"}`)
		unreadSAT := mintSATFor(t, client, server.URL, keys.valid, "feed-unread-user")
		now := time.Now().UTC()
		nowTS := pgtype.Timestamptz{Time: now, Valid: true}
		firstUnreadID, _ := insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-1", now.Add(-30*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-2", now.Add(-20*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-read", now.Add(-15*time.Minute), nowTS, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-archived", now.Add(-10*time.Minute), pgtype.Timestamptz{}, nowTS, pgtype.Timestamptz{})
		insertInAppRow(t, pool, keys.projectID, unreadUserID, "u-expired", now.Add(-5*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-time.Minute), Valid: true})
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app/unread-count", unreadSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("unread-count: got status %d (%s)", status, body)
		}
		if got := decodeObject(t, body)["count"]; got != float64(2) {
			t.Fatalf("unread-count: got %v, want 2 (%s)", got, body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+firstUnreadID+"/read", unreadSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("mark-read for unread-count: got status %d (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app/unread-count", unreadSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("unread-count after mark-read: got status %d (%s)", status, body)
		}
		if got := decodeObject(t, body)["count"]; got != float64(1) {
			t.Fatalf("unread-count after mark-read: got %v, want 1 (%s)", got, body)
		}
	})

	var readUserSAT, readUserItemID string
	t.Run("mark-read sets read_at and seen_at idempotently preserving first timestamps", func(t *testing.T) {
		readUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"feed-read-user"}`)
		readUserSAT = mintSATFor(t, client, server.URL, keys.valid, "feed-read-user")
		readUserItemID, _ = insertInAppRow(t, pool, keys.projectID, readUserID, "read-me", time.Now().UTC().Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		status, _, body := doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+readUserItemID+"/read", readUserSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("mark-read: got status %d, want 200 (%s)", status, body)
		}
		first := decodeObject(t, body)
		if first["id"] != readUserItemID || first["read_at"] == nil || first["seen_at"] == nil {
			t.Fatalf("mark-read response mismatch: %s", body)
		}
		status, _, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+readUserItemID+"/read", readUserSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("mark-read repeat: got status %d, want 200 (%s)", status, body)
		}
		second := decodeObject(t, body)
		if second["read_at"] != first["read_at"] || second["seen_at"] != first["seen_at"] {
			t.Fatalf("mark-read repeat changed timestamps: first read_at=%v seen_at=%v, second read_at=%v seen_at=%v", first["read_at"], first["seen_at"], second["read_at"], second["seen_at"])
		}
	})

	t.Run("mark-read of another subscriber item or archived item returns 404", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+readUserItemID+"/read", feedBSAT, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		var readUserID string
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM subscribers WHERE project_id = $1 AND external_id = 'feed-read-user'", keys.projectID).Scan(&readUserID); err != nil {
			t.Fatalf("lookup read user: %v", err)
		}
		archivedID, _ := insertInAppRow(t, pool, keys.projectID, readUserID, "archived-item", time.Now().UTC().Add(-5*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}, pgtype.Timestamptz{})
		status, header, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+archivedID+"/read", readUserSAT, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("same external_id in two projects has disjoint SAT feeds and cross-project actions return 404", func(t *testing.T) {
		projectAID, keyA := seedProjectKey(t, queries, "SAT Alpha", "sat-alpha")
		projectBID, keyB := seedProjectKey(t, queries, "SAT Beta", "sat-beta")
		subAID := createSubscriberViaAPI(t, client, server.URL, keyA, `{"external_id":"twin-user"}`)
		subBID := createSubscriberViaAPI(t, client, server.URL, keyB, `{"external_id":"twin-user"}`)
		itemAID, _ := insertInAppRow(t, pool, projectAID, subAID, "alpha-item", time.Now().UTC().Add(-10*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		itemBID, _ := insertInAppRow(t, pool, projectBID, subBID, "beta-item", time.Now().UTC().Add(-9*time.Minute), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		satA := mintSATFor(t, client, server.URL, keyA, "twin-user")
		satB := mintSATFor(t, client, server.URL, keyB, "twin-user")
		assertFeedContainsOnly := func(label string, sat string, wantID string, wantTitle string) {
			t.Helper()
			status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", sat, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("%s feed: got status %d (%s)", label, status, body)
			}
			data, ok := decodeObject(t, body)["data"].([]any)
			if !ok || len(data) != 1 {
				t.Fatalf("%s feed: got data %v, want exactly one row (%s)", label, decodeObject(t, body)["data"], body)
			}
			entry := decodeObjectValue(t, data[0])
			if stringField(t, entry, "id") != wantID || stringField(t, entry, "title") != wantTitle {
				t.Fatalf("%s feed row: got id %v title %v, want %s/%s", label, entry["id"], entry["title"], wantID, wantTitle)
			}
		}
		assertFeedContainsOnly("alpha SAT", satA, itemAID, "alpha-item")
		assertFeedContainsOnly("beta SAT", satB, itemBID, "beta-item")
		status, header, body := doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+itemBID+"/read", satA, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		status, header, body = doRequest(t, client, http.MethodPatch, server.URL+"/api/v1/in-app/"+itemAID+"/read", satB, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		insertTopicRow(t, pool, projectBID, "beta-only-topic", "Beta Only", pgtype.Text{})
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/beta-only-topic/subscribe", satA, []byte(`{}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("subscriber topics list returns subscribed topics with is_subscribed true", func(t *testing.T) {
		topicsUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"topics-user"}`)
		topicsSAT := mintSATFor(t, client, server.URL, keys.valid, "topics-user")
		alphaID := insertTopicRow(t, pool, keys.projectID, "alpha", "Alpha", pgtype.Text{String: "Alpha topic", Valid: true})
		betaID := insertTopicRow(t, pool, keys.projectID, "beta", "Beta", pgtype.Text{})
		insertSubscription(t, pool, keys.projectID, alphaID, topicsUserID, false)
		insertSubscription(t, pool, keys.projectID, betaID, topicsUserID, false)
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app/topics", topicsSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("subscriber topics list: got status %d (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		data, ok := decoded["data"].([]any)
		if !ok || len(data) != 2 {
			t.Fatalf("subscriber topics list: got %v, want 2 entries (%s)", decoded["data"], body)
		}
		slugs := map[string]map[string]any{}
		for _, item := range data {
			entry := decodeObjectValue(t, item)
			slugs[stringField(t, entry, "slug")] = entry
		}
		alpha, alphaOK := slugs["alpha"]
		beta, betaOK := slugs["beta"]
		if !alphaOK || !betaOK {
			t.Fatalf("subscriber topics list slugs: got %v, want alpha and beta (%s)", slugs, body)
		}
		for _, entry := range []map[string]any{alpha, beta} {
			if entry["is_subscribed"] != true {
				t.Fatalf("subscriber topic entry mismatch: %v (%s)", entry, body)
			}
		}
	})

	var newsSAT string
	var newsTopicID pgtype.UUID
	t.Run("topic subscribe new returns 201 with count incremented and repeat returns 200 already subscribed detail with count unchanged", func(t *testing.T) {
		newsTopicID = insertTopicRow(t, pool, keys.projectID, "news", "News", pgtype.Text{})
		newsUserID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"news-user"}`)
		newsSAT = mintSATFor(t, client, server.URL, keys.valid, "news-user")
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/news/subscribe", newsSAT, []byte(`{}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("topic subscribe new: got status %d, want 201 (%s)", status, body)
		}
		if got := topicSubscriberCount(t, pool, newsTopicID); got != 1 {
			t.Fatalf("topic subscriber_count after subscribe: got %d, want 1", got)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/news/subscribe", newsSAT, []byte(`{}`), nil)
		if status != http.StatusOK {
			t.Fatalf("topic subscribe repeat: got status %d, want 200 (%s)", status, body)
		}
		if got := topicSubscriberCount(t, pool, newsTopicID); got != 1 {
			t.Fatalf("topic subscriber_count after repeat subscribe: got %d, want 1", got)
		}
		_ = newsUserID
	})

	t.Run("topic unsubscribe returns 200 with count decremented and re-subscribe reactivates with count incremented", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/news/unsubscribe", newsSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("topic unsubscribe: got status %d, want 200 (%s)", status, body)
		}
		if got := topicSubscriberCount(t, pool, newsTopicID); got != 0 {
			t.Fatalf("topic subscriber_count after unsubscribe: got %d, want 0", got)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/news/subscribe", newsSAT, []byte(`{"source":"webhook","metadata":{"k":"v"}}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("topic re-subscribe: got status %d, want 201 (%s)", status, body)
		}
		if got := topicSubscriberCount(t, pool, newsTopicID); got != 1 {
			t.Fatalf("topic subscriber_count after re-subscribe: got %d, want 1", got)
		}
		var storedSource string
		if err := pool.QueryRow(context.Background(), "SELECT source FROM topic_subscriptions WHERE project_id = $1 AND topic_id = $2", keys.projectID, newsTopicID).Scan(&storedSource); err != nil {
			t.Fatalf("read reactivated subscription source: %v", err)
		}
		if storedSource != "webhook" {
			t.Fatalf("reactivated subscription source: got %q, want webhook", storedSource)
		}
	})

	var lonelySAT string
	t.Run("topic unsubscribe when not subscribed returns 404 not_subscribed", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"lonely-user"}`)
		lonelySAT = mintSATFor(t, client, server.URL, keys.valid, "lonely-user")
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/news/unsubscribe", lonelySAT, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_subscribed")
	})

	t.Run("topic subscribe for unknown slug returns 404", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/nope/subscribe", lonelySAT, []byte(`{}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("topic subscribe with invalid source returns 422 fields.source", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/topics/news/subscribe", lonelySAT, []byte(`{"source":"bogus"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("topic subscribe invalid source: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["source"]; !present {
			t.Fatalf("topic subscribe invalid source: fields missing source (%s)", body)
		}
	})

	t.Run("mint rate limit returns 429 too_many_requests with Retry-After after bucket exhausted", func(t *testing.T) {
		limitServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 2, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000}}))
		defer limitServer.Close()
		for attempt := 1; attempt <= 2; attempt++ {
			status, _, body := mintSession(t, client, limitServer.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
			if status != http.StatusCreated {
				t.Fatalf("rate limit mint attempt %d: got status %d, want 201 (%s)", attempt, status, body)
			}
		}
		status, header, body := mintSession(t, client, limitServer.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusTooManyRequests {
			t.Fatalf("rate limit mint attempt 3: got status %d, want 429 (%s)", status, body)
		}
		assertProblemCodeBytes(t, status, header, body, http.StatusTooManyRequests, "too_many_requests")
		retryAfter, err := strconv.Atoi(header.Get("Retry-After"))
		if err != nil || retryAfter < 1 {
			t.Fatalf("rate limit Retry-After: got %q, want integer >= 1", header.Get("Retry-After"))
		}
	})

	t.Run("scheduled_dispatch_moves_due_notifications_to_pending_and_enqueues_processing", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-dispatch-due")
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"exec-dispatch-due-user"}`)
		dueID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(-time.Minute))
		futureID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(time.Hour))
		inserted, err := execClient.Insert(context.Background(), jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert dispatch job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		pollNotificationStatus(t, queries, projectID, dueID, "completed", 30*time.Second)
		deliveries := listDeliveriesForNotification(t, queries, projectID, dueID)
		if len(deliveries) != 1 || deliveries[0].Channel != "in_app" || deliveries[0].Status != "delivered" {
			t.Fatalf("dispatched due deliveries: got %+v, want one delivered in_app", deliveries)
		}
		if got := countRiverJobsForNotification(t, pool, dueID); got != 1 {
			t.Fatalf("process jobs for due notification: got %d, want 1", got)
		}
		future, err := queries.GetNotificationByID(context.Background(), store.GetNotificationByIDParams{ID: mustParseTestUUID(t, futureID), ProjectID: projectID})
		if err != nil {
			t.Fatalf("get future scheduled notification: %v", err)
		}
		if future.Status != "scheduled" {
			t.Fatalf("future notification status: got %q, want scheduled", future.Status)
		}
		if got := countRiverJobsForNotification(t, pool, futureID); got != 0 {
			t.Fatalf("process jobs for future notification: got %d, want 0", got)
		}
	})

	t.Run("scheduled_dispatch_double_run_dispatches_each_notification_exactly_once", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-dispatch-double")
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"exec-dispatch-double-user"}`)
		firstID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(-2*time.Minute))
		secondID := insertScheduledNotificationRow(t, pool, projectID, subscriberID, time.Now().UTC().Add(-time.Minute))
		firstInserted, err := execClient.Insert(context.Background(), jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert first dispatch job: %v", err)
		}
		secondInserted, err := execClient.Insert(context.Background(), jobs.DispatchScheduledJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert second dispatch job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, firstInserted.Job.ID, 30*time.Second)
		waitForRiverJobCompleted(t, pool, secondInserted.Job.ID, 30*time.Second)
		pollNotificationStatus(t, queries, projectID, firstID, "completed", 30*time.Second)
		pollNotificationStatus(t, queries, projectID, secondID, "completed", 30*time.Second)
		for _, notificationID := range []string{firstID, secondID} {
			deliveries := listDeliveriesForNotification(t, queries, projectID, notificationID)
			if len(deliveries) != 1 {
				t.Fatalf("deliveries for %s: got %d, want exactly 1", notificationID, len(deliveries))
			}
			if got := countRiverJobsForNotification(t, pool, notificationID); got != 1 {
				t.Fatalf("process jobs for %s: got %d, want exactly 1", notificationID, got)
			}
		}
	})

	t.Run("in_app_archiver_archives_expired_and_stale_rows_only", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		execServer, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, key := seedExecutionProject(t, queries, "exec-archiver")
		subscriberID := createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"exec-archiver-user"}`)
		now := time.Now().UTC()
		sentinel := pgtype.Timestamptz{Time: now.Add(-72 * time.Hour).Truncate(time.Second), Valid: true}
		expiredID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-expired", now, pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true})
		staleID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-stale", now.Add(-31*24*time.Hour), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		freshID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-fresh", now, pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{})
		futureExpiryID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-future-expiry", now.Add(-40*24*time.Hour), pgtype.Timestamptz{}, pgtype.Timestamptz{}, pgtype.Timestamptz{Time: now.Add(24 * time.Hour), Valid: true})
		alreadyID, _ := insertInAppRow(t, pool, projectID, subscriberID, "archiver-already", now.Add(-40*24*time.Hour), pgtype.Timestamptz{}, sentinel, pgtype.Timestamptz{Time: now.Add(-24 * time.Hour), Valid: true})
		inserted, err := execClient.Insert(context.Background(), jobs.ArchiveExpiredInAppJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert archive job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		readArchivedAt := func(feedID string) pgtype.Timestamptz {
			t.Helper()
			var archivedAt pgtype.Timestamptz
			if err := pool.QueryRow(context.Background(), "SELECT archived_at FROM in_app_notifications WHERE id = $1", mustParseTestUUID(t, feedID)).Scan(&archivedAt); err != nil {
				t.Fatalf("read archived_at for %s: %v", feedID, err)
			}
			return archivedAt
		}
		if !readArchivedAt(expiredID).Valid {
			t.Fatal("expired in-app row was not archived")
		}
		if !readArchivedAt(staleID).Valid {
			t.Fatal("stale in-app row was not archived")
		}
		if readArchivedAt(freshID).Valid {
			t.Fatal("fresh in-app row was archived")
		}
		if readArchivedAt(futureExpiryID).Valid {
			t.Fatal("future-expiry in-app row was archived")
		}
		if got := readArchivedAt(alreadyID); !got.Valid || !got.Time.Equal(sentinel.Time) {
			t.Fatalf("already-archived row timestamp: got %v, want unchanged sentinel %v", got, sentinel.Time)
		}
	})

	t.Run("idempotency_cleanup_deletes_only_expired_keys", func(t *testing.T) {
		registry := providers.NewRegistry(providers.NewFakeProvider("fake", "push"))
		_, execClient, stop := startExecutionServer(t, pool, queries, registry)
		defer stop()
		projectID, _ := seedExecutionProject(t, queries, "exec-idem-cleanup")
		now := time.Now().UTC()
		if _, err := pool.Exec(context.Background(), "INSERT INTO idempotency_keys (project_id, key, request_hash, expires_at) VALUES ($1, 'cleanup-expired', 'hash-expired', $2), ($1, 'cleanup-live', 'hash-live', $3)", projectID, now.Add(-time.Hour), now.Add(time.Hour)); err != nil {
			t.Fatalf("seed idempotency rows: %v", err)
		}
		inserted, err := execClient.Insert(context.Background(), jobs.CleanupIdempotencyJobArgs{}, &river.InsertOpts{})
		if err != nil {
			t.Fatalf("insert cleanup job: %v", err)
		}
		waitForRiverJobCompleted(t, pool, inserted.Job.ID, 30*time.Second)
		var remaining int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys WHERE project_id = $1 AND key = 'cleanup-expired'", projectID).Scan(&remaining); err != nil {
			t.Fatalf("count expired idempotency rows: %v", err)
		}
		if remaining != 0 {
			t.Fatalf("expired idempotency rows remaining: got %d, want 0", remaining)
		}
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM idempotency_keys WHERE project_id = $1 AND key = 'cleanup-live'", projectID).Scan(&remaining); err != nil {
			t.Fatalf("count live idempotency rows: %v", err)
		}
		if remaining != 1 {
			t.Fatalf("live idempotency rows remaining: got %d, want 1", remaining)
		}
	})

	t.Run("send_rate_limit_returns_429_with_retry_after_after_injected_budget_exhausted", func(t *testing.T) {
		limitServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: pool, Queries: queries, RiverClient: riverClient, Registry: registry, SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 2}}))
		defer limitServer.Close()
		createSubscriberViaAPI(t, client, limitServer.URL, keys.valid, `{"external_id":"send-limit-user"}`)
		for attempt := 1; attempt <= 2; attempt++ {
			payload := fmt.Sprintf(`{"subscriber_external_id":"send-limit-user","channels":["in_app"],"content":{"title":"Limit %d","body":"Body"}}`, attempt)
			status, _, body := doRequest(t, client, http.MethodPost, limitServer.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
			if status != http.StatusAccepted {
				t.Fatalf("send rate limit attempt %d: got status %d, want 202 (%s)", attempt, status, body)
			}
		}
		payload := `{"subscriber_external_id":"send-limit-user","channels":["in_app"],"content":{"title":"Limit 3","body":"Body"}}`
		status, header, body := doRequest(t, client, http.MethodPost, limitServer.URL+"/api/v1/notifications/send", keys.valid, []byte(payload), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusTooManyRequests, "too_many_requests")
		retryAfter, err := strconv.Atoi(header.Get("Retry-After"))
		if err != nil || retryAfter < 1 {
			t.Fatalf("send rate limit Retry-After: got %q, want integer >= 1", header.Get("Retry-After"))
		}
	})

	t.Run("inactive_subscriber_matrix", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"inactive-matrix-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"inactive-matrix-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint before deactivation: got status %d, want 201 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		sat := stringField(t, decoded, "access_token")
		srt := stringField(t, decoded, "refresh_token")
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'inactive-matrix-user'", keys.projectID); err != nil {
			t.Fatalf("deactivate subscriber: %v", err)
		}
		status, header, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"inactive-matrix-user"}`)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"inactive-matrix-user"}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		status, header, body = doRawRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", "Bearer "+sat, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, header, body = refreshSessionViaAPI(t, client, server.URL, srt)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		var revokedAt pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), "SELECT revoked_at FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(srt)).Scan(&revokedAt); err != nil {
			t.Fatalf("read inactive-matrix SRT row: %v", err)
		}
		if revokedAt.Valid {
			t.Fatalf("refresh after deactivation rotated the SRT: revoked_at = %v, want NULL", revokedAt.Time)
		}
	})

	t.Run("refresh_for_inactive_subscriber_returns_401_and_does_not_rotate", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"refresh-inactive-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"refresh-inactive-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint for refresh-inactive user: got status %d, want 201 (%s)", status, body)
		}
		srt := stringField(t, decodeObject(t, body), "refresh_token")
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'refresh-inactive-user'", keys.projectID); err != nil {
			t.Fatalf("deactivate subscriber: %v", err)
		}
		status, header, body := refreshSessionViaAPI(t, client, server.URL, srt)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		var revokedAt pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), "SELECT revoked_at FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(srt)).Scan(&revokedAt); err != nil {
			t.Fatalf("read refresh-inactive SRT row: %v", err)
		}
		if revokedAt.Valid {
			t.Fatalf("refresh for inactive subscriber rotated the SRT: revoked_at = %v, want NULL", revokedAt.Time)
		}
	})

	t.Run("sat_jti_present_and_same_second_mints_differ", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"jti-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"jti-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("first jti mint: got status %d, want 201 (%s)", status, body)
		}
		firstToken := stringField(t, decodeObject(t, body), "access_token")
		status, _, body = mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"jti-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("second jti mint: got status %d, want 201 (%s)", status, body)
		}
		secondToken := stringField(t, decodeObject(t, body), "access_token")
		if firstToken == secondToken {
			t.Fatal("back-to-back mints produced identical access tokens")
		}
		firstClaims := parseSATClaims(t, firstToken, testSATSecret)
		secondClaims := parseSATClaims(t, secondToken, testSATSecret)
		firstJTI, _ := firstClaims["jti"].(string)
		secondJTI, _ := secondClaims["jti"].(string)
		if firstJTI == "" || secondJTI == "" {
			t.Fatalf("SAT jti missing or empty: first %q second %q", firstJTI, secondJTI)
		}
		if firstJTI == secondJTI {
			t.Fatalf("back-to-back mints share jti %q", firstJTI)
		}
	})

	t.Run("serve fails fast when NOTI_DATABASE_URL is unset", func(t *testing.T) {
		binary := buildBinary(t)
		stderr := runBinaryExpectFailure(t, binary, []string{"serve"}, []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_ENV=dev",
		})
		if !strings.Contains(stderr, "NOTI_DATABASE_URL") {
			t.Fatalf("stderr %q does not name NOTI_DATABASE_URL", stderr)
		}
	})

	t.Run("serve fails fast in dev when NOTI_SAT_SECRET is unset", func(t *testing.T) {
		binary := buildBinary(t)
		stderr := runBinaryExpectFailure(t, binary, []string{"serve"}, []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_ENV=dev",
			"NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable",
		})
		if !strings.Contains(stderr, "NOTI_SAT_SECRET") {
			t.Fatalf("stderr %q does not name NOTI_SAT_SECRET", stderr)
		}
	})

	t.Run("migrate does not require NOTI_SAT_SECRET outside dev", func(t *testing.T) {
		binary := buildBinary(t)
		stderr := runBinaryExpectFailure(t, binary, []string{"migrate"}, []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			"NOTI_DATABASE_URL=postgres://noti:noti@127.0.0.1:1/noti?sslmode=disable&connect_timeout=2",
		})
		if strings.Contains(stderr, "NOTI_SAT_SECRET") {
			t.Fatalf("migrate stderr %q must not require NOTI_SAT_SECRET", stderr)
		}
	})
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
	templateID, valid := parseTestUUID(id)
	if !valid {
		t.Fatalf("parse template id %s", id)
	}
	if _, err := pool.Exec(context.Background(), "INSERT INTO templates (id, project_id, name, channel, content, variables, version) VALUES ($1, $2, $3, $4, $5::jsonb, '{}'::jsonb, 1)", templateID, projectID, name, channel, content); err != nil {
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

func runBinaryExpectFailure(t *testing.T, binary string, args []string, env []string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.Stdout = &strings.Builder{}
	err := cmd.Run()
	if err == nil {
		t.Fatalf("noti serve unexpectedly succeeded with env %v", env)
	}
	if ctx.Err() != nil {
		t.Fatalf("noti serve did not exit promptly: %v (stderr %q)", ctx.Err(), stderr.String())
	}
	return stderr.String()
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
