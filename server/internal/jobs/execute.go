package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

func (w *ExecuteDeliveryWorker) Work(ctx context.Context, job *river.Job[ExecuteDeliveryJobArgs]) error {
	err := w.execute(ctx, job.Args)
	if err != nil {
		w.deps.logger().ErrorContext(ctx, "execute delivery job failed", "job_kind", job.Kind, "delivery_id", job.Args.DeliveryID, "project_id", job.Args.ProjectID, "error", err)
	}
	return err
}

func (w *ExecuteDeliveryWorker) execute(ctx context.Context, args ExecuteDeliveryJobArgs) error {
	deliveryID, valid := parseUUIDArg(args.DeliveryID)
	projectID, projectValid := parseUUIDArg(args.ProjectID)
	if !valid || !projectValid {
		return nil
	}
	queries := w.plainQueries()
	delivery, err := queries.GetDeliveryByID(ctx, store.GetDeliveryByIDParams{ID: deliveryID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !lifecycle.DeliveryStatus(delivery.Status).Executable() {
		return nil
	}
	notification, err := queries.GetNotificationByID(ctx, store.GetNotificationByIDParams{ID: delivery.NotificationID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !delivery.ProviderID.Valid {
		return w.applyTerminal(ctx, notification, delivery.ID, terminalResult(noProviderConfiguredCode))
	}
	providerRow, err := queries.GetProviderByID(ctx, store.GetProviderByIDParams{ID: delivery.ProviderID, ProjectID: projectID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return w.applyTerminal(ctx, notification, delivery.ID, terminalResult("unknown_provider"))
		}
		return err
	}
	providerImpl, ok := w.deps.Registry.Get(providerRow.ProviderType)
	if !ok {
		return w.applyTerminal(ctx, notification, delivery.ID, terminalResult("unknown_provider"))
	}
	if err := w.deps.Registry.ValidateConfig(providerRow.ProviderType, json.RawMessage(providerRow.Config)); err != nil {
		return w.applyTerminal(ctx, notification, delivery.ID, terminalResult("invalid_provider_config"))
	}
	secrets, err := providers.ResolveSecrets(json.RawMessage(providerRow.SecretEnvRefs))
	if err != nil {
		return w.applyTerminal(ctx, notification, delivery.ID, terminalResult("secret_unresolved"))
	}
	message := providers.Message{
		Channel:  delivery.Channel,
		To:       textValue(delivery.TargetAddress),
		Title:    textValue(notification.Title),
		Body:     textValue(notification.Body),
		ImageURL: textValue(notification.ImageUrl),
		Priority: notification.Priority,
		Data:     stringifyDataPayload(notification.DataPayload),
	}
	result, sendErr := providerImpl.Send(ctx, message, json.RawMessage(providerRow.Config), secrets)
	if sendErr != nil {
		if ctx.Err() != nil {
			return sendErr
		}
		result = providers.Result{Status: lifecycle.DeliveryFailed, ErrorCode: "provider_error", ErrorMessage: "provider_error", Retryable: true}
	}
	switch lifecycle.DeliveryActionFor(result.Status, result.Retryable, delivery.RetryCount, maxDeliveryAttempts) {
	case lifecycle.DeliveryActionSent:
		return w.applySent(ctx, notification, delivery.ID, result)
	case lifecycle.DeliveryActionRetry:
		return w.applyRetryable(ctx, notification, delivery.ID, result)
	default:
		return w.applyTerminal(ctx, notification, delivery.ID, result)
	}
}

func terminalResult(code string) providers.Result {
	return providers.Result{Status: lifecycle.DeliveryFailed, ErrorCode: code, ErrorMessage: code}
}

func (w *ExecuteDeliveryWorker) plainQueries() *store.Queries {
	if w.deps.Queries != nil {
		return w.deps.Queries
	}
	return store.New(w.deps.Pool)
}

func (w *ExecuteDeliveryWorker) txQueries(tx pgx.Tx) *store.Queries {
	if w.deps.Queries != nil {
		return w.deps.Queries.WithTx(tx)
	}
	return store.New(tx)
}

func (w *ExecuteDeliveryWorker) applySent(ctx context.Context, notification store.Notification, deliveryID pgtype.UUID, result providers.Result) error {
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := w.txQueries(tx)
	lockedNotification, delivery, done, err := w.lockNotificationAndDelivery(ctx, queries, notification, deliveryID)
	if err != nil {
		return err
	}
	if done {
		return tx.Commit(ctx)
	}
	if _, err := queries.MarkDeliverySent(ctx, store.MarkDeliverySentParams{
		SentAt:        pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		ProviderMsgID: validText(result.ExternalID),
		ID:            delivery.ID,
		ProjectID:     delivery.ProjectID,
	}); err != nil {
		return err
	}
	if err := rollupNotification(ctx, queries, lockedNotification); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.deps.logger().InfoContext(ctx, "delivery sent", "delivery_id", delivery.ID.String(), "notification_id", notification.ID.String(), "project_id", delivery.ProjectID.String(), "channel", delivery.Channel)
	return nil
}

func (w *ExecuteDeliveryWorker) applyRetryable(ctx context.Context, notification store.Notification, deliveryID pgtype.UUID, result providers.Result) error {
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := w.txQueries(tx)
	_, delivery, done, err := w.lockNotificationAndDelivery(ctx, queries, notification, deliveryID)
	if err != nil {
		return err
	}
	if done {
		return tx.Commit(ctx)
	}
	if _, err := queries.UpdateDeliveryRetryCount(ctx, store.UpdateDeliveryRetryCountParams{
		RetryCount: delivery.RetryCount + 1,
		ID:         delivery.ID,
		ProjectID:  delivery.ProjectID,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	code := result.ErrorCode
	if code == "" {
		code = "provider_error"
	}
	return fmt.Errorf("retryable provider failure: %s", code)
}

func (w *ExecuteDeliveryWorker) applyTerminal(ctx context.Context, notification store.Notification, deliveryID pgtype.UUID, result providers.Result) error {
	tx, err := w.deps.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := w.txQueries(tx)
	lockedNotification, delivery, done, err := w.lockNotificationAndDelivery(ctx, queries, notification, deliveryID)
	if err != nil {
		return err
	}
	if done {
		return tx.Commit(ctx)
	}
	errorCode := result.ErrorCode
	if errorCode == "" {
		errorCode = "provider_error"
	}
	errorMessage := result.ErrorMessage
	if errorMessage == "" {
		errorMessage = errorCode
	}
	failed, err := queries.MarkDeliveryFailed(ctx, store.MarkDeliveryFailedParams{
		ProviderMsgID: validText(result.ExternalID),
		ErrorCode:     validText(errorCode),
		ErrorMessage:  validText(errorMessage),
		FailedAt:      pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		RetryCount:    delivery.RetryCount + 1,
		ID:            delivery.ID,
		ProjectID:     delivery.ProjectID,
	})
	if err != nil {
		return err
	}
	if result.DeactivateDevice && delivery.DeviceID.Valid {
		if _, err := queries.DeactivateDevice(ctx, store.DeactivateDeviceParams{ID: delivery.DeviceID, ProjectID: delivery.ProjectID}); err != nil {
			return err
		}
	}
	if err := failoverDelivery(ctx, w.deps, queries, tx, lockedNotification, failed); err != nil {
		return err
	}
	if err := fallbackToSMS(ctx, w.deps, queries, tx, lockedNotification, failed); err != nil {
		return err
	}
	if err := rollupNotification(ctx, queries, lockedNotification); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.deps.logger().WarnContext(ctx, "delivery failed", "delivery_id", delivery.ID.String(), "notification_id", notification.ID.String(), "project_id", delivery.ProjectID.String(), "channel", delivery.Channel, "error_code", errorCode)
	return nil
}

func (w *ExecuteDeliveryWorker) lockNotificationAndDelivery(ctx context.Context, queries *store.Queries, notification store.Notification, deliveryID pgtype.UUID) (store.Notification, store.Delivery, bool, error) {
	lockedNotification, err := queries.GetNotificationByIDForUpdate(ctx, store.GetNotificationByIDForUpdateParams{ID: notification.ID, ProjectID: notification.ProjectID})
	if err != nil {
		return store.Notification{}, store.Delivery{}, false, err
	}
	delivery, err := queries.GetDeliveryByID(ctx, store.GetDeliveryByIDParams{ID: deliveryID, ProjectID: notification.ProjectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return lockedNotification, store.Delivery{}, true, nil
	}
	if err != nil {
		return lockedNotification, store.Delivery{}, false, err
	}
	if !lifecycle.DeliveryStatus(delivery.Status).Executable() {
		return lockedNotification, delivery, true, nil
	}
	return lockedNotification, delivery, false, nil
}
