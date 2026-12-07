package jobs

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

const noProviderConfiguredCode = "no_provider_configured"

func parseUUIDArg(value string) (pgtype.UUID, bool) {
	var parsed pgtype.UUID
	if err := parsed.Scan(value); err != nil {
		return pgtype.UUID{}, false
	}
	return parsed, true
}

func textValue(value pgtype.Text) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func validText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

func decodeChannels(raw []byte) []string {
	channels := []string{}
	if len(raw) == 0 {
		return channels
	}
	if err := json.Unmarshal(raw, &channels); err != nil {
		return channels
	}
	return channels
}

func stringifyDataPayload(raw []byte) map[string]string {
	data := map[string]string{}
	if len(raw) == 0 {
		return data
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return data
	}
	for key, value := range decoded {
		switch typed := value.(type) {
		case nil:
			continue
		case string:
			data[key] = typed
		case float64:
			data[key] = strconv.FormatFloat(typed, 'f', -1, 64)
		case bool:
			data[key] = strconv.FormatBool(typed)
		default:
			encoded, err := json.Marshal(typed)
			if err != nil {
				continue
			}
			data[key] = string(encoded)
		}
	}
	return data
}

func pickProvider(ctx context.Context, queries *store.Queries, registry *providers.Registry, projectID pgtype.UUID, channel string, excluded map[string]bool) (store.Provider, bool, error) {
	rows, err := queries.ListActiveProvidersForChannel(ctx, store.ListActiveProvidersForChannelParams{ProjectID: projectID, Channel: channel})
	if err != nil {
		return store.Provider{}, false, err
	}
	for _, row := range rows {
		if excluded[row.ID.String()] {
			continue
		}
		if _, ok := registry.Get(row.ProviderType); !ok {
			continue
		}
		if err := registry.ValidateConfig(row.ProviderType, json.RawMessage(row.Config)); err != nil {
			continue
		}
		if _, err := providers.ResolveSecrets(json.RawMessage(row.SecretEnvRefs)); err != nil {
			continue
		}
		return row, true, nil
	}
	return store.Provider{}, false, nil
}

func rollupNotification(ctx context.Context, queries *store.Queries, notification store.Notification) error {
	deliveries, err := queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notification.ID, ProjectID: notification.ProjectID})
	if err != nil {
		return err
	}
	total := int32(len(deliveries))
	var successCount int32
	var failureCount int32
	allTerminal := true
	for _, delivery := range deliveries {
		switch delivery.Status {
		case "sent", "delivered":
			successCount++
		case "failed":
			failureCount++
		default:
			allTerminal = false
		}
	}
	status := notification.Status
	completedAt := notification.CompletedAt
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	if total == 0 {
		status = "failed"
		completedAt = now
	} else if allTerminal {
		if successCount >= 1 {
			status = "completed"
		} else {
			status = "failed"
		}
		completedAt = now
	}
	return queries.UpdateNotificationRollup(ctx, store.UpdateNotificationRollupParams{
		ID:            notification.ID,
		ProjectID:     notification.ProjectID,
		Status:        status,
		DeliveryCount: total,
		SuccessCount:  successCount,
		FailureCount:  failureCount,
		CompletedAt:   completedAt,
	})
}

func failoverDelivery(ctx context.Context, deps WorkerDeps, queries *store.Queries, tx pgx.Tx, notification store.Notification, failed store.Delivery) error {
	if failed.Channel == "in_app" {
		return nil
	}
	deliveries, err := queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notification.ID, ProjectID: notification.ProjectID})
	if err != nil {
		return err
	}
	attempted := map[string]bool{}
	for _, delivery := range deliveries {
		if delivery.Channel == failed.Channel && delivery.ProviderID.Valid {
			attempted[delivery.ProviderID.String()] = true
		}
	}
	next, found, err := pickProvider(ctx, queries, deps.Registry, notification.ProjectID, failed.Channel, attempted)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	created, err := queries.CreateDelivery(ctx, store.CreateDeliveryParams{
		ProjectID:      notification.ProjectID,
		NotificationID: notification.ID,
		SubscriberID:   failed.SubscriberID,
		DeviceID:       failed.DeviceID,
		Channel:        failed.Channel,
		TargetAddress:  failed.TargetAddress,
		Status:         "pending",
		ProviderID:     pgtype.UUID{Bytes: next.ID.Bytes, Valid: true},
		RetryCount:     0,
	})
	if err != nil {
		return err
	}
	return insertExecuteDeliveryJob(ctx, tx, created.ID, notification.ProjectID)
}

func fallbackToSMS(ctx context.Context, deps WorkerDeps, queries *store.Queries, tx pgx.Tx, notification store.Notification, failed store.Delivery) error {
	if failed.Channel != "push" {
		return nil
	}
	if !notification.FallbackToSms {
		return nil
	}
	if channelListContains(decodeChannels(notification.Channels), "sms") {
		return nil
	}
	deliveries, err := queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notification.ID, ProjectID: notification.ProjectID})
	if err != nil {
		return err
	}
	hasPush := false
	allPushFailed := true
	for _, delivery := range deliveries {
		if delivery.Channel == "sms" {
			return nil
		}
		if delivery.Channel == "push" {
			hasPush = true
			if delivery.Status != "failed" {
				allPushFailed = false
			}
		}
	}
	if !hasPush || !allPushFailed {
		return nil
	}
	subscriber, err := queries.GetSubscriberByIDIncludingArchived(ctx, store.GetSubscriberByIDIncludingArchivedParams{ID: notification.SubscriberID, ProjectID: notification.ProjectID})
	if err != nil {
		return err
	}
	if !subscriber.PhoneNumber.Valid || subscriber.PhoneNumber.String == "" {
		return nil
	}
	providerRow, found, err := pickProvider(ctx, queries, deps.Registry, notification.ProjectID, "sms", nil)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	created, err := queries.CreateDelivery(ctx, store.CreateDeliveryParams{
		ProjectID:      notification.ProjectID,
		NotificationID: notification.ID,
		SubscriberID:   notification.SubscriberID,
		DeviceID:       pgtype.UUID{},
		Channel:        "sms",
		TargetAddress:  subscriber.PhoneNumber,
		Status:         "pending",
		ProviderID:     pgtype.UUID{Bytes: providerRow.ID.Bytes, Valid: true},
		RetryCount:     0,
	})
	if err != nil {
		return err
	}
	return insertExecuteDeliveryJob(ctx, tx, created.ID, notification.ProjectID)
}

func channelListContains(channels []string, target string) bool {
	for _, channel := range channels {
		if channel == target {
			return true
		}
	}
	return false
}

func insertJobTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error {
	client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return err
	}
	_, err = client.InsertTx(ctx, tx, args, opts)
	return err
}

func insertExecuteDeliveryJob(ctx context.Context, tx pgx.Tx, deliveryID pgtype.UUID, projectID pgtype.UUID) error {
	return insertJobTx(ctx, tx, ExecuteDeliveryJobArgs{
		DeliveryID: deliveryID.String(),
		ProjectID:  projectID.String(),
	}, &river.InsertOpts{MaxAttempts: maxDeliveryAttempts})
}
