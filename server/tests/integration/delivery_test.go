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

package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

func runDelivery(t *testing.T, client *http.Client, pool *pgxpool.Pool, queries *store.Queries, registry *providers.Registry) {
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
}
