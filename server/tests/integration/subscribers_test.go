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

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ossydotpy/noti/server/internal/store"
)

func runSubscribers(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, queries *store.Queries, keys seededKeys, otherKey string, listProjectID pgtype.UUID, listKey string) string {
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
	return sub1ID
}
