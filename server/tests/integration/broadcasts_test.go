// broadcast to all creates one rendered notification per active subscriber and completes
// broadcast fanout re-run after completion creates no duplicate notifications
// broadcast create idempotency replay returns the same broadcast and conflict on a different body
// broadcast scheduled in the future enqueues a scheduled fanout job with no notifications yet
// broadcast with an unsupported audience type returns 422 fields.audience
// broadcast GET from another project returns 404
// broadcast with zero eligible subscribers completes with zero notifications
// broadcast from a template renders per subscriber at fanout
// broadcast from a template uses stored defaults and request overrides
// broadcast sms only alerts subscribers with a phone number
// broadcast audience excludes subscribers created after the fanout cutoff
// broadcast cancel stops fanout with no notifications created
// broadcasts list cursor pagination returns two pages with no overlap
// broadcast reaper marks a stuck broadcast failed

package integration_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

func runBroadcasts(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, queries *store.Queries, keys seededKeys, otherKey string) {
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

	t.Run("broadcast from a template uses stored defaults and request overrides", func(t *testing.T) {
		projectID, key := seedExecutionProject(t, queries, "broadcast-template-defaults")
		insertTemplateWithVariables(t, pool, projectID, "88888888-8888-8888-8888-888888888888", "bc-defaults", "*", `{"title":"Hi {{subscriber.first_name}}","body":"Deal {{deal}} for {{audience}}"}`, `{"deal":"Default","audience":"all","tags":["a","b"],"note":"saved"}`)
		execServer, _, stop := startExecutionServer(t, pool, queries, providers.NewRegistry())
		defer stop()
		createSubscriberViaAPI(t, client, execServer.URL, key, `{"external_id":"tmpl-defaults","first_name":"Dee"}`)
		status, _, body := doRequest(t, client, http.MethodPost, execServer.URL+"/api/v1/broadcasts", key, []byte(`{"channels":["in_app"],"template_name":"bc-defaults","template_variables":{"audience":"vip","tags":["c"],"note":null}}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("defaults broadcast create: got status %d (%s)", status, body)
		}
		broadcastID := stringField(t, decodeObject(t, body), "id")
		deadline := time.Now().Add(15 * time.Second)
		for {
			status, _, body = doRequest(t, client, http.MethodGet, execServer.URL+"/api/v1/broadcasts/"+broadcastID, key, nil, nil)
			if status != http.StatusOK {
				t.Fatalf("defaults broadcast get: got status %d (%s)", status, body)
			}
			if decodeObject(t, body)["status"] == "completed" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("defaults broadcast did not complete in time: %s", body)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var title, notificationBody string
		if err := pool.QueryRow(context.Background(), "SELECT title, body FROM notifications WHERE broadcast_id = $1", broadcastID).Scan(&title, &notificationBody); err != nil {
			t.Fatalf("read defaults broadcast notification: %v", err)
		}
		if title != "Hi Dee" || notificationBody != "Deal Default for vip" {
			t.Fatalf("defaults broadcast rendered: got title %q body %q, want Hi Dee / Deal Default for vip", title, notificationBody)
		}
		var raw []byte
		if err := pool.QueryRow(context.Background(), "SELECT template_variables FROM broadcasts WHERE id = $1", broadcastID).Scan(&raw); err != nil {
			t.Fatalf("read defaults broadcast variables: %v", err)
		}
		merged := decodeObject(t, raw)
		if merged["deal"] != "Default" || merged["audience"] != "vip" {
			t.Fatalf("defaults broadcast variables: %v", merged)
		}
		note, present := merged["note"]
		if !present || note != nil {
			t.Fatalf("null override not stored on broadcast: %v", merged)
		}
		tags, ok := merged["tags"].([]any)
		if !ok || len(tags) != 1 || tags[0] != "c" {
			t.Fatalf("array override not replaced on broadcast: %v", merged)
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
}
