package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/store"
)

func (w *ProcessNotificationWorker) Work(ctx context.Context, job *river.Job[ProcessNotificationJobArgs]) error {
	err := w.process(ctx, job.Args)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "process notification job failed", "job_kind", job.Kind, "notification_id", job.Args.NotificationID, "project_id", job.Args.ProjectID, "error", err)
	}
	return err
}

func (w *ProcessNotificationWorker) process(ctx context.Context, args ProcessNotificationJobArgs) error {
	notificationID, valid := parseUUIDArg(args.NotificationID)
	projectID, projectValid := parseUUIDArg(args.ProjectID)
	if !valid || !projectValid {
		return nil
	}
	if w.deps.Pool == nil {
		return fmt.Errorf("database pool is not configured")
	}
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin fanout transaction: %w", err)
	}
	defer tx.Rollback(ctx)
	queries := w.txQueries(tx)
	notification, err := queries.GetNotificationByIDForUpdate(ctx, store.GetNotificationByIDForUpdateParams{ID: notificationID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !lifecycle.CanTransitionNotification(lifecycle.NotificationStatus(notification.Status), lifecycle.NotificationProcessing) {
		return nil
	}
	if err := queries.SetNotificationProcessing(ctx, store.SetNotificationProcessingParams{ID: notification.ID, ProjectID: notification.ProjectID}); err != nil {
		return err
	}
	notification.Status = string(lifecycle.NotificationProcessing)
	subscriber, err := queries.GetSubscriberByID(ctx, store.GetSubscriberByIDParams{ID: notification.SubscriberID, ProjectID: notification.ProjectID})
	if err != nil {
		return err
	}
	for _, channel := range decodeChannels(notification.Channels) {
		switch channel {
		case "in_app":
			if err := w.createInAppDeliveries(ctx, queries, notification); err != nil {
				return err
			}
		case "push":
			if err := w.createPushDeliveries(ctx, queries, tx, notification, subscriber); err != nil {
				return err
			}
		case "sms":
			if err := w.createSMSDelivery(ctx, queries, tx, notification, subscriber); err != nil {
				return err
			}
		}
	}
	if err := rollupNotification(ctx, queries, notification); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.deps.logger().InfoContext(ctx, "notification fan-out completed", "notification_id", notification.ID.String(), "project_id", notification.ProjectID.String(), "status", notification.Status)
	return nil
}

func (w *ProcessNotificationWorker) txQueries(tx pgx.Tx) *store.Queries {
	if w.deps.Queries != nil {
		return w.deps.Queries.WithTx(tx)
	}
	return store.New(tx)
}

func (w *ProcessNotificationWorker) createInAppDeliveries(ctx context.Context, queries *store.Queries, notification store.Notification) error {
	now := pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
	if _, err := queries.CreateDelivery(ctx, store.CreateDeliveryParams{
		ProjectID:      notification.ProjectID,
		NotificationID: notification.ID,
		SubscriberID:   notification.SubscriberID,
		DeviceID:       pgtype.UUID{},
		Channel:        "in_app",
		TargetAddress:  pgtype.Text{},
		Status:         string(lifecycle.DeliveryDelivered),
		ProviderID:     pgtype.UUID{},
		RetryCount:     0,
		DeliveredAt:    now,
	}); err != nil {
		return err
	}
	category := "info"
	if notification.InAppCategory.Valid {
		category = notification.InAppCategory.String
	}
	dataPayload := notification.DataPayload
	if len(dataPayload) == 0 {
		dataPayload = []byte("{}")
	}
	_, err := queries.CreateInAppNotification(ctx, store.CreateInAppNotificationParams{
		ProjectID:      notification.ProjectID,
		SubscriberID:   notification.SubscriberID,
		NotificationID: notification.ID,
		Title:          textValue(notification.Title),
		Body:           textValue(notification.Body),
		DataPayload:    dataPayload,
		Category:       category,
		ActionUrl:      notification.InAppActionUrl,
		ImageUrl:       notification.ImageUrl,
		ExpiresAt:      notification.InAppExpiresAt,
	})
	return err
}

func (w *ProcessNotificationWorker) createPushDeliveries(ctx context.Context, queries *store.Queries, tx pgx.Tx, notification store.Notification, subscriber store.Subscriber) error {
	devices, err := queries.ListActiveDevicesBySubscriber(ctx, store.ListActiveDevicesBySubscriberParams{SubscriberID: subscriber.ID, ProjectID: notification.ProjectID})
	if err != nil {
		return err
	}
	chosen, found, err := pickProvider(ctx, queries, w.deps.Registry, notification.ProjectID, "push", nil)
	if err != nil {
		return err
	}
	for _, device := range devices {
		params := store.CreateDeliveryParams{
			ProjectID:      notification.ProjectID,
			NotificationID: notification.ID,
			SubscriberID:   notification.SubscriberID,
			DeviceID:       pgtype.UUID{Bytes: device.ID.Bytes, Valid: true},
			Channel:        "push",
			TargetAddress:  pgtype.Text{String: device.PushToken, Valid: true},
			RetryCount:     0,
		}
		if !found {
			params.Status = string(lifecycle.DeliveryFailed)
			params.ErrorCode = validText(noProviderConfiguredCode)
			params.ErrorMessage = validText(noProviderConfiguredCode)
			params.FailedAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
			if _, err := queries.CreateDelivery(ctx, params); err != nil {
				return err
			}
			continue
		}
		params.Status = string(lifecycle.DeliveryPending)
		params.ProviderID = pgtype.UUID{Bytes: chosen.ID.Bytes, Valid: true}
		created, err := queries.CreateDelivery(ctx, params)
		if err != nil {
			return err
		}
		if err := insertExecuteDeliveryJob(ctx, tx, created.ID, notification.ProjectID); err != nil {
			return err
		}
	}
	return nil
}

func (w *ProcessNotificationWorker) createSMSDelivery(ctx context.Context, queries *store.Queries, tx pgx.Tx, notification store.Notification, subscriber store.Subscriber) error {
	if !subscriber.PhoneNumber.Valid || subscriber.PhoneNumber.String == "" {
		return nil
	}
	chosen, found, err := pickProvider(ctx, queries, w.deps.Registry, notification.ProjectID, "sms", nil)
	if err != nil {
		return err
	}
	params := store.CreateDeliveryParams{
		ProjectID:      notification.ProjectID,
		NotificationID: notification.ID,
		SubscriberID:   notification.SubscriberID,
		DeviceID:       pgtype.UUID{},
		Channel:        "sms",
		TargetAddress:  subscriber.PhoneNumber,
		RetryCount:     0,
	}
	if !found {
		params.Status = string(lifecycle.DeliveryFailed)
		params.ErrorCode = validText(noProviderConfiguredCode)
		params.ErrorMessage = validText(noProviderConfiguredCode)
		params.FailedAt = pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true}
		_, err := queries.CreateDelivery(ctx, params)
		return err
	}
	params.Status = string(lifecycle.DeliveryPending)
	params.ProviderID = pgtype.UUID{Bytes: chosen.ID.Bytes, Valid: true}
	created, err := queries.CreateDelivery(ctx, params)
	if err != nil {
		return err
	}
	return insertExecuteDeliveryJob(ctx, tx, created.ID, notification.ProjectID)
}
