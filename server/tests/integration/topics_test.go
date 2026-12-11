// topics send creates one pending notification per active recipient with jobs enqueued
// topics send uses stored template defaults
// topics send with an unknown slug returns 404
// topics send with zero recipients returns 202 with empty notification_ids and replays byte-identically
// subscriber topics list returns subscribed topics with is_subscribed true
// topic subscribe new returns 201 with count incremented and repeat returns 200 already subscribed detail with count unchanged
// topic unsubscribe returns 200 with count decremented and re-subscribe reactivates with count incremented
// topic unsubscribe when not subscribed returns 404 not_subscribed
// topic subscribe for unknown slug returns 404
// topic subscribe with invalid source returns 422 fields.source

package integration_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func runTopicSend(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, keys seededKeys) {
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

	t.Run("topics send uses stored template defaults", func(t *testing.T) {
		subscriberID := createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"topic-defaults","first_name":"Ann"}`)
		topicID := insertTopic(t, pool, keys.projectID, "defaults-topic")
		insertSubscription(t, pool, keys.projectID, topicID, subscriberID, false)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/topics/defaults-topic/send", keys.valid, []byte(`{"channels":["push"],"template_name":"defaults"}`), nil)
		if status != http.StatusAccepted {
			t.Fatalf("topics defaults send: got status %d (%s)", status, body)
		}
		ids, ok := decodeObject(t, body)["notification_ids"].([]any)
		if !ok || len(ids) != 1 {
			t.Fatalf("topics defaults notification_ids: %v", decodeObject(t, body)["notification_ids"])
		}
		notificationID, ok := ids[0].(string)
		if !ok {
			t.Fatalf("topics defaults notification_id type %T", ids[0])
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/notifications/"+notificationID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("topics defaults notification GET: got status %d (%s)", status, body)
		}
		fetched := decodeObject(t, body)
		if fetched["title"] != "Hi Ada" || fetched["body"] != "saved | Ada | gold" {
			t.Fatalf("topics defaults rendered: %v", fetched)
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
}

func runSubscriberTopics(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, keys seededKeys) {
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
}
