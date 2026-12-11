// old notification insert shape stores a database generated batch id
// project key on admin send rejected 401 and admin key on runtime send rejected 401
// read credential cannot send or preview via bearer or cookie 403
// send credential sends but configuration mutations fail 403
// cookie send without csrf fails 403 and bearer send succeeds without csrf
// subscriber send creates one notification with admin key id batch id and expected deliveries
// topic send creates one notification per active subscriber sharing batch and admin key
// empty topic send returns 202 with zero recipients and no batch rows
// idempotency replay returns stored response creates nothing conflict 409 and new key new batch
// idempotent replay succeeds after the send rate limit is exhausted
// idempotent replay returns the stored response after the subscriber becomes inactive
// topic send contract omits subscriber_external_id
// admin validation matches runtime field keys for unknown subscriber template channel provider and content
// topic preview audience count matches created rows and recipient count counts reachable subscribers
// push deliveries count active devices and fallback creates sms after terminal push failure
// subscriber preview reports reachability flags without profile values
// everyone preview matches broadcast expected count
// broadcast records actor on broadcast and children
// cancel stops broadcast fan out
// notification list is project scoped newest first cursor stable and filters narrow
// notification list rejects an invalid limit status channel batch cursor
// notification detail returns 404 for an unknown id
// batch summary counts match rows and unknown batch is 404
// broadcast list rejects an invalid limit or cursor
// broadcast detail returns 404 for an unknown id
// admin responses redact delivery targets error text secrets and subscriber profile values
// send per minute limit returns 429 with retry after and preview is exempt
// cli creates a send scoped admin key that sends

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/ossydotpy/noti/server/internal/httpapi"
	"github.com/ossydotpy/noti/server/internal/migrate"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

type sendingFixture struct {
	t            *testing.T
	pool         *pgxpool.Pool
	queries      *store.Queries
	server       *httptest.Server
	client       *http.Client
	fullKey      string
	fullRow      store.AdminKey
	sendKey      string
	sendRow      store.AdminKey
	readKey      string
	readRow      store.AdminKey
	mainProject  store.Project
	bareProject  store.Project
	otherProject store.Project
	redact       store.Project
	fallback     store.Project
	idem         store.Project
	aliceID      pgtype.UUID
	bobID        pgtype.UUID
	carolID      pgtype.UUID
	daveID       pgtype.UUID
	unsubID      pgtype.UUID
	newsTopicID  pgtype.UUID
	databaseURL  string
	registryBox  *providers.Registry
	otherNotify  string
	otherBatch   string
	missingBatch string
}

func TestAdminSending(t *testing.T) {
	f := newSendingFixture(t)

	t.Run("old notification insert shape stores a database generated batch id", func(t *testing.T) {
		var id, batchID, adminKeyID pgtype.UUID
		err := f.pool.QueryRow(context.Background(), `INSERT INTO notifications (project_id, subscriber_id, channels, data_payload) VALUES ($1, $2, '["in_app"]'::jsonb, '{}'::jsonb) RETURNING id, batch_id, admin_key_id`, f.mainProject.ID, f.aliceID).Scan(&id, &batchID, &adminKeyID)
		if err != nil {
			t.Fatalf("insert notification with pre-migration shape: %v", err)
		}
		if !batchID.Valid {
			t.Fatalf("database generated batch_id is null")
		}
		if batchID == id {
			t.Fatalf("database generated batch_id equals notification id %s", id)
		}
		if adminKeyID.Valid {
			t.Fatalf("runtime insert admin_key_id is set to %s", adminKeyID)
		}
	})

	t.Run("project key on admin send rejected 401 and admin key on runtime send rejected 401", func(t *testing.T) {
		_, projectKey := seedProjectKey(t, f.queries, "Cross Send", "cross-send")
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/notifications/send", projectKey, []byte(`{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Hello"}}`), nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("project key on admin send: got status %d, want 401 (%s)", status, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/notifications/send", f.fullKey, []byte(`{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Hello"}}`), nil)
		if status != http.StatusUnauthorized {
			t.Fatalf("admin key on runtime send: got status %d, want 401 (%s)", status, body)
		}
	})

	t.Run("read credential cannot send or preview via bearer or cookie 403", func(t *testing.T) {
		loginStatus, loginHeader, loginBody := adminLogin(t, f.client, f.server.URL, f.readKey)
		if loginStatus != http.StatusOK {
			t.Fatalf("read login: got status %d (%s)", loginStatus, loginBody)
		}
		cookie := sessionCookieHeader(t, loginHeader)
		csrf := stringField(t, decodeObject(t, loginBody), "csrf_token")
		paths := []struct {
			path string
			body string
		}{
			{"/api/v1/admin/projects/send-app/notifications/send", `{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Hello"}}`},
			{"/api/v1/admin/projects/send-app/topics/news/send", `{"channels":["in_app"],"content":{"body":"Hello"}}`},
			{"/api/v1/admin/projects/send-app/broadcasts", `{"channels":["in_app"],"content":{"body":"Hello"}}`},
			{"/api/v1/admin/projects/send-app/send/preview", `{"audience":{"type":"subscriber","subscriber_external_id":"alice"},"channels":["in_app"]}`},
		}
		for _, entry := range paths {
			status, _, body := f.request(http.MethodPost, entry.path, f.readKey, []byte(entry.body), nil)
			if status != http.StatusForbidden {
				t.Fatalf("read bearer %s: got status %d, want 403 (%s)", entry.path, status, body)
			}
			status, _, body = f.request(http.MethodPost, entry.path, "", []byte(entry.body), map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
			if status != http.StatusForbidden {
				t.Fatalf("read cookie %s: got status %d, want 403 (%s)", entry.path, status, body)
			}
		}
		status, _, body := f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications", f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("read notification list: got status %d, want 200 (%s)", status, body)
		}
	})

	t.Run("send credential sends but configuration mutations fail 403", func(t *testing.T) {
		status, _, body := f.sendSubscriber("send-app", f.sendKey, `{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Send scope hello"}}`, nil)
		if status != http.StatusAccepted {
			t.Fatalf("send scope subscriber send: got status %d, want 202 (%s)", status, body)
		}
		loginStatus, loginHeader, loginBody := adminLogin(t, f.client, f.server.URL, f.sendKey)
		if loginStatus != http.StatusOK {
			t.Fatalf("send scope login: got status %d (%s)", loginStatus, loginBody)
		}
		cookie := sessionCookieHeader(t, loginHeader)
		csrf := stringField(t, decodeObject(t, loginBody), "csrf_token")
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/notifications/send", "", []byte(`{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Send scope cookie"}}`), map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
		if status != http.StatusAccepted {
			t.Fatalf("send scope cookie send: got status %d, want 202 (%s)", status, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/topics", "", []byte(`{"name":"Nope"}`), map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
		if status != http.StatusForbidden {
			t.Fatalf("send scope cookie config mutation: got status %d, want 403 (%s)", status, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/send/preview", f.sendKey, []byte(`{"audience":{"type":"subscriber","subscriber_external_id":"alice"},"channels":["in_app"]}`), nil)
		if status != http.StatusOK {
			t.Fatalf("send scope preview: got status %d, want 200 (%s)", status, body)
		}
		mutations := []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodPost, "/api/v1/admin/projects/send-app/providers", `{"type":"fake","name":"nope","config":{}}`},
			{http.MethodPut, "/api/v1/admin/projects/send-app/templates/welcome", `{"channel":"*","content":{"body":"Nope"}}`},
			{http.MethodPost, "/api/v1/admin/projects/send-app/topics", `{"name":"Nope"}`},
			{http.MethodPost, "/api/v1/admin/projects/send-app/api-keys", `{"name":"nope"}`},
			{http.MethodDelete, "/api/v1/admin/projects/send-app/providers/fake/main-push", ""},
		}
		for _, mutation := range mutations {
			var requestBody []byte
			if mutation.body != "" {
				requestBody = []byte(mutation.body)
			}
			status, _, body := f.request(mutation.method, mutation.path, f.sendKey, requestBody, nil)
			if status != http.StatusForbidden {
				t.Fatalf("send scope %s %s: got status %d, want 403 (%s)", mutation.method, mutation.path, status, body)
			}
		}
		reads := []string{
			"/api/v1/admin/projects/send-app/providers",
			"/api/v1/admin/projects/send-app/templates",
			"/api/v1/admin/projects/send-app/topics",
			"/api/v1/admin/projects/send-app/api-keys",
		}
		for _, path := range reads {
			status, _, body := f.request(http.MethodGet, path, f.sendKey, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("send scope read %s: got status %d, want 200 (%s)", path, status, body)
			}
		}
	})

	t.Run("cli creates a send scoped admin key that sends", func(t *testing.T) {
		binary := buildBinary(t)
		created := resourceRunExpectSuccess(t, binary, f.databaseURL, nil, "admin", "create", "--name", "cli-sender", "--scope", "send")
		raw := strings.TrimSpace(created.stdout)
		if !strings.HasPrefix(raw, "ns_admin_") {
			t.Fatalf("admin create stdout %q does not look like a raw admin key", created.stdout)
		}
		status, _, body := f.request(http.MethodGet, "/api/v1/admin/session/whoami", raw, nil, nil)
		if status != http.StatusOK || decodeObject(t, body)["scope"] != "send" {
			t.Fatalf("send scoped whoami: got status %d body %s, want 200 send", status, body)
		}
		status, _, body = f.sendSubscriber("send-app", raw, `{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"CLI send scope"}}`, nil)
		if status != http.StatusAccepted {
			t.Fatalf("cli send scope send: got status %d, want 202 (%s)", status, body)
		}
	})

	t.Run("cookie send without csrf fails 403 and bearer send succeeds without csrf", func(t *testing.T) {
		loginStatus, loginHeader, loginBody := adminLogin(t, f.client, f.server.URL, f.fullKey)
		if loginStatus != http.StatusOK {
			t.Fatalf("full login: got status %d (%s)", loginStatus, loginBody)
		}
		cookie := sessionCookieHeader(t, loginHeader)
		csrf := stringField(t, decodeObject(t, loginBody), "csrf_token")
		payload := []byte(`{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"CSRF hello"}}`)
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/notifications/send", "", payload, map[string]string{"Cookie": cookie})
		if status != http.StatusForbidden {
			t.Fatalf("cookie send without csrf: got status %d, want 403 (%s)", status, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/notifications/send", "", payload, map[string]string{"Cookie": cookie, "X-CSRF-Token": csrf})
		if status != http.StatusAccepted {
			t.Fatalf("cookie send with csrf: got status %d, want 202 (%s)", status, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/notifications/send", f.fullKey, payload, nil)
		if status != http.StatusAccepted {
			t.Fatalf("bearer send without csrf: got status %d, want 202 (%s)", status, body)
		}
	})

	t.Run("subscriber send creates one notification with admin key id batch id and expected deliveries", func(t *testing.T) {
		before := sendingCount(t, f.pool, "notifications", f.mainProject.ID)
		status, _, body := f.sendSubscriber("send-app", f.fullKey, `{"subscriber_external_id":"alice","channels":["push"],"content":{"title":"Hi","body":"Subscriber send"}}`, map[string]string{"Idempotency-Key": "subscriber-send-1"})
		if status != http.StatusAccepted {
			t.Fatalf("admin subscriber send: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		notificationID := stringField(t, decoded, "id")
		batchID := stringField(t, decoded, "batch_id")
		if decoded["subscriber_external_id"] != "alice" {
			t.Fatalf("admin subscriber send subscriber_external_id: got %v, want alice (%s)", decoded["subscriber_external_id"], body)
		}
		if decoded["admin_key_name"] != f.fullRow.Name {
			t.Fatalf("admin subscriber send admin_key_name: got %v, want %s (%s)", decoded["admin_key_name"], f.fullRow.Name, body)
		}
		if after := sendingCount(t, f.pool, "notifications", f.mainProject.ID); after != before+1 {
			t.Fatalf("admin subscriber send notification rows: got %d, want %d", after, before+1)
		}
		sendingAssertNotification(t, f.pool, f.mainProject.ID, notificationID, batchID, f.fullRow.ID)
		done := pollNotificationStatus(t, f.queries, f.mainProject.ID, notificationID, "completed", 30*time.Second)
		if done.DeliveryCount != 1 {
			t.Fatalf("subscriber send delivery_count: got %d, want 1", done.DeliveryCount)
		}
	})

	t.Run("topic send creates one notification per active subscriber sharing batch and admin key", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/topics/news/send", f.fullKey, []byte(`{"channels":["in_app"],"content":{"title":"News","body":"Topic send"}}`), map[string]string{"Idempotency-Key": "topic-send-1"})
		if status != http.StatusAccepted {
			t.Fatalf("admin topic send: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		batchID := stringField(t, decoded, "batch_id")
		if decoded["topic_slug"] != "news" {
			t.Fatalf("admin topic send topic_slug: got %v, want news (%s)", decoded["topic_slug"], body)
		}
		if decoded["subscriber_count"] != float64(3) {
			t.Fatalf("admin topic send subscriber_count: got %v, want 3 (%s)", decoded["subscriber_count"], body)
		}
		ids := sendingStringArray(t, decoded["notification_ids"])
		if len(ids) != 3 {
			t.Fatalf("admin topic send notification_ids: got %d, want 3 (%s)", len(ids), body)
		}
		for _, id := range ids {
			sendingAssertNotification(t, f.pool, f.mainProject.ID, id, batchID, f.fullRow.ID)
			pollNotificationStatus(t, f.queries, f.mainProject.ID, id, "completed", 30*time.Second)
		}
		if rows := sendingCountBatch(t, f.pool, f.mainProject.ID, batchID); rows != 3 {
			t.Fatalf("topic send rows for batch: got %d, want 3", rows)
		}
	})

	t.Run("empty topic send returns 202 with zero recipients and no batch rows", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/topics/empty/send", f.fullKey, []byte(`{"channels":["in_app"],"content":{"body":"Nothing"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("empty topic send: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["subscriber_count"] != float64(0) {
			t.Fatalf("empty topic send subscriber_count: got %v, want 0 (%s)", decoded["subscriber_count"], body)
		}
		if ids := sendingStringArray(t, decoded["notification_ids"]); len(ids) != 0 {
			t.Fatalf("empty topic send notification_ids: got %v, want empty", ids)
		}
		batchID := stringField(t, decoded, "batch_id")
		if rows := sendingCountBatch(t, f.pool, f.mainProject.ID, batchID); rows != 0 {
			t.Fatalf("empty topic send batch rows: got %d, want 0", rows)
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications/batches/"+batchID, f.fullKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("empty topic batch summary: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("idempotency replay returns stored response creates nothing conflict 409 and new key new batch", func(t *testing.T) {
		before := sendingCount(t, f.pool, "notifications", f.idem.ID)
		payload := []byte(`{"subscriber_external_id":"idem-user","channels":["in_app"],"content":{"body":"Idempotent"}}`)
		headers := map[string]string{"Idempotency-Key": "idem-1"}
		status, _, first := f.request(http.MethodPost, "/api/v1/admin/projects/idem-app/notifications/send", f.fullKey, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("idempotent first send: got status %d, want 202 (%s)", status, first)
		}
		firstBatch := stringField(t, decodeObject(t, first), "batch_id")
		status, _, replay := f.request(http.MethodPost, "/api/v1/admin/projects/idem-app/notifications/send", f.fullKey, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("idempotent replay: got status %d, want 202 (%s)", status, replay)
		}
		if string(replay) != string(first) {
			t.Fatalf("idempotent replay body differs: first %s replay %s", first, replay)
		}
		if after := sendingCount(t, f.pool, "notifications", f.idem.ID); after != before+1 {
			t.Fatalf("idempotent replay rows: got %d, want %d", after, before+1)
		}
		status, header, body := f.request(http.MethodPost, "/api/v1/admin/projects/idem-app/notifications/send", f.fullKey, []byte(`{"subscriber_external_id":"idem-user","channels":["in_app"],"content":{"body":"Different"}}`), headers)
		if status != http.StatusConflict {
			t.Fatalf("idempotency conflict: got status %d, want 409 (%s)", status, body)
		}
		if code := decodeObject(t, body)["code"]; code != "idempotency_key_conflict" {
			t.Fatalf("idempotency conflict code: got %v, want idempotency_key_conflict (%s) header %v", code, body, header)
		}
		status, _, second := f.request(http.MethodPost, "/api/v1/admin/projects/idem-app/notifications/send", f.fullKey, payload, map[string]string{"Idempotency-Key": "idem-2"})
		if status != http.StatusAccepted {
			t.Fatalf("idempotent new key send: got status %d, want 202 (%s)", status, second)
		}
		secondBatch := stringField(t, decodeObject(t, second), "batch_id")
		if secondBatch == firstBatch {
			t.Fatalf("new idempotency key reused batch %s", firstBatch)
		}
		if after := sendingCount(t, f.pool, "notifications", f.idem.ID); after != before+2 {
			t.Fatalf("new idempotency key rows: got %d, want %d", after, before+2)
		}
	})

	t.Run("idempotent replay succeeds after the send rate limit is exhausted", func(t *testing.T) {
		replayKey, _ := seedAdminKeyRow(t, f.queries, "replay-limit-key", "full", pgtype.Timestamptz{}, pgtype.Timestamptz{})
		limitedRiver, err := river.NewClient(riverpgxv5.New(f.pool), &river.Config{SkipUnknownJobCheck: true})
		if err != nil {
			t.Fatalf("construct replay river client: %v", err)
		}
		limitedServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: f.pool, Queries: f.queries, RiverClient: limitedRiver, Registry: f.registry(), SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 1}}))
		defer limitedServer.Close()
		payload := []byte(`{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Replay limit"}}`)
		headers := map[string]string{"Idempotency-Key": "replay-limit-1"}
		before := sendingCount(t, f.pool, "notifications", f.mainProject.ID)
		status, _, first := doRequest(t, f.client, http.MethodPost, limitedServer.URL+"/api/v1/admin/projects/send-app/notifications/send", replayKey, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("replay limit first send: got status %d, want 202 (%s)", status, first)
		}
		status, _, replay := doRequest(t, f.client, http.MethodPost, limitedServer.URL+"/api/v1/admin/projects/send-app/notifications/send", replayKey, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("replay after rate limit: got status %d, want 202 (%s)", status, replay)
		}
		if string(replay) != string(first) {
			t.Fatalf("replay after rate limit body differs: first %s replay %s", first, replay)
		}
		if after := sendingCount(t, f.pool, "notifications", f.mainProject.ID); after != before+1 {
			t.Fatalf("replay after rate limit rows: got %d, want %d", after, before+1)
		}
		status, header, body := doRequest(t, f.client, http.MethodPost, limitedServer.URL+"/api/v1/admin/projects/send-app/notifications/send", replayKey, payload, map[string]string{"Idempotency-Key": "replay-limit-2"})
		if status != http.StatusTooManyRequests {
			t.Fatalf("new key after exhausted bucket: got status %d, want 429 (%s)", status, body)
		}
		if header.Get("Retry-After") == "" {
			t.Fatalf("new key after exhausted bucket missing Retry-After (%s)", body)
		}
	})

	t.Run("idempotent replay returns the stored response after the subscriber becomes inactive", func(t *testing.T) {
		stateProject := sendingProject(t, f.queries, "state-app", "State App")
		sendingSubscriber(t, f.pool, stateProject.ID, "state-user", "", "", "", "", true)
		payload := []byte(`{"subscriber_external_id":"state-user","channels":["in_app"],"content":{"body":"State replay"}}`)
		headers := map[string]string{"Idempotency-Key": "state-replay-1"}
		before := sendingCount(t, f.pool, "notifications", stateProject.ID)
		status, _, first := f.request(http.MethodPost, "/api/v1/admin/projects/state-app/notifications/send", f.fullKey, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("state replay first send: got status %d, want 202 (%s)", status, first)
		}
		if _, err := f.pool.Exec(context.Background(), `UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'state-user'`, stateProject.ID); err != nil {
			t.Fatalf("deactivate state subscriber: %v", err)
		}
		status, _, replay := f.request(http.MethodPost, "/api/v1/admin/projects/state-app/notifications/send", f.fullKey, payload, headers)
		if status != http.StatusAccepted {
			t.Fatalf("replay after subscriber inactive: got status %d, want 202 (%s)", status, replay)
		}
		if string(replay) != string(first) {
			t.Fatalf("replay after subscriber inactive body differs: first %s replay %s", first, replay)
		}
		if after := sendingCount(t, f.pool, "notifications", stateProject.ID); after != before+1 {
			t.Fatalf("replay after subscriber inactive rows: got %d, want %d", after, before+1)
		}
		status, header, body := f.request(http.MethodPost, "/api/v1/admin/projects/state-app/notifications/send", f.fullKey, payload, map[string]string{"Idempotency-Key": "state-replay-2"})
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("new key after subscriber inactive: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["subscriber_external_id"]; !present {
			t.Fatalf("new key after subscriber inactive: fields missing subscriber_external_id (%s)", body)
		}
	})

	t.Run("admin validation matches runtime field keys for unknown subscriber template channel provider and content", func(t *testing.T) {
		cases := []struct {
			label  string
			path   string
			body   string
			fields []string
		}{
			{"missing content", "/api/v1/admin/projects/send-app/notifications/send", `{"subscriber_external_id":"alice","channels":["in_app"]}`, []string{"content"}},
			{"unknown subscriber", "/api/v1/admin/projects/send-app/notifications/send", `{"subscriber_external_id":"ghost","channels":["in_app"],"content":{"body":"Hi"}}`, []string{"subscriber_external_id"}},
			{"duplicate channel", "/api/v1/admin/projects/send-app/notifications/send", `{"subscriber_external_id":"alice","channels":["in_app","in_app"],"content":{"body":"Hi"}}`, []string{"channels"}},
			{"template channel mismatch", "/api/v1/admin/projects/send-app/notifications/send", `{"subscriber_external_id":"alice","channels":["push"],"template_name":"sms-only"}`, []string{"template_name"}},
			{"unconfigured provider", "/api/v1/admin/projects/bare-app/notifications/send", `{"subscriber_external_id":"bare-user","channels":["sms"],"content":{"body":"Hi"}}`, []string{"channels"}},
		}
		for _, entry := range cases {
			status, header, body := f.request(http.MethodPost, entry.path, f.fullKey, []byte(entry.body), nil)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("%s: got status %d, want 422 (%s)", entry.label, status, body)
			}
			fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
			for _, field := range entry.fields {
				if _, present := fields[field]; !present {
					t.Fatalf("%s: fields missing %q (%s)", entry.label, field, body)
				}
			}
		}
	})

	t.Run("topic send contract omits subscriber_external_id", func(t *testing.T) {
		status, _, body := f.request(http.MethodGet, "/openapi.json", "", nil, nil)
		if status != http.StatusOK {
			t.Fatalf("openapi: got status %d, want 200 (%s)", status, body)
		}
		spec := decodeObject(t, body)
		components := decodeObjectValue(t, spec["components"])
		schemas := decodeObjectValue(t, components["schemas"])
		topic, present := schemas["TopicSendRequestBody"]
		if !present {
			t.Fatalf("openapi has no TopicSendRequestBody schema (%s)", body)
		}
		topicSchema := decodeObjectValue(t, topic)
		properties := decodeObjectValue(t, topicSchema["properties"])
		if _, found := properties["subscriber_external_id"]; found {
			t.Fatalf("TopicSendRequestBody exposes subscriber_external_id (%s)", body)
		}
		if _, found := properties["channels"]; !found {
			t.Fatalf("TopicSendRequestBody missing channels (%s)", body)
		}
	})

	t.Run("topic preview audience count matches created rows and recipient count counts reachable subscribers", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/send/preview", f.fullKey, []byte(`{"audience":{"type":"topic","topic_slug":"news"},"channels":["push","sms","in_app"]}`), nil)
		if status != http.StatusOK {
			t.Fatalf("topic preview: got status %d, want 200 (%s)", status, body)
		}
		preview := decodeObject(t, body)
		if preview["audience_count"] != float64(3) {
			t.Fatalf("topic preview audience_count: got %v, want 3 (%s)", preview["audience_count"], body)
		}
		push := sendingChannel(t, preview, "push")
		sms := sendingChannel(t, preview, "sms")
		inApp := sendingChannel(t, preview, "in_app")
		if push["configured"] != true || push["recipient_count"] != float64(2) {
			t.Fatalf("topic preview push: got %v, want configured true recipient_count 2 (%s)", push, body)
		}
		if sms["configured"] != true || sms["recipient_count"] != float64(2) {
			t.Fatalf("topic preview sms: got %v, want configured true recipient_count 2 (%s)", sms, body)
		}
		if inApp["configured"] != true || inApp["recipient_count"] != float64(3) {
			t.Fatalf("topic preview in_app: got %v, want configured true recipient_count 3 (%s)", inApp, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/topics/news/send", f.fullKey, []byte(`{"channels":["push"],"content":{"title":"Push","body":"Push to news"}}`), map[string]string{"Idempotency-Key": "topic-push-preview"})
		if status != http.StatusAccepted {
			t.Fatalf("topic push send: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		ids := sendingStringArray(t, decoded["notification_ids"])
		if len(ids) != 3 {
			t.Fatalf("topic push send rows: got %d, want audience_count 3 (%s)", len(ids), body)
		}
		for _, id := range ids {
			sendingWaitTerminal(t, f.queries, f.mainProject.ID, id)
		}
		var devices int
		if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM deliveries d JOIN notifications n ON n.id = d.notification_id AND n.project_id = d.project_id WHERE n.project_id = $1 AND n.batch_id = $2 AND d.channel = 'push'`, f.mainProject.ID, mustParseTestUUID(t, stringField(t, decoded, "batch_id"))).Scan(&devices); err != nil {
			t.Fatalf("count push deliveries: %v", err)
		}
		if devices != 3 {
			t.Fatalf("push deliveries: got %d, want 3 active devices", devices)
		}
	})

	t.Run("push deliveries count active devices and fallback creates sms after terminal push failure", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/fallback-app/notifications/send", f.fullKey, []byte(`{"subscriber_external_id":"fallback-user","channels":["push"],"fallback_to_sms":true,"content":{"title":"Fallback","body":"Fallback body"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("fallback send: got status %d, want 202 (%s)", status, body)
		}
		notificationID := stringField(t, decodeObject(t, body), "id")
		done := pollNotificationStatus(t, f.queries, f.fallback.ID, notificationID, "completed", 30*time.Second)
		if done.DeliveryCount != 2 || done.SuccessCount != 1 || done.FailureCount != 1 {
			t.Fatalf("fallback rollup: delivery=%d success=%d failure=%d, want 2/1/1", done.DeliveryCount, done.SuccessCount, done.FailureCount)
		}
		deliveries := listDeliveriesForNotification(t, f.queries, f.fallback.ID, notificationID)
		channels := map[string]string{}
		for _, delivery := range deliveries {
			channels[delivery.Channel] = delivery.Status
		}
		if channels["push"] != "failed" || channels["sms"] != "sent" {
			t.Fatalf("fallback deliveries: got %v, want push failed sms sent", channels)
		}
	})

	t.Run("subscriber preview reports reachability flags without profile values", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/send/preview", f.fullKey, []byte(`{"audience":{"type":"subscriber","subscriber_external_id":"bob"},"channels":["push","sms","in_app"]}`), nil)
		if status != http.StatusOK {
			t.Fatalf("subscriber preview: got status %d, want 200 (%s)", status, body)
		}
		preview := decodeObject(t, body)
		if preview["audience_count"] != float64(1) {
			t.Fatalf("subscriber preview audience_count: got %v, want 1 (%s)", preview["audience_count"], body)
		}
		subscriber := decodeObjectValue(t, preview["subscriber"])
		if subscriber["exists"] != true || subscriber["has_push_device"] != true || subscriber["has_phone"] != false {
			t.Fatalf("bob preview flags: got %v, want exists true has_push_device true has_phone false (%s)", subscriber, body)
		}
		if sendingChannel(t, preview, "sms")["recipient_count"] != float64(0) {
			t.Fatalf("bob preview sms recipient_count: got %v, want 0 (%s)", sendingChannel(t, preview, "sms")["recipient_count"], body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/bare-app/send/preview", f.fullKey, []byte(`{"audience":{"type":"subscriber","subscriber_external_id":"bare-user"},"channels":["push","sms","in_app"]}`), nil)
		if status != http.StatusOK {
			t.Fatalf("bare subscriber preview: got status %d, want 200 (%s)", status, body)
		}
		bare := decodeObject(t, body)
		if sendingChannel(t, bare, "push")["configured"] != false || sendingChannel(t, bare, "sms")["configured"] != false {
			t.Fatalf("bare preview configured flags: got %s, want push and sms false", body)
		}
	})

	t.Run("everyone preview matches broadcast expected count", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/send/preview", f.fullKey, []byte(`{"audience":{"type":"all"},"channels":["in_app"]}`), nil)
		if status != http.StatusOK {
			t.Fatalf("everyone preview: got status %d, want 200 (%s)", status, body)
		}
		if got := decodeObject(t, body)["audience_count"]; got != float64(4) {
			t.Fatalf("everyone preview audience_count: got %v, want 4 (%s)", got, body)
		}
		status, _, body = f.request(http.MethodPost, "/api/v1/admin/projects/send-app/broadcasts", f.sendKey, []byte(`{"audience":{"type":"all"},"channels":["in_app"],"content":{"title":"Everyone","body":"Broadcast body"}}`), map[string]string{"Idempotency-Key": "broadcast-1"})
		if status != http.StatusAccepted {
			t.Fatalf("admin broadcast create: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["subscriber_count"] != float64(4) {
			t.Fatalf("broadcast subscriber_count: got %v, want preview audience_count 4 (%s)", decoded["subscriber_count"], body)
		}
	})

	t.Run("broadcast records actor on broadcast and children", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/broadcasts", f.sendKey, []byte(`{"audience":{"type":"all"},"channels":["in_app"],"content":{"title":"Actor","body":"Actor broadcast"}}`), map[string]string{"Idempotency-Key": "broadcast-actor-1"})
		if status != http.StatusAccepted {
			t.Fatalf("admin actor broadcast create: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		broadcastID := stringField(t, decoded, "id")
		if decoded["admin_key_name"] != f.sendRow.Name {
			t.Fatalf("broadcast admin_key_name: got %v, want %s (%s)", decoded["admin_key_name"], f.sendRow.Name, body)
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			row, err := f.queries.GetBroadcastByID(context.Background(), store.GetBroadcastByIDParams{ID: mustParseTestUUID(t, broadcastID), ProjectID: f.mainProject.ID})
			if err == nil && row.Status == "completed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("broadcast did not complete: last error %v status %v", err, row.Status)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var notifications int
		var wrongActor int
		var wrongBatch int
		if err := f.pool.QueryRow(context.Background(), `SELECT count(*), count(*) FILTER (WHERE admin_key_id IS DISTINCT FROM $3), count(*) FILTER (WHERE batch_id IS DISTINCT FROM $2) FROM notifications WHERE project_id = $1 AND broadcast_id = $2`, f.mainProject.ID, mustParseTestUUID(t, broadcastID), f.sendRow.ID).Scan(&notifications, &wrongActor, &wrongBatch); err != nil {
			t.Fatalf("count broadcast notifications: %v", err)
		}
		if notifications != 4 || wrongActor != 0 || wrongBatch != 0 {
			t.Fatalf("broadcast children: notifications=%d wrongActor=%d wrongBatch=%d, want 4/0/0", notifications, wrongActor, wrongBatch)
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/broadcasts", f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("admin broadcast list: got status %d, want 200 (%s)", status, body)
		}
		listed := sendingObjectArray(t, decodeObject(t, body)["data"])
		found := false
		for _, row := range listed {
			if row["id"] == broadcastID {
				found = true
				if row["admin_key_name"] != f.sendRow.Name {
					t.Fatalf("listed broadcast admin_key_name: got %v, want %s", row["admin_key_name"], f.sendRow.Name)
				}
			}
		}
		if !found {
			t.Fatalf("admin broadcast list missing %s (%s)", broadcastID, body)
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/broadcasts/"+broadcastID, f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("admin broadcast detail: got status %d, want 200 (%s)", status, body)
		}
		if decodeObject(t, body)["admin_key_name"] != f.sendRow.Name {
			t.Fatalf("admin broadcast detail admin_key_name: got %v (%s)", decodeObject(t, body)["admin_key_name"], body)
		}
	})

	t.Run("cancel stops broadcast fan out", func(t *testing.T) {
		noWorkerRiver, err := river.NewClient(riverpgxv5.New(f.pool), &river.Config{SkipUnknownJobCheck: true})
		if err != nil {
			t.Fatalf("construct no-worker river client: %v", err)
		}
		noWorkerServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: f.pool, Queries: f.queries, RiverClient: noWorkerRiver, Registry: f.registry(), SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 100000}}))
		defer noWorkerServer.Close()
		scheduledAt := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
		payload := fmt.Sprintf(`{"audience":{"type":"all"},"channels":["in_app"],"content":{"body":"Cancelled"},"scheduled_at":%q}`, scheduledAt)
		status, _, body := doRequest(t, f.client, http.MethodPost, noWorkerServer.URL+"/api/v1/admin/projects/send-app/broadcasts", f.fullKey, []byte(payload), nil)
		if status != http.StatusAccepted {
			t.Fatalf("scheduled broadcast create: got status %d, want 202 (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, f.client, http.MethodPost, noWorkerServer.URL+"/api/v1/admin/projects/send-app/broadcasts/"+broadcastID+"/cancel", f.fullKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("cancel broadcast: got status %d, want 200 (%s)", status, body)
		}
		if decodeObject(t, body)["status"] != "cancelled" {
			t.Fatalf("cancelled broadcast status: got %v (%s)", decodeObject(t, body)["status"], body)
		}
		if _, err := f.pool.Exec(context.Background(), `UPDATE river_job SET scheduled_at = now() WHERE kind = 'broadcast_fan_out' AND args ->> 'broadcast_id' = $1`, broadcastID); err != nil {
			t.Fatalf("release scheduled fanout job: %v", err)
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			var state string
			err := f.pool.QueryRow(context.Background(), `SELECT state FROM river_job WHERE kind = 'broadcast_fan_out' AND args ->> 'broadcast_id' = $1`, broadcastID).Scan(&state)
			if err == nil && state == "completed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("cancelled fanout job did not complete: state %q err %v", state, err)
			}
			time.Sleep(100 * time.Millisecond)
		}
		if rows := sendingCountBroadcast(t, f.pool, f.mainProject.ID, broadcastID); rows != 0 {
			t.Fatalf("cancelled broadcast notifications: got %d, want 0", rows)
		}
	})

	t.Run("notification list is project scoped newest first cursor stable and filters narrow", func(t *testing.T) {
		status, _, body := f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications?limit=2", f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("notification list: got status %d, want 200 (%s)", status, body)
		}
		page := decodeObject(t, body)
		rows := sendingObjectArray(t, page["data"])
		if len(rows) != 2 {
			t.Fatalf("notification list first page: got %d rows, want 2 (%s)", len(rows), body)
		}
		firstTimes := []time.Time{sendingTime(t, rows[0]["created_at"]), sendingTime(t, rows[1]["created_at"])}
		if firstTimes[1].After(firstTimes[0]) {
			t.Fatalf("notification list not newest first: %v then %v", firstTimes[0], firstTimes[1])
		}
		cursor := stringField(t, page, "next_cursor")
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications?limit=2&cursor="+cursor, f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("notification list second page: got status %d, want 200 (%s)", status, body)
		}
		second := sendingObjectArray(t, decodeObject(t, body)["data"])
		seen := map[string]bool{}
		for _, row := range rows {
			seen[fmt.Sprint(row["id"])] = true
		}
		for _, row := range second {
			if seen[fmt.Sprint(row["id"])] {
				t.Fatalf("cursor page repeated row %v", row["id"])
			}
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications?status=completed", f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("notification status filter: got status %d, want 200 (%s)", status, body)
		}
		for _, row := range sendingObjectArray(t, decodeObject(t, body)["data"]) {
			if row["status"] != "completed" {
				t.Fatalf("status filter returned %v", row["status"])
			}
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications?channel=push", f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("notification channel filter: got status %d, want 200 (%s)", status, body)
		}
		for _, row := range sendingObjectArray(t, decodeObject(t, body)["data"]) {
			channels := sendingStringArray(t, row["channels"])
			found := false
			for _, channel := range channels {
				if channel == "push" {
					found = true
				}
			}
			if !found {
				t.Fatalf("channel filter returned channels %v", channels)
			}
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications/"+f.otherNotify, f.readKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("cross-project notification detail: got status %d, want 404 (%s)", status, body)
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications/batches/"+f.otherBatch, f.readKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("cross-project batch summary: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("notification list rejects an invalid limit status channel batch cursor", func(t *testing.T) {
		cases := []struct {
			query string
			field string
		}{
			{"limit=0", "limit"},
			{"limit=101", "limit"},
			{"limit=abc", "limit"},
			{"status=bogus", "status"},
			{"channel=fax", "channel"},
			{"batch_id=not-a-uuid", "batch_id"},
			{"cursor=not-a-cursor", "cursor"},
		}
		for _, entry := range cases {
			status, header, body := f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications?"+entry.query, f.readKey, nil, nil)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("notification list %s: got status %d, want 422 (%s)", entry.query, status, body)
			}
			fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
			if _, present := fields[entry.field]; !present {
				t.Fatalf("notification list %s: fields missing %q (%s)", entry.query, entry.field, body)
			}
		}
	})

	t.Run("notification detail returns 404 for an unknown id", func(t *testing.T) {
		for _, id := range []string{f.missingBatch, "not-a-uuid"} {
			status, _, body := f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications/"+id, f.readKey, nil, nil)
			if status != http.StatusNotFound {
				t.Fatalf("notification detail %s: got status %d, want 404 (%s)", id, status, body)
			}
		}
	})

	t.Run("batch summary counts match rows and unknown batch is 404", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/send-app/topics/news/send", f.fullKey, []byte(`{"channels":["push"],"content":{"title":"Batch","body":"Batch summary"}}`), map[string]string{"Idempotency-Key": "batch-summary-1"})
		if status != http.StatusAccepted {
			t.Fatalf("batch summary send: got status %d, want 202 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		batchID := stringField(t, decoded, "batch_id")
		for _, id := range sendingStringArray(t, decoded["notification_ids"]) {
			sendingWaitTerminal(t, f.queries, f.mainProject.ID, id)
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications/batches/"+batchID, f.readKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("batch summary: got status %d, want 200 (%s)", status, body)
		}
		summary := decodeObject(t, body)
		if summary["total"] != float64(3) {
			t.Fatalf("batch summary total: got %v, want 3 (%s)", summary["total"], body)
		}
		counts := decodeObjectValue(t, summary["status_counts"])
		if counts["completed"] != float64(2) || counts["failed"] != float64(1) {
			t.Fatalf("batch summary status counts: got %v, want completed 2 failed 1 (%s)", counts, body)
		}
		deliverySummary := decodeObjectValue(t, summary["delivery_summary"])
		if deliverySummary["total"] != float64(3) || deliverySummary["sent"] != float64(3) {
			t.Fatalf("batch summary delivery counts: got %v, want total 3 sent 3 (%s)", deliverySummary, body)
		}
		status, _, body = f.request(http.MethodGet, "/api/v1/admin/projects/send-app/notifications/batches/"+f.missingBatch, f.readKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("unknown batch summary: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("broadcast list rejects an invalid limit or cursor", func(t *testing.T) {
		cases := []struct {
			query string
			field string
		}{
			{"limit=0", "limit"},
			{"limit=101", "limit"},
			{"limit=abc", "limit"},
			{"cursor=not-a-cursor", "cursor"},
		}
		for _, entry := range cases {
			status, header, body := f.request(http.MethodGet, "/api/v1/admin/projects/send-app/broadcasts?"+entry.query, f.readKey, nil, nil)
			if status != http.StatusUnprocessableEntity {
				t.Fatalf("broadcast list %s: got status %d, want 422 (%s)", entry.query, status, body)
			}
			fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
			if _, present := fields[entry.field]; !present {
				t.Fatalf("broadcast list %s: fields missing %q (%s)", entry.query, entry.field, body)
			}
		}
	})

	t.Run("broadcast detail returns 404 for an unknown id", func(t *testing.T) {
		for _, id := range []string{f.missingBatch, "not-a-uuid"} {
			status, _, body := f.request(http.MethodGet, "/api/v1/admin/projects/send-app/broadcasts/"+id, f.readKey, nil, nil)
			if status != http.StatusNotFound {
				t.Fatalf("broadcast detail %s: got status %d, want 404 (%s)", id, status, body)
			}
		}
	})

	t.Run("admin responses redact delivery targets error text secrets and subscriber profile values", func(t *testing.T) {
		status, _, body := f.request(http.MethodPost, "/api/v1/admin/projects/redact-app/notifications/send", f.fullKey, []byte(`{"subscriber_external_id":"redact-user","channels":["push","sms"],"content":{"title":"Hello","body":"Delivery text"}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("redaction send: got status %d, want 202 (%s)", status, body)
		}
		notificationID := stringField(t, decodeObject(t, body), "id")
		pollNotificationStatus(t, f.queries, f.redact.ID, notificationID, "failed", 30*time.Second)
		status, _, detail := f.request(http.MethodGet, "/api/v1/admin/projects/redact-app/notifications/"+notificationID, f.fullKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("redaction detail: got status %d, want 200 (%s)", status, detail)
		}
		for _, secret := range []string{"+15559998888", "echo-token-secret", "REDACT_SENDING_SECRET_VALUE", "redact@example.com", "Redact"} {
			if strings.Contains(string(detail), secret) {
				t.Fatalf("redaction detail leaks %q: %s", secret, detail)
			}
		}
		deliveries := sendingObjectArray(t, decodeObject(t, detail)["deliveries"])
		if len(deliveries) != 2 {
			t.Fatalf("redaction deliveries: got %d, want 2 (%s)", len(deliveries), detail)
		}
		for _, delivery := range deliveries {
			target, _ := delivery["target_address"].(string)
			if target != "" && !strings.Contains(target, "\u2022") {
				t.Fatalf("redaction target_address not masked: %q", target)
			}
			message, _ := delivery["error_message"].(string)
			if strings.Contains(message, "+15559998888") || strings.Contains(message, "echo-token-secret") {
				t.Fatalf("redaction error_message not masked: %q", message)
			}
		}
		status, _, list := f.request(http.MethodGet, "/api/v1/admin/projects/redact-app/notifications", f.fullKey, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("redaction list: got status %d, want 200 (%s)", status, list)
		}
		for _, secret := range []string{"+15559998888", "echo-token-secret", "redact@example.com"} {
			if strings.Contains(string(list), secret) {
				t.Fatalf("redaction list leaks %q: %s", secret, list)
			}
		}
	})

	t.Run("send per minute limit returns 429 with retry after and preview is exempt", func(t *testing.T) {
		limitKey, _ := seedAdminKeyRow(t, f.queries, "limit-key", "full", pgtype.Timestamptz{}, pgtype.Timestamptz{})
		limitedRiver, err := river.NewClient(riverpgxv5.New(f.pool), &river.Config{SkipUnknownJobCheck: true})
		if err != nil {
			t.Fatalf("construct limited river client: %v", err)
		}
		limitedServer := httptest.NewServer(httpapi.NewRouter(httpapi.RouterDeps{Pool: f.pool, Queries: f.queries, RiverClient: limitedRiver, Registry: f.registry(), SATSecret: testSATSecret, RateLimits: httpapi.RateLimits{MintPerMin: 100000, RefreshPerMin: 100000, FeedPerMin: 100000, SendPerMin: 1}}))
		defer limitedServer.Close()
		payload := []byte(`{"subscriber_external_id":"alice","channels":["in_app"],"content":{"body":"Limit"}}`)
		status, _, body := doRequest(t, f.client, http.MethodPost, limitedServer.URL+"/api/v1/admin/projects/send-app/notifications/send", limitKey, payload, nil)
		if status != http.StatusAccepted {
			t.Fatalf("first limited send: got status %d, want 202 (%s)", status, body)
		}
		status, header, body := doRequest(t, f.client, http.MethodPost, limitedServer.URL+"/api/v1/admin/projects/send-app/notifications/send", limitKey, payload, nil)
		if status != http.StatusTooManyRequests {
			t.Fatalf("second limited send: got status %d, want 429 (%s)", status, body)
		}
		if header.Get("Retry-After") == "" {
			t.Fatalf("limited send missing Retry-After (%s)", body)
		}
		for attempt := 0; attempt < 2; attempt++ {
			status, _, body = doRequest(t, f.client, http.MethodPost, limitedServer.URL+"/api/v1/admin/projects/send-app/send/preview", limitKey, []byte(`{"audience":{"type":"subscriber","subscriber_external_id":"alice"},"channels":["in_app"]}`), nil)
			if status != http.StatusOK {
				t.Fatalf("limited preview attempt %d: got status %d, want 200 (%s)", attempt+1, status, body)
			}
		}
	})
}

func newSendingFixture(t *testing.T) *sendingFixture {
	t.Helper()
	adminBase := os.Getenv("NOTI_TEST_DATABASE_URL")
	if adminBase == "" {
		t.Fatal("NOTI_TEST_DATABASE_URL must be set to a Postgres admin URL")
	}
	testDBURL, cleanupDB := createThrowawayDatabase(t, adminBase)
	t.Cleanup(cleanupDB)
	if err := migrate.Up(testDBURL); err != nil {
		t.Fatalf("apply migrations through noti migrate code path: %v", err)
	}
	pool := mustPool(t, testDBURL)
	t.Cleanup(pool.Close)
	queries := store.New(pool)

	f := &sendingFixture{t: t, pool: pool, queries: queries, client: &http.Client{Timeout: 10 * time.Second}}
	f.databaseURL = testDBURL
	f.fullKey, f.fullRow = seedAdminKeyRow(t, queries, "full-key", "full", pgtype.Timestamptz{}, pgtype.Timestamptz{})
	f.sendKey, f.sendRow = seedAdminKeyRow(t, queries, "send-key", "send", pgtype.Timestamptz{}, pgtype.Timestamptz{})
	f.readKey, f.readRow = seedAdminKeyRow(t, queries, "read-key", "read", pgtype.Timestamptz{}, pgtype.Timestamptz{})

	f.mainProject = sendingProject(t, queries, "send-app", "Send App")
	f.bareProject = sendingProject(t, queries, "bare-app", "Bare App")
	f.otherProject = sendingProject(t, queries, "other-app", "Other App")
	f.redact = sendingProject(t, queries, "redact-app", "Redact App")
	f.fallback = sendingProject(t, queries, "fallback-app", "Fallback App")
	f.idem = sendingProject(t, queries, "idem-app", "Idem App")

	insertProvider(t, pool, f.mainProject.ID, "fake", "main-push", "push", `{}`, `{"api_key":"NOTI_TEST_SENDING_SECRET"}`)
	insertProvider(t, pool, f.mainProject.ID, "fake-sms", "main-sms", "sms", `{}`, `{}`)
	insertProvider(t, pool, f.fallback.ID, "echo-push", "echo-push", "push", `{}`, `{}`)
	insertProvider(t, pool, f.fallback.ID, "fake-sms", "fallback-sms", "sms", `{}`, `{}`)
	insertProvider(t, pool, f.redact.ID, "echo-push", "echo-push", "push", `{}`, `{}`)
	insertProvider(t, pool, f.redact.ID, "echo-sms", "echo-sms", "sms", `{}`, `{}`)
	insertProvider(t, pool, f.idem.ID, "fake", "idem-push", "push", `{}`, `{}`)
	t.Setenv("NOTI_TEST_SENDING_SECRET", "SENDING_SECRET_VALUE_FOR_REDACTION")

	insertTemplate(t, pool, f.mainProject.ID, welcomeTemplateID, "welcome", "*", `{"title":"Hi {{subscriber.first_name}}","body":"Hello {{user.name}}"}`)
	insertTemplate(t, pool, f.mainProject.ID, smsOnlyTemplateID, "sms-only", "sms", `{"title":"SMS","body":"SMS body"}`)

	f.aliceID = sendingSubscriber(t, pool, f.mainProject.ID, "alice", "+15550001111", "alice@example.com", "Ada", "Lovelace", true)
	f.bobID = sendingSubscriber(t, pool, f.mainProject.ID, "bob", "", "bob@example.com", "Bob", "Byte", true)
	f.carolID = sendingSubscriber(t, pool, f.mainProject.ID, "carol", "+15550003333", "carol@example.com", "Carol", "Code", true)
	f.daveID = sendingSubscriber(t, pool, f.mainProject.ID, "dave", "+15550004444", "dave@example.com", "Dave", "Data", false)
	f.unsubID = sendingSubscriber(t, pool, f.mainProject.ID, "unsub", "", "unsub@example.com", "Una", "Unsub", true)
	sendingDevice(t, pool, f.mainProject.ID, f.aliceID, "token-alice")
	sendingDevice(t, pool, f.mainProject.ID, f.bobID, "token-bob-1")
	sendingDevice(t, pool, f.mainProject.ID, f.bobID, "token-bob-2")
	sendingDevice(t, pool, f.mainProject.ID, f.daveID, "token-dave")
	sendingDevice(t, pool, f.mainProject.ID, f.unsubID, "token-unsub")

	f.newsTopicID = insertTopic(t, pool, f.mainProject.ID, "news")
	for _, subscriberID := range []pgtype.UUID{f.aliceID, f.bobID, f.carolID, f.daveID} {
		insertSubscription(t, pool, f.mainProject.ID, f.newsTopicID, subscriberID.String(), false)
	}
	insertSubscription(t, pool, f.mainProject.ID, f.newsTopicID, f.unsubID.String(), true)
	insertTopic(t, pool, f.mainProject.ID, "empty")

	sendingSubscriber(t, pool, f.bareProject.ID, "bare-user", "", "", "", "", true)
	sendingSubscriber(t, pool, f.idem.ID, "idem-user", "", "", "", "", true)
	sendingSubscriber(t, pool, f.fallback.ID, "fallback-user", "+15550005555", "", "Fallback", "User", true)
	sendingDevice(t, pool, f.fallback.ID, mustSubscriberID(t, pool, f.fallback.ID, "fallback-user"), "fallback-token")
	redactSubscriber := sendingSubscriber(t, pool, f.redact.ID, "redact-user", "+15559998888", "redact@example.com", "Rita", "Redact", true)
	sendingDevice(t, pool, f.redact.ID, redactSubscriber, "echo-token-secret")

	pushFake := providers.NewFakeProvider("fake", "push")
	pushFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-push"}
	smsFake := providers.NewFakeProvider("fake-sms", "sms")
	smsFake.SendResult = providers.Result{Status: "sent", ExternalID: "ext-sms"}
	echoPush := providers.NewFakeProvider("echo-push", "push")
	echoPush.SendFunc = func(msg providers.Message) providers.Result {
		return providers.Result{Status: "failed", ErrorCode: "rejected_target", ErrorMessage: "provider rejected " + msg.To}
	}
	echoSms := providers.NewFakeProvider("echo-sms", "sms")
	echoSms.SendFunc = func(msg providers.Message) providers.Result {
		return providers.Result{Status: "failed", ErrorCode: "rejected_target", ErrorMessage: "provider rejected " + msg.To}
	}
	f.registryBox = providers.NewRegistry(pushFake, smsFake, echoPush, echoSms)
	server, _, stop := startExecutionServer(t, pool, queries, f.registryBox)
	f.server = server
	t.Cleanup(stop)

	otherSubscriber := sendingSubscriber(t, pool, f.otherProject.ID, "other-user", "", "", "", "", true)
	var otherNotificationID pgtype.UUID
	var otherBatchID pgtype.UUID
	if err := pool.QueryRow(context.Background(), `INSERT INTO notifications (project_id, subscriber_id, channels, data_payload) VALUES ($1, $2, '["in_app"]'::jsonb, '{}'::jsonb) RETURNING id, batch_id`, f.otherProject.ID, otherSubscriber).Scan(&otherNotificationID, &otherBatchID); err != nil {
		t.Fatalf("seed other project notification: %v", err)
	}
	f.otherNotify = otherNotificationID.String()
	f.otherBatch = otherBatchID.String()
	var missing pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT gen_random_uuid()`).Scan(&missing); err != nil {
		t.Fatalf("generate missing batch id: %v", err)
	}
	f.missingBatch = missing.String()
	return f
}

func (f *sendingFixture) request(method string, path string, adminKey string, body []byte, headers map[string]string) (int, http.Header, []byte) {
	f.t.Helper()
	return doRequest(f.t, f.client, method, f.server.URL+path, adminKey, body, headers)
}

func (f *sendingFixture) sendSubscriber(projectSlug string, adminKey string, body string, headers map[string]string) (int, http.Header, []byte) {
	f.t.Helper()
	return f.request(http.MethodPost, "/api/v1/admin/projects/"+projectSlug+"/notifications/send", adminKey, []byte(body), headers)
}

func (f *sendingFixture) registry() *providers.Registry {
	return f.registryBox
}

func sendingProject(t *testing.T, queries *store.Queries, slug string, name string) store.Project {
	t.Helper()
	project, err := queries.CreateProject(context.Background(), store.CreateProjectParams{Slug: slug, Name: name})
	if err != nil {
		t.Fatalf("seed project %s: %v", slug, err)
	}
	return project
}

func sendingSubscriber(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, externalID string, phone string, email string, firstName string, lastName string, active bool) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	err := pool.QueryRow(context.Background(), `INSERT INTO subscribers (project_id, external_id, phone_number, email, first_name, last_name, is_active) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, projectID, externalID, nullableSendingText(phone), nullableSendingText(email), nullableSendingText(firstName), nullableSendingText(lastName), active).Scan(&id)
	if err != nil {
		t.Fatalf("seed subscriber %s: %v", externalID, err)
	}
	return id
}

func sendingDevice(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, subscriberID pgtype.UUID, token string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO devices (project_id, subscriber_id, push_token, platform) VALUES ($1, $2, $3, 'android')`, projectID, subscriberID, token); err != nil {
		t.Fatalf("seed device %s: %v", token, err)
	}
}

func mustSubscriberID(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, externalID string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM subscribers WHERE project_id = $1 AND external_id = $2`, projectID, externalID).Scan(&id); err != nil {
		t.Fatalf("read subscriber %s: %v", externalID, err)
	}
	return id
}

func nullableSendingText(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func sendingAssertNotification(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, notificationID string, batchID string, adminKeyID pgtype.UUID) {
	t.Helper()
	var storedBatch, storedKey pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT batch_id, admin_key_id FROM notifications WHERE project_id = $1 AND id = $2`, projectID, mustParseTestUUID(t, notificationID)).Scan(&storedBatch, &storedKey); err != nil {
		t.Fatalf("read notification %s: %v", notificationID, err)
	}
	if storedBatch.String() != batchID {
		t.Fatalf("notification %s batch_id: got %s, want %s", notificationID, storedBatch, batchID)
	}
	if !storedKey.Valid || storedKey.String() != adminKeyID.String() {
		t.Fatalf("notification %s admin_key_id: got %v, want %s", notificationID, storedKey, adminKeyID)
	}
}

func sendingCount(t *testing.T, pool *pgxpool.Pool, table string, projectID pgtype.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table+" WHERE project_id = $1", projectID).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return count
}

func sendingCountBatch(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, batchID string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE project_id = $1 AND batch_id = $2`, projectID, mustParseTestUUID(t, batchID)).Scan(&count); err != nil {
		t.Fatalf("count batch %s: %v", batchID, err)
	}
	return count
}

func sendingCountBroadcast(t *testing.T, pool *pgxpool.Pool, projectID pgtype.UUID, broadcastID string) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications WHERE project_id = $1 AND broadcast_id = $2`, projectID, mustParseTestUUID(t, broadcastID)).Scan(&count); err != nil {
		t.Fatalf("count broadcast %s: %v", broadcastID, err)
	}
	return count
}

func sendingWaitTerminal(t *testing.T, queries *store.Queries, projectID pgtype.UUID, notificationID string) store.Notification {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		notification, err := queries.GetNotificationByID(context.Background(), store.GetNotificationByIDParams{ID: mustParseTestUUID(t, notificationID), ProjectID: projectID})
		if err == nil && (notification.Status == "completed" || notification.Status == "failed") {
			return notification
		}
		if time.Now().After(deadline) {
			t.Fatalf("notification %s did not reach terminal status: status %q err %v", notificationID, notification.Status, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func sendingStringArray(t *testing.T, value any) []string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode string array %v: %v", value, err)
	}
	var decoded []string
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode string array %v: %v", encoded, err)
	}
	return decoded
}

func sendingObjectArray(t *testing.T, value any) []map[string]any {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode object array %v: %v", value, err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("decode object array %v: %v", encoded, err)
	}
	return decoded
}

func sendingChannel(t *testing.T, preview map[string]any, channel string) map[string]any {
	t.Helper()
	for _, entry := range sendingObjectArray(t, preview["channels"]) {
		if entry["channel"] == channel {
			return entry
		}
	}
	t.Fatalf("preview has no channel %q: %v", channel, preview)
	return nil
}

func sendingTime(t *testing.T, value any) time.Time {
	t.Helper()
	text, ok := value.(string)
	if !ok {
		t.Fatalf("time field %v is not a string", value)
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		t.Fatalf("parse time %q: %v", text, err)
	}
	return parsed
}
