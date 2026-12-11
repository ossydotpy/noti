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
// send from a template uses stored variables as defaults
// send from a template by id uses stored variables as defaults
// send from a template lets request variables override stored defaults
// send from a template deep merges nested request variables over stored defaults
// send from a template clears a value with null
// send from a template with non-object variables returns 500
// send inline content ignores stored template variables
// idempotency replay returns a byte-identical body with no new notification or job
// idempotency same key with a different body returns 409 idempotency_key_conflict
// idempotency expired key reuse creates a fresh notification
// same idempotency key in two projects creates independent notifications and replays only within its own project
// send to an inactive subscriber returns 422 fields.subscriber_external_id

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ossydotpy/noti/server/internal/store"
)

func runNotifications(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, queries *store.Queries, keys seededKeys, otherKey string, validationProjectID pgtype.UUID, validationKey string) {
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

	t.Run("send from a template uses stored variables as defaults", func(t *testing.T) {
		fetched, _ := sendAndFetchNotification(t, client, server, keys.valid, `{"subscriber_external_id":"render-user","channels":["push"],"template_name":"defaults"}`)
		if fetched["title"] != "Hi Ada" || fetched["body"] != "saved | Ada | gold" {
			t.Fatalf("stored defaults mismatch: %v", fetched)
		}
		dataPayload := decodeObjectValue(t, fetched["data_payload"])
		if dataPayload["greeting"] != "Hello Ada" {
			t.Fatalf("stored defaults data_payload: %v", fetched["data_payload"])
		}
	})

	t.Run("send from a template by id uses stored variables as defaults", func(t *testing.T) {
		payload := fmt.Sprintf(`{"subscriber_external_id":"render-user","channels":["push"],"template_id":%q}`, defaultsTemplateID)
		fetched, _ := sendAndFetchNotification(t, client, server, keys.valid, payload)
		if fetched["title"] != "Hi Ada" || fetched["body"] != "saved | Ada | gold" {
			t.Fatalf("stored defaults by id mismatch: %v", fetched)
		}
	})

	t.Run("send from a template lets request variables override stored defaults", func(t *testing.T) {
		fetched, _ := sendAndFetchNotification(t, client, server, keys.valid, `{"subscriber_external_id":"render-user","channels":["push"],"template_name":"defaults","template_variables":{"note":"changed"}}`)
		if fetched["body"] != "changed | Ada | gold" {
			t.Fatalf("top-level override mismatch: %v", fetched)
		}
	})

	t.Run("send from a template deep merges nested request variables over stored defaults", func(t *testing.T) {
		fetched, _ := sendAndFetchNotification(t, client, server, keys.valid, `{"subscriber_external_id":"render-user","channels":["push"],"template_name":"defaults","template_variables":{"user":{"name":"Grace"}}}`)
		if fetched["title"] != "Hi Grace" || fetched["body"] != "saved | Grace | gold" {
			t.Fatalf("nested override mismatch: %v", fetched)
		}
	})

	t.Run("send from a template clears a value with null", func(t *testing.T) {
		fetched, _ := sendAndFetchNotification(t, client, server, keys.valid, `{"subscriber_external_id":"render-user","channels":["push"],"template_name":"defaults","template_variables":{"note":null}}`)
		if fetched["body"] != " | Ada | gold" {
			t.Fatalf("null clear mismatch: %v", fetched)
		}
	})

	t.Run("send from a template with non-object variables returns 500", func(t *testing.T) {
		insertTemplateWithVariables(t, pool, keys.projectID, "99999999-9999-9999-9999-999999999999", "broken-variables", "*", `{"body":"Hi"}`, `[]`)
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(`{"subscriber_external_id":"render-user","channels":["push"],"template_name":"broken-variables"}`), nil)
		if status != http.StatusInternalServerError {
			t.Fatalf("non-object template variables: got status %d, want 500 (%s)", status, body)
		}
	})

	t.Run("send inline content ignores stored template variables", func(t *testing.T) {
		fetched, _ := sendAndFetchNotification(t, client, server, keys.valid, `{"subscriber_external_id":"render-user","channels":["push"],"content":{"title":"Hi {{user.name}}","body":"{{note}}"}}`)
		if fetched["title"] != "Hi " || fetched["body"] != "" {
			t.Fatalf("inline content used stored defaults: %v", fetched)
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
}

func runSendToInactiveSubscriber(t *testing.T, client *http.Client, server *httptest.Server, keys seededKeys) {
	t.Run("send to an inactive subscriber returns 422 fields.subscriber_external_id", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"inactive-send-user","is_active":false}`)
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", keys.valid, []byte(`{"subscriber_external_id":"inactive-send-user","channels":["push"],"content":{"title":"T","body":"B"}}`), nil)
		assertValidationField(t, status, header, body, "subscriber_external_id")
	})
}

func sendAndFetchNotification(t *testing.T, client *http.Client, server *httptest.Server, apiKey string, payload string) (map[string]any, string) {
	t.Helper()
	status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/notifications/send", apiKey, []byte(payload), nil)
	if status != http.StatusAccepted {
		t.Fatalf("send notification: got status %d (%s)", status, body)
	}
	notificationID := stringField(t, decodeObject(t, body), "id")
	status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/notifications/"+notificationID, apiKey, nil, nil)
	if status != http.StatusOK {
		t.Fatalf("get notification: got status %d (%s)", status, body)
	}
	return decodeObject(t, body), notificationID
}
