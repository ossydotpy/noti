package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminSendSubscriberInput struct {
	Slug string `path:"slug"`
	Body SendRequestBody
}

type adminSendSubscriberOutput struct {
	Status int
	Body   AdminNotificationResponse
}

type adminSendTopicInput struct {
	Slug  string `path:"slug"`
	Topic string `path:"topic"`
	Body  TopicSendRequestBody
}

type adminSendTopicOutput struct {
	Status int
	Body   AdminTopicsSendResponse
}

type adminCreateBroadcastInput struct {
	Slug string `path:"slug"`
	Body BroadcastRequestBody
}

type adminCreateBroadcastOutput struct {
	Status int
	Body   AdminBroadcastResponse
}

type adminSendPreviewInput struct {
	Slug string `path:"slug"`
	Body AdminSendPreviewBody
}

type adminSendPreviewOutput struct {
	Body AdminSendPreviewResponse
}

type adminNotificationListInput struct {
	Slug    string `path:"slug"`
	Limit   string `query:"limit"`
	Cursor  string `query:"cursor"`
	Status  string `query:"status"`
	Channel string `query:"channel"`
	BatchID string `query:"batch_id"`
}

type adminNotificationListBody struct {
	Data       []AdminNotificationResponse `json:"data"`
	NextCursor *string                     `json:"next_cursor"`
}

type adminNotificationListOutput struct {
	Body adminNotificationListBody
}

type adminNotificationDetailInput struct {
	Slug string `path:"slug"`
	ID   string `path:"id"`
}

type adminNotificationDetailOutput struct {
	Body AdminNotificationDetailResponse
}

type adminNotificationBatchInput struct {
	Slug    string `path:"slug"`
	BatchID string `path:"batch_id"`
}

type adminNotificationBatchOutput struct {
	Body NotificationBatchResponse
}

type adminBroadcastListInput struct {
	Slug   string `path:"slug"`
	Limit  string `query:"limit"`
	Cursor string `query:"cursor"`
}

type adminBroadcastListBody struct {
	Data       []AdminBroadcastResponse `json:"data"`
	NextCursor *string                  `json:"next_cursor"`
}

type adminBroadcastListOutput struct {
	Body adminBroadcastListBody
}

type adminBroadcastDetailInput struct {
	Slug string `path:"slug"`
	ID   string `path:"id"`
}

type adminBroadcastDetailOutput struct {
	Body AdminBroadcastResponse
}

type adminCancelBroadcastInput struct {
	Slug string `path:"slug"`
	ID   string `path:"id"`
}

type adminCancelBroadcastOutput struct {
	Status int
	Body   AdminBroadcastResponse
}

type notificationCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

func encodeNotificationCursor(createdAt time.Time, id string) string {
	encoded, err := json.Marshal(notificationCursor{CreatedAt: createdAt, ID: id})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeNotificationCursor(cursor string) (notificationCursor, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return notificationCursor{}, false
	}
	var parsed notificationCursor
	if err := json.Unmarshal(decoded, &parsed); err != nil {
		return notificationCursor{}, false
	}
	if _, ok := parseUUID(parsed.ID); !ok {
		return notificationCursor{}, false
	}
	return parsed, true
}

func validNotificationStatus(value string) bool {
	switch lifecycle.NotificationStatus(value) {
	case lifecycle.NotificationScheduled, lifecycle.NotificationPending, lifecycle.NotificationProcessing, lifecycle.NotificationCompleted, lifecycle.NotificationFailed:
		return true
	default:
		return false
	}
}

func validChannel(value string) bool {
	return value == "push" || value == "sms" || value == "in_app"
}

func maskTargetAddress(value string) string {
	const visible = 4
	runes := []rune(value)
	if len(runes) <= visible {
		return strings.Repeat("\u2022", len(runes))
	}
	return strings.Repeat("\u2022", len(runes)-visible) + string(runes[len(runes)-visible:])
}

func redactedDeliveryToResponse(delivery store.Delivery) DeliveryResponse {
	response := deliveryToResponse(delivery)
	if !delivery.TargetAddress.Valid || delivery.TargetAddress.String == "" {
		return response
	}
	masked := maskTargetAddress(delivery.TargetAddress.String)
	response.TargetAddress = &masked
	if delivery.ErrorMessage.Valid {
		redacted := strings.ReplaceAll(delivery.ErrorMessage.String, delivery.TargetAddress.String, masked)
		response.ErrorMessage = &redacted
	}
	return response
}

func deliverySummaryFromCounts(rows []store.DeliveryStatusCountsRow) DeliverySummaryResponse {
	summary := DeliverySummaryResponse{}
	for _, row := range rows {
		summary.Total += int(row.Count)
		switch lifecycle.DeliveryStatus(row.Status) {
		case lifecycle.DeliveryPending:
			summary.Pending = int(row.Count)
		case lifecycle.DeliverySent:
			summary.Sent = int(row.Count)
		case lifecycle.DeliveryDelivered:
			summary.Delivered = int(row.Count)
		case lifecycle.DeliveryFailed:
			summary.Failed = int(row.Count)
		}
	}
	return summary
}

func adminNotificationToResponse(notification store.Notification, subscriberExternalID string, adminKeyName *string) AdminNotificationResponse {
	return AdminNotificationResponse{
		NotificationResponse: notificationToResponse(notification),
		SubscriberExternalID: subscriberExternalID,
		BatchID:              notification.BatchID.String(),
		AdminKeyName:         adminKeyName,
	}
}

func adminNotificationFromListRow(row store.ListNotificationsCursorRow) AdminNotificationResponse {
	return adminNotificationToResponse(store.Notification{
		ID:             row.ID,
		ProjectID:      row.ProjectID,
		SubscriberID:   row.SubscriberID,
		Channels:       row.Channels,
		Priority:       row.Priority,
		Status:         row.Status,
		FallbackToSms:  row.FallbackToSms,
		Title:          row.Title,
		Body:           row.Body,
		DataPayload:    row.DataPayload,
		ImageUrl:       row.ImageUrl,
		ScheduledAt:    row.ScheduledAt,
		CompletedAt:    row.CompletedAt,
		DeliveryCount:  row.DeliveryCount,
		SuccessCount:   row.SuccessCount,
		FailureCount:   row.FailureCount,
		TemplateID:     row.TemplateID,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
		InAppCategory:  row.InAppCategory,
		InAppActionUrl: row.InAppActionUrl,
		InAppExpiresAt: row.InAppExpiresAt,
		BroadcastID:    row.BroadcastID,
		BatchID:        row.BatchID,
		AdminKeyID:     row.AdminKeyID,
	}, row.SubscriberExternalID, textToPtr(row.AdminKeyName))
}

func adminNotificationFromDetailRow(row store.GetAdminNotificationByIDRow) AdminNotificationResponse {
	return adminNotificationToResponse(store.Notification{
		ID:             row.ID,
		ProjectID:      row.ProjectID,
		SubscriberID:   row.SubscriberID,
		Channels:       row.Channels,
		Priority:       row.Priority,
		Status:         row.Status,
		FallbackToSms:  row.FallbackToSms,
		Title:          row.Title,
		Body:           row.Body,
		DataPayload:    row.DataPayload,
		ImageUrl:       row.ImageUrl,
		ScheduledAt:    row.ScheduledAt,
		CompletedAt:    row.CompletedAt,
		DeliveryCount:  row.DeliveryCount,
		SuccessCount:   row.SuccessCount,
		FailureCount:   row.FailureCount,
		TemplateID:     row.TemplateID,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
		InAppCategory:  row.InAppCategory,
		InAppActionUrl: row.InAppActionUrl,
		InAppExpiresAt: row.InAppExpiresAt,
		BroadcastID:    row.BroadcastID,
		BatchID:        row.BatchID,
		AdminKeyID:     row.AdminKeyID,
	}, row.SubscriberExternalID, textToPtr(row.AdminKeyName))
}

func adminBroadcastToResponse(broadcast store.Broadcast, adminKeyName *string) AdminBroadcastResponse {
	return AdminBroadcastResponse{
		BroadcastResponse: broadcastToResponse(broadcast),
		AdminKeyName:      adminKeyName,
	}
}

func adminBroadcastFromListRow(row store.ListAdminBroadcastsCursorRow) AdminBroadcastResponse {
	return adminBroadcastToResponse(store.Broadcast{
		ID:                row.ID,
		ProjectID:         row.ProjectID,
		AudienceType:      row.AudienceType,
		Channels:          row.Channels,
		Priority:          row.Priority,
		FallbackToSms:     row.FallbackToSms,
		Title:             row.Title,
		Body:              row.Body,
		DataPayload:       row.DataPayload,
		ImageUrl:          row.ImageUrl,
		TemplateID:        row.TemplateID,
		TemplateVariables: row.TemplateVariables,
		ScheduledAt:       row.ScheduledAt,
		InAppCategory:     row.InAppCategory,
		InAppActionUrl:    row.InAppActionUrl,
		InAppExpiresAt:    row.InAppExpiresAt,
		Status:            row.Status,
		AudienceCutoffAt:  row.AudienceCutoffAt,
		ExpectedCount:     row.ExpectedCount,
		CreatedCount:      row.CreatedCount,
		CursorCreatedAt:   row.CursorCreatedAt,
		CursorID:          row.CursorID,
		CompletedAt:       row.CompletedAt,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
		AdminKeyID:        row.AdminKeyID,
	}, textToPtr(row.AdminKeyName))
}

func channelFlagsFor(channel string) (hasPush bool, hasSMS bool, hasInApp bool) {
	return channel == "push", channel == "sms", channel == "in_app"
}

func registerAdminSendingHandlers(sendAPI huma.API, readAPI huma.API, deps RouterDeps) {
	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminSendNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/notifications/send",
		Summary:       "Send a notification to one subscriber",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *adminSendSubscriberInput) (*adminSendSubscriberOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		name := identity.Name
		status, rawBody, err := sendSubscriberNotification(ctx, deps, project.ID, sendActor{AdminKeyID: identity.KeyID}, input.Body, func(notification store.Notification, subscriberExternalID string) ([]byte, error) {
			return json.Marshal(adminNotificationToResponse(notification, subscriberExternalID, &name))
		})
		if err != nil {
			return nil, sendProblem(err, "failed to validate send request")
		}
		var response AdminNotificationResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &adminSendSubscriberOutput{Status: status, Body: response}, nil
	})

	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminSendTopicNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/topics/{topic}/send",
		Summary:       "Send a notification to a topic",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *adminSendTopicInput) (*adminSendTopicOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		status, rawBody, err := sendTopicNotification(ctx, deps, project.ID, sendActor{AdminKeyID: identity.KeyID}, input.Topic, input.Body.toSendRequestBody(), func(topicSlug string, channels []string, batchID pgtype.UUID, notifications []store.Notification) ([]byte, error) {
			response := AdminTopicsSendResponse{
				TopicSlug:       topicSlug,
				Channels:        append([]string(nil), channels...),
				NotificationIDs: make([]string, 0, len(notifications)),
				SubscriberCount: len(notifications),
				BatchID:         batchID.String(),
			}
			if response.Channels == nil {
				response.Channels = []string{}
			}
			for _, notification := range notifications {
				response.NotificationIDs = append(response.NotificationIDs, notification.ID.String())
			}
			return json.Marshal(response)
		})
		if err != nil {
			return nil, sendProblem(err, "failed to validate send request")
		}
		var response AdminTopicsSendResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &adminSendTopicOutput{Status: status, Body: response}, nil
	})

	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminCreateBroadcast",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/broadcasts",
		Summary:       "Broadcast a notification to all subscribers",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *adminCreateBroadcastInput) (*adminCreateBroadcastOutput, error) {
		identity, err := adminIdentityOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		name := identity.Name
		status, rawBody, err := createBroadcastOperation(ctx, deps, project.ID, sendActor{AdminKeyID: identity.KeyID}, input.Body, func(broadcast store.Broadcast) ([]byte, error) {
			return json.Marshal(adminBroadcastToResponse(broadcast, &name))
		})
		if err != nil {
			return nil, sendProblem(err, "failed to create broadcast")
		}
		var response AdminBroadcastResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &adminCreateBroadcastOutput{Status: status, Body: response}, nil
	})

	huma.Register(sendAPI, huma.Operation{
		OperationID: "adminSendPreview",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/projects/{slug}/send/preview",
		Summary:     "Preview a send audience and channel reach",
	}, func(ctx context.Context, input *adminSendPreviewInput) (*adminSendPreviewOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := map[string]string{}
		audienceType := input.Body.Audience.Type
		switch audienceType {
		case "subscriber":
			if input.Body.Audience.SubscriberExternalID == nil || *input.Body.Audience.SubscriberExternalID == "" {
				fields["audience"] = "subscriber_external_id is required for a subscriber audience"
			}
		case "topic":
			if input.Body.Audience.TopicSlug == nil || *input.Body.Audience.TopicSlug == "" {
				fields["audience"] = "topic_slug is required for a topic audience"
			}
		case "all":
		default:
			fields["audience"] = "audience.type is required"
		}
		if len(input.Body.Channels) == 0 {
			fields["channels"] = "channels is required and must be non-empty"
		}
		seen := map[string]bool{}
		for _, channel := range input.Body.Channels {
			if seen[channel] {
				problem.AddFieldError(fields, "channels", "duplicate channel '"+channel+"'")
			}
			seen[channel] = true
		}
		if len(fields) > 0 {
			return nil, problem.NewValidation(fields)
		}
		response, err := buildSendPreview(ctx, deps, project.ID, input.Body)
		if err != nil {
			return nil, err
		}
		return &adminSendPreviewOutput{Body: response}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminListNotifications",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/notifications",
		Summary:     "List notifications in a project",
	}, func(ctx context.Context, input *adminNotificationListInput) (*adminNotificationListOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := map[string]string{}
		limit := 50
		if input.Limit != "" {
			parsedLimit, err := strconv.Atoi(input.Limit)
			if err != nil || parsedLimit < 1 || parsedLimit > 100 {
				fields["limit"] = "limit must be between 1 and 100"
			} else {
				limit = parsedLimit
			}
		}
		params := store.ListNotificationsCursorParams{
			ProjectID:  project.ID,
			LimitCount: int32(limit + 1),
		}
		if input.Status != "" {
			if !validNotificationStatus(input.Status) {
				fields["status"] = "status is invalid"
			} else {
				params.HasStatus = true
				params.Status = pgtype.Text{String: input.Status, Valid: true}
			}
		}
		if input.Channel != "" {
			if !validChannel(input.Channel) {
				fields["channel"] = "channel is invalid"
			} else {
				params.HasChannel = true
				params.Channel = pgtype.Text{String: input.Channel, Valid: true}
			}
		}
		if input.BatchID != "" {
			batchID, valid := parseUUID(input.BatchID)
			if !valid {
				fields["batch_id"] = "batch_id must be a valid UUID"
			} else {
				params.HasBatch = true
				params.BatchID = batchID
			}
		}
		if input.Cursor != "" {
			cursor, valid := decodeNotificationCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursorID, _ := parseUUID(cursor.ID)
				params.HasCursor = true
				params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
				params.CursorID = cursorID
			}
		}
		if len(fields) > 0 {
			return nil, problem.NewValidation(fields)
		}
		rows, err := deps.Queries.ListNotificationsCursor(ctx, params)
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list notifications")
		}
		data := make([]AdminNotificationResponse, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeNotificationCursor(rows[limit-1].CreatedAt.Time, rows[limit-1].ID.String())
				nextCursor = &encoded
				break
			}
			data = append(data, adminNotificationFromListRow(row))
		}
		return &adminNotificationListOutput{Body: adminNotificationListBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminGetNotification",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/notifications/{id}",
		Summary:     "Get a notification with redacted deliveries",
	}, func(ctx context.Context, input *adminNotificationDetailInput) (*adminNotificationDetailOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		notificationID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "notification not found")
		}
		row, err := deps.Queries.GetAdminNotificationByID(ctx, store.GetAdminNotificationByIDParams{ID: notificationID, ProjectID: project.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(http.StatusNotFound, "notification not found")
		}
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to get notification")
		}
		countRows, err := deps.Queries.DeliveryStatusCounts(ctx, store.DeliveryStatusCountsParams{NotificationID: notificationID, ProjectID: project.ID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count deliveries")
		}
		deliveryRows, err := deps.Queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notificationID, ProjectID: project.ID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list deliveries")
		}
		deliveries := make([]DeliveryResponse, 0, len(deliveryRows))
		for _, delivery := range deliveryRows {
			deliveries = append(deliveries, redactedDeliveryToResponse(delivery))
		}
		return &adminNotificationDetailOutput{Body: AdminNotificationDetailResponse{
			AdminNotificationResponse: adminNotificationFromDetailRow(row),
			DeliverySummary:           deliverySummaryFromCounts(countRows),
			Deliveries:                deliveries,
		}}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminGetNotificationBatch",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/notifications/batches/{batch_id}",
		Summary:     "Get a notification batch summary",
	}, func(ctx context.Context, input *adminNotificationBatchInput) (*adminNotificationBatchOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		batchID, valid := parseUUID(input.BatchID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "batch not found")
		}
		window, err := deps.Queries.NotificationBatchWindow(ctx, store.NotificationBatchWindowParams{ProjectID: project.ID, BatchID: batchID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to read batch")
		}
		if window.Total == 0 {
			return nil, problem.New(http.StatusNotFound, "batch not found")
		}
		statusRows, err := deps.Queries.NotificationBatchStatusCounts(ctx, store.NotificationBatchStatusCountsParams{ProjectID: project.ID, BatchID: batchID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count batch statuses")
		}
		deliveryRows, err := deps.Queries.NotificationBatchDeliveryCounts(ctx, store.NotificationBatchDeliveryCountsParams{ProjectID: project.ID, BatchID: batchID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count batch deliveries")
		}
		statusCounts := map[string]int{
			string(lifecycle.NotificationScheduled):  0,
			string(lifecycle.NotificationPending):    0,
			string(lifecycle.NotificationProcessing): 0,
			string(lifecycle.NotificationCompleted):  0,
			string(lifecycle.NotificationFailed):     0,
		}
		for _, row := range statusRows {
			statusCounts[row.Status] = int(row.Count)
		}
		deliveryCounts := make([]store.DeliveryStatusCountsRow, 0, len(deliveryRows))
		for _, row := range deliveryRows {
			deliveryCounts = append(deliveryCounts, store.DeliveryStatusCountsRow{Status: row.Status, Count: row.Count})
		}
		return &adminNotificationBatchOutput{Body: NotificationBatchResponse{
			BatchID:         batchID.String(),
			FirstCreatedAt:  window.FirstCreatedAt.Time,
			LastCreatedAt:   window.LastCreatedAt.Time,
			Total:           int(window.Total),
			StatusCounts:    statusCounts,
			DeliverySummary: deliverySummaryFromCounts(deliveryCounts),
		}}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminListBroadcasts",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/broadcasts",
		Summary:     "List broadcasts in a project",
	}, func(ctx context.Context, input *adminBroadcastListInput) (*adminBroadcastListOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		fields := map[string]string{}
		limit := 50
		if input.Limit != "" {
			parsedLimit, err := strconv.Atoi(input.Limit)
			if err != nil || parsedLimit < 1 || parsedLimit > 100 {
				fields["limit"] = "limit must be between 1 and 100"
			} else {
				limit = parsedLimit
			}
		}
		params := store.ListAdminBroadcastsCursorParams{
			ProjectID:  project.ID,
			LimitCount: int32(limit + 1),
		}
		if input.Cursor != "" {
			cursor, valid := decodeBroadcastCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursorID, _ := parseUUID(cursor.ID)
				params.HasCursor = true
				params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
				params.CursorID = cursorID
			}
		}
		if len(fields) > 0 {
			return nil, problem.NewValidation(fields)
		}
		rows, err := deps.Queries.ListAdminBroadcastsCursor(ctx, params)
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list broadcasts")
		}
		data := make([]AdminBroadcastResponse, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeBroadcastCursorAt(rows[limit-1].CreatedAt.Time, rows[limit-1].ID.String())
				nextCursor = &encoded
				break
			}
			data = append(data, adminBroadcastFromListRow(row))
		}
		return &adminBroadcastListOutput{Body: adminBroadcastListBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(readAPI, huma.Operation{
		OperationID: "adminGetBroadcast",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/projects/{slug}/broadcasts/{id}",
		Summary:     "Get a broadcast",
	}, func(ctx context.Context, input *adminBroadcastDetailInput) (*adminBroadcastDetailOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		broadcast, err := adminBroadcastByID(ctx, deps, project.ID, input.ID)
		if err != nil {
			return nil, err
		}
		return &adminBroadcastDetailOutput{Body: broadcast}, nil
	})

	huma.Register(sendAPI, huma.Operation{
		OperationID:   "adminCancelBroadcast",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/projects/{slug}/broadcasts/{id}/cancel",
		Summary:       "Cancel a broadcast",
		DefaultStatus: http.StatusOK,
	}, func(ctx context.Context, input *adminCancelBroadcastInput) (*adminCancelBroadcastOutput, error) {
		project, err := adminProjectBySlug(ctx, deps, input.Slug)
		if err != nil {
			return nil, err
		}
		broadcastID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "broadcast not found")
		}
		if _, err := deps.Queries.CancelBroadcast(ctx, store.CancelBroadcastParams{ID: broadcastID, ProjectID: project.ID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(http.StatusInternalServerError, "failed to cancel broadcast")
		}
		broadcast, err := adminBroadcastByID(ctx, deps, project.ID, input.ID)
		if err != nil {
			return nil, err
		}
		return &adminCancelBroadcastOutput{Status: http.StatusOK, Body: broadcast}, nil
	})
}

func adminBroadcastByID(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, id string) (AdminBroadcastResponse, error) {
	broadcastID, valid := parseUUID(id)
	if !valid {
		return AdminBroadcastResponse{}, problem.New(http.StatusNotFound, "broadcast not found")
	}
	row, err := deps.Queries.GetAdminBroadcastByID(ctx, store.GetAdminBroadcastByIDParams{ID: broadcastID, ProjectID: projectID})
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminBroadcastResponse{}, problem.New(http.StatusNotFound, "broadcast not found")
	}
	if err != nil {
		return AdminBroadcastResponse{}, problem.New(http.StatusInternalServerError, "failed to get broadcast")
	}
	return adminBroadcastToResponse(store.Broadcast{
		ID:                row.ID,
		ProjectID:         row.ProjectID,
		AudienceType:      row.AudienceType,
		Channels:          row.Channels,
		Priority:          row.Priority,
		FallbackToSms:     row.FallbackToSms,
		Title:             row.Title,
		Body:              row.Body,
		DataPayload:       row.DataPayload,
		ImageUrl:          row.ImageUrl,
		TemplateID:        row.TemplateID,
		TemplateVariables: row.TemplateVariables,
		ScheduledAt:       row.ScheduledAt,
		InAppCategory:     row.InAppCategory,
		InAppActionUrl:    row.InAppActionUrl,
		InAppExpiresAt:    row.InAppExpiresAt,
		Status:            row.Status,
		AudienceCutoffAt:  row.AudienceCutoffAt,
		ExpectedCount:     row.ExpectedCount,
		CreatedCount:      row.CreatedCount,
		CursorCreatedAt:   row.CursorCreatedAt,
		CursorID:          row.CursorID,
		CompletedAt:       row.CompletedAt,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
		AdminKeyID:        row.AdminKeyID,
	}, textToPtr(row.AdminKeyName)), nil
}

func buildSendPreview(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, body AdminSendPreviewBody) (AdminSendPreviewResponse, error) {
	response := AdminSendPreviewResponse{Channels: make([]AdminChannelReadiness, 0, len(body.Channels))}
	switch body.Audience.Type {
	case "subscriber":
		externalID := ""
		if body.Audience.SubscriberExternalID != nil {
			externalID = *body.Audience.SubscriberExternalID
		}
		subscriber, err := deps.Queries.GetSubscriberByExternalID(ctx, store.GetSubscriberByExternalIDParams{ProjectID: projectID, ExternalID: externalID})
		if errors.Is(err, pgx.ErrNoRows) {
			response.Subscriber = &AdminSubscriberReachability{}
			for _, channel := range body.Channels {
				configured, err := previewChannelConfigured(ctx, deps, projectID, channel)
				if err != nil {
					return AdminSendPreviewResponse{}, err
				}
				response.Channels = append(response.Channels, AdminChannelReadiness{Channel: channel, Configured: configured})
			}
			return response, nil
		}
		if err != nil {
			return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to get subscriber")
		}
		devices, err := deps.Queries.ListActiveDevicesBySubscriber(ctx, store.ListActiveDevicesBySubscriberParams{SubscriberID: subscriber.ID, ProjectID: projectID})
		if err != nil {
			return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to list subscriber devices")
		}
		hasPhone := subscriber.PhoneNumber.Valid && subscriber.PhoneNumber.String != ""
		response.AudienceCount = 1
		response.Subscriber = &AdminSubscriberReachability{Exists: true, HasPushDevice: len(devices) > 0, HasPhone: hasPhone}
		for _, channel := range body.Channels {
			configured, err := previewChannelConfigured(ctx, deps, projectID, channel)
			if err != nil {
				return AdminSendPreviewResponse{}, err
			}
			recipientCount := 1
			if channel == "sms" && !hasPhone {
				recipientCount = 0
			}
			if channel == "push" && len(devices) == 0 {
				recipientCount = 0
			}
			response.Channels = append(response.Channels, AdminChannelReadiness{Channel: channel, Configured: configured, RecipientCount: recipientCount})
		}
		return response, nil
	case "topic":
		topicSlug := ""
		if body.Audience.TopicSlug != nil {
			topicSlug = *body.Audience.TopicSlug
		}
		topic, err := deps.Queries.GetTopicBySlug(ctx, store.GetTopicBySlugParams{ProjectID: projectID, Slug: topicSlug})
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminSendPreviewResponse{}, problem.New(http.StatusNotFound, "topic not found")
		}
		if err != nil {
			return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to get topic")
		}
		audience, err := deps.Queries.CountTopicAudience(ctx, store.CountTopicAudienceParams{ProjectID: projectID, TopicID: topic.ID})
		if err != nil {
			return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to count topic audience")
		}
		response.AudienceCount = int(audience)
		for _, channel := range body.Channels {
			configured, err := previewChannelConfigured(ctx, deps, projectID, channel)
			if err != nil {
				return AdminSendPreviewResponse{}, err
			}
			hasPush, hasSMS, hasInApp := channelFlagsFor(channel)
			recipients, err := deps.Queries.CountTopicRecipients(ctx, store.CountTopicRecipientsParams{ProjectID: projectID, TopicID: topic.ID, HasPush: hasPush, HasSms: hasSMS, HasInApp: hasInApp})
			if err != nil {
				return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to count topic recipients")
			}
			response.Channels = append(response.Channels, AdminChannelReadiness{Channel: channel, Configured: configured, RecipientCount: int(recipients)})
		}
		return response, nil
	case "all":
		hasPush := hasChannel(body.Channels, "push")
		hasSMS := hasChannel(body.Channels, "sms")
		hasInApp := hasChannel(body.Channels, "in_app")
		audience, err := deps.Queries.CountBroadcastRecipientsAll(ctx, store.CountBroadcastRecipientsAllParams{ProjectID: projectID, HasPush: hasPush, HasSms: hasSMS, HasInApp: hasInApp})
		if err != nil {
			return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to count audience")
		}
		response.AudienceCount = int(audience)
		for _, channel := range body.Channels {
			configured, err := previewChannelConfigured(ctx, deps, projectID, channel)
			if err != nil {
				return AdminSendPreviewResponse{}, err
			}
			channelPush, channelSMS, channelInApp := channelFlagsFor(channel)
			recipients, err := deps.Queries.CountBroadcastRecipientsAll(ctx, store.CountBroadcastRecipientsAllParams{ProjectID: projectID, HasPush: channelPush, HasSms: channelSMS, HasInApp: channelInApp})
			if err != nil {
				return AdminSendPreviewResponse{}, problem.New(http.StatusInternalServerError, "failed to count channel recipients")
			}
			response.Channels = append(response.Channels, AdminChannelReadiness{Channel: channel, Configured: configured, RecipientCount: int(recipients)})
		}
		return response, nil
	default:
		return AdminSendPreviewResponse{}, problem.NewValidation(map[string]string{"audience": "audience.type is invalid"})
	}
}

func previewChannelConfigured(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, channel string) (bool, error) {
	if channel == "in_app" {
		return true, nil
	}
	configured, err := channelConfigured(ctx, deps, projectID, channel)
	if err != nil {
		return false, problem.New(http.StatusInternalServerError, "failed to check channel provider")
	}
	return configured, nil
}
