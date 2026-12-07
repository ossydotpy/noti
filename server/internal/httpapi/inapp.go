package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/inapp"
	"github.com/ossydotpy/noti/server/internal/store"
)

type SessionResponseBody struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	SubscriberID string `json:"subscriber_id"`
	ExternalID   string `json:"external_id"`
}

type RevokeSessionResponseBody struct {
	RevokedCount int64  `json:"revoked_count"`
	SubscriberID string `json:"subscriber_id"`
	ExternalID   string `json:"external_id"`
}

type InAppFeedItem struct {
	ID           string     `json:"id"`
	Notification string     `json:"notification"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	Data         any        `json:"data"`
	Category     string     `json:"category"`
	ActionURL    *string    `json:"action_url"`
	ImageURL     *string    `json:"image_url"`
	SeenAt       *time.Time `json:"seen_at"`
	ReadAt       *time.Time `json:"read_at"`
	ArchivedAt   *time.Time `json:"archived_at"`
	ExpiresAt    *time.Time `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type InAppFeedBody struct {
	Data       []InAppFeedItem `json:"data"`
	NextCursor *string         `json:"next_cursor"`
}

type UnreadCountBody struct {
	Count int `json:"count"`
}

type SubscriberTopicItem struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Slug            string    `json:"slug"`
	Description     *string   `json:"description"`
	IsActive        bool      `json:"is_active"`
	SubscriberCount int       `json:"subscriber_count"`
	IsSubscribed    bool      `json:"is_subscribed"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type SubscriberTopicsBody struct {
	Data       []SubscriberTopicItem `json:"data"`
	NextCursor *string               `json:"next_cursor"`
}

type TopicActionBody struct {
	Detail     string  `json:"detail"`
	Topic      *string `json:"topic,omitempty"`
	Subscriber *string `json:"subscriber,omitempty"`
}

type createSessionBody struct {
	SubscriberExternalID *string `json:"subscriber_external_id,omitempty"`
	ExpiresIn            *int    `json:"expires_in,omitempty"`
	RefreshExpiresIn     *int    `json:"refresh_expires_in,omitempty"`
}

type createSessionInput struct {
	Body createSessionBody
}

type createSessionOutput struct {
	Status int
	Body   SessionResponseBody
}

type revokeSessionBody struct {
	SubscriberExternalID *string `json:"subscriber_external_id,omitempty"`
}

type revokeSessionInput struct {
	Body revokeSessionBody
}

type revokeSessionOutput struct {
	Body RevokeSessionResponseBody
}

type refreshSessionBody struct {
	RefreshToken *string `json:"refresh_token,omitempty"`
	ExpiresIn    *int    `json:"expires_in,omitempty"`
}

type refreshSessionInput struct {
	Body refreshSessionBody
}

type refreshSessionOutput struct {
	Body SessionResponseBody
}

type listInAppFeedInput struct {
	Cursor string `query:"cursor"`
	Limit  string `query:"limit"`
	Read   string `query:"read"`
}

type listInAppFeedOutput struct {
	Body InAppFeedBody
}

type unreadCountInput struct{}

type unreadCountOutput struct {
	Body UnreadCountBody
}

type markInAppReadInput struct {
	ID string `path:"id"`
}

type markInAppReadOutput struct {
	Body InAppFeedItem
}

type listSubscriberTopicsInput struct {
	Cursor string `query:"cursor"`
	Limit  string `query:"limit"`
}

type listSubscriberTopicsOutput struct {
	Body SubscriberTopicsBody
}

type subscribeTopicBody struct {
	Source   *string         `json:"source,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
}

type subscribeTopicInput struct {
	Slug string `path:"slug"`
	Body *subscribeTopicBody
}

type subscribeTopicOutput struct {
	Status int
	Body   TopicActionBody
}

type unsubscribeTopicInput struct {
	Slug string `path:"slug"`
}

type unsubscribeTopicOutput struct {
	Body TopicActionBody
}

type feedCursor struct {
	CreatedAt time.Time `json:"created_at"`
	ID        string    `json:"id"`
}

func encodeFeedCursor(createdAt time.Time, id string) string {
	encoded, err := json.Marshal(feedCursor{CreatedAt: createdAt, ID: id})
	if err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeFeedCursor(cursor string) (feedCursor, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return feedCursor{}, false
	}
	var parsed feedCursor
	if err := json.Unmarshal(decoded, &parsed); err != nil {
		return feedCursor{}, false
	}
	if _, ok := parseUUID(parsed.ID); !ok {
		return feedCursor{}, false
	}
	return parsed, true
}

func parseListLimit(raw string, fields map[string]string) int {
	limit := 50
	if raw == "" {
		return limit
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 1 || parsed > 100 {
		fields["limit"] = "limit must be an integer between 1 and 100"
		return limit
	}
	return parsed
}

func requestMetadataJSON(ctx context.Context) []byte {
	encoded, err := json.Marshal(map[string]string{
		"ip":         ClientIPFromContext(ctx),
		"user_agent": UserAgentFromContext(ctx),
	})
	if err != nil {
		return []byte("{}")
	}
	return encoded
}

func sessionSubscriber(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, externalID *string) (store.Subscriber, error) {
	if externalID == nil || *externalID == "" {
		return store.Subscriber{}, newValidationProblem(map[string]string{
			"subscriber_external_id": "subscriber_external_id is required",
		})
	}
	subscriber, err := deps.Queries.GetSubscriberByExternalIDIncludingArchived(ctx, store.GetSubscriberByExternalIDIncludingArchivedParams{
		ProjectID:  projectID,
		ExternalID: *externalID,
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!subscriber.IsActive || subscriber.ArchivedAt.Valid)) {
		return store.Subscriber{}, newProblem(http.StatusNotFound, "subscriber not found")
	}
	if err != nil {
		return store.Subscriber{}, newProblem(http.StatusInternalServerError, "failed to get subscriber")
	}
	return subscriber, nil
}

func inAppFeedItemToResponse(row store.InAppNotification) InAppFeedItem {
	return InAppFeedItem{
		ID:           row.ID.String(),
		Notification: row.NotificationID.String(),
		Title:        row.Title,
		Body:         row.Body,
		Data:         decodeJSONValue(row.DataPayload),
		Category:     row.Category,
		ActionURL:    textToPtr(row.ActionUrl),
		ImageURL:     textToPtr(row.ImageUrl),
		SeenAt:       timestamptzToPtr(row.SeenAt),
		ReadAt:       timestamptzToPtr(row.ReadAt),
		ArchivedAt:   timestamptzToPtr(row.ArchivedAt),
		ExpiresAt:    timestamptzToPtr(row.ExpiresAt),
		CreatedAt:    row.CreatedAt.Time,
		UpdatedAt:    row.UpdatedAt.Time,
	}
}

func subscriberTopicToResponse(topic store.Topic) SubscriberTopicItem {
	return SubscriberTopicItem{
		ID:              topic.ID.String(),
		Name:            topic.Name,
		Slug:            topic.Slug,
		Description:     textToPtr(topic.Description),
		IsActive:        topic.IsActive,
		SubscriberCount: int(topic.SubscriberCount),
		IsSubscribed:    true,
		CreatedAt:       topic.CreatedAt.Time,
		UpdatedAt:       topic.UpdatedAt.Time,
	}
}

func registerInAppSessionHandlers(api huma.API, deps RouterDeps, service *inapp.Service) {
	huma.Register(api, huma.Operation{
		OperationID: "createInAppSession",
		Method:      http.MethodPost,
		Path:        "/api/v1/in-app/sessions",
		Summary:     "Mint a subscriber access and refresh token pair",
	}, func(ctx context.Context, input *createSessionInput) (*createSessionOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, err := sessionSubscriber(ctx, deps, projectID, input.Body.SubscriberExternalID)
		if err != nil {
			return nil, err
		}
		accessToken, refreshToken, effectiveSAT, err := service.Issue(ctx, subscriber, projectID, input.Body.ExpiresIn, input.Body.RefreshExpiresIn, requestMetadataJSON(ctx))
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to issue session tokens")
		}
		return &createSessionOutput{
			Status: http.StatusCreated,
			Body: SessionResponseBody{
				AccessToken:  accessToken,
				RefreshToken: refreshToken,
				TokenType:    "Bearer",
				ExpiresIn:    effectiveSAT,
				SubscriberID: subscriber.ID.String(),
				ExternalID:   subscriber.ExternalID,
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "revokeInAppSession",
		Method:      http.MethodPost,
		Path:        "/api/v1/in-app/sessions/revoke",
		Summary:     "Revoke all refresh tokens for a subscriber",
	}, func(ctx context.Context, input *revokeSessionInput) (*revokeSessionOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, err := sessionSubscriber(ctx, deps, projectID, input.Body.SubscriberExternalID)
		if err != nil {
			return nil, err
		}
		count, err := service.RevokeAll(ctx, projectID, subscriber.ID)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to revoke refresh tokens")
		}
		return &revokeSessionOutput{Body: RevokeSessionResponseBody{
			RevokedCount: count,
			SubscriberID: subscriber.ID.String(),
			ExternalID:   subscriber.ExternalID,
		}}, nil
	})
}

func registerRefreshSessionHandler(api huma.API, deps RouterDeps, service *inapp.Service) {
	huma.Register(api, huma.Operation{
		OperationID: "refreshInAppSession",
		Method:      http.MethodPost,
		Path:        "/api/v1/in-app/sessions/refresh",
		Summary:     "Rotate a refresh token and issue a new token pair",
	}, func(ctx context.Context, input *refreshSessionInput) (*refreshSessionOutput, error) {
		if input.Body.RefreshToken == nil || *input.Body.RefreshToken == "" {
			return nil, newProblemWithCode(http.StatusUnauthorized, "invalid_token", "invalid refresh token")
		}
		accessToken, refreshToken, effectiveSAT, subscriber, _, err := service.Rotate(ctx, *input.Body.RefreshToken, input.Body.ExpiresIn, requestMetadataJSON(ctx))
		if errors.Is(err, inapp.ErrInvalidRefreshToken) {
			return nil, newProblemWithCode(http.StatusUnauthorized, "invalid_token", "invalid refresh token")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to rotate refresh token")
		}
		return &refreshSessionOutput{Body: SessionResponseBody{
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
			TokenType:    "Bearer",
			ExpiresIn:    effectiveSAT,
			SubscriberID: subscriber.ID.String(),
			ExternalID:   subscriber.ExternalID,
		}}, nil
	})
}

func registerInAppHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID: "listInAppFeed",
		Method:      http.MethodGet,
		Path:        "/api/v1/in-app",
		Summary:     "List the subscriber in-app feed",
	}, func(ctx context.Context, input *listInAppFeedInput) (*listInAppFeedOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, ok := SubscriberFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "subscriber context missing")
		}
		fields := map[string]string{}
		limit := parseListLimit(input.Limit, fields)
		var cursor feedCursor
		hasCursor := false
		if input.Cursor != "" {
			parsed, valid := decodeFeedCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursor = parsed
				hasCursor = true
			}
		}
		hasRead := false
		var readValue pgtype.Bool
		switch input.Read {
		case "":
		case "true":
			hasRead = true
			readValue = pgtype.Bool{Bool: true, Valid: true}
		case "false":
			hasRead = true
			readValue = pgtype.Bool{Bool: false, Valid: true}
		default:
			fields["read"] = "read must be true or false"
		}
		if len(fields) > 0 {
			return nil, newValidationProblem(fields)
		}
		params := store.ListInAppFeedParams{
			ProjectID:    projectID,
			SubscriberID: subscriber.ID,
			Now:          pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
			HasRead:      hasRead,
			Read:         readValue,
			HasCursor:    hasCursor,
			LimitCount:   int32(limit + 1),
		}
		if hasCursor {
			cursorID, _ := parseUUID(cursor.ID)
			params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
			params.CursorID = cursorID
		}
		rows, err := deps.Queries.ListInAppFeed(ctx, params)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list in-app feed")
		}
		data := make([]InAppFeedItem, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeFeedCursor(rows[limit-1].CreatedAt.Time, rows[limit-1].ID.String())
				nextCursor = &encoded
				break
			}
			data = append(data, inAppFeedItemToResponse(row))
		}
		return &listInAppFeedOutput{Body: InAppFeedBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getInAppUnreadCount",
		Method:      http.MethodGet,
		Path:        "/api/v1/in-app/unread-count",
		Summary:     "Count unread in-app notifications",
	}, func(ctx context.Context, input *unreadCountInput) (*unreadCountOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, ok := SubscriberFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "subscriber context missing")
		}
		count, err := deps.Queries.CountUnreadInApp(ctx, store.CountUnreadInAppParams{
			ProjectID:    projectID,
			SubscriberID: subscriber.ID,
			Now:          pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to count unread in-app notifications")
		}
		return &unreadCountOutput{Body: UnreadCountBody{Count: int(count)}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "markInAppRead",
		Method:      http.MethodPatch,
		Path:        "/api/v1/in-app/{id}/read",
		Summary:     "Mark an in-app notification as read",
	}, func(ctx context.Context, input *markInAppReadInput) (*markInAppReadOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, ok := SubscriberFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "subscriber context missing")
		}
		itemID, valid := parseUUID(input.ID)
		if !valid {
			return nil, newProblem(http.StatusNotFound, "in-app notification not found")
		}
		if _, err := deps.Queries.GetInAppByIDForSubscriber(ctx, store.GetInAppByIDForSubscriberParams{
			ID:           itemID,
			ProjectID:    projectID,
			SubscriberID: subscriber.ID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "in-app notification not found")
		} else if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get in-app notification")
		}
		row, err := deps.Queries.MarkInAppRead(ctx, store.MarkInAppReadParams{
			Now:          pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
			ID:           itemID,
			ProjectID:    projectID,
			SubscriberID: subscriber.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "in-app notification not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to mark in-app notification read")
		}
		return &markInAppReadOutput{Body: inAppFeedItemToResponse(row)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "listSubscriberTopics",
		Method:      http.MethodGet,
		Path:        "/api/v1/in-app/topics",
		Summary:     "List topics the subscriber is subscribed to",
	}, func(ctx context.Context, input *listSubscriberTopicsInput) (*listSubscriberTopicsOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, ok := SubscriberFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "subscriber context missing")
		}
		fields := map[string]string{}
		limit := parseListLimit(input.Limit, fields)
		var cursor feedCursor
		hasCursor := false
		if input.Cursor != "" {
			parsed, valid := decodeFeedCursor(input.Cursor)
			if !valid {
				fields["cursor"] = "cursor is invalid"
			} else {
				cursor = parsed
				hasCursor = true
			}
		}
		if len(fields) > 0 {
			return nil, newValidationProblem(fields)
		}
		params := store.ListSubscriberTopicsParams{
			ProjectID:    projectID,
			SubscriberID: subscriber.ID,
			HasCursor:    hasCursor,
			LimitCount:   int32(limit + 1),
		}
		if hasCursor {
			cursorID, _ := parseUUID(cursor.ID)
			params.CursorCreatedAt = pgtype.Timestamptz{Time: cursor.CreatedAt, Valid: true}
			params.CursorID = cursorID
		}
		rows, err := deps.Queries.ListSubscriberTopics(ctx, params)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list subscriber topics")
		}
		data := make([]SubscriberTopicItem, 0, limit)
		var nextCursor *string
		for index, row := range rows {
			if index >= limit {
				encoded := encodeFeedCursor(rows[limit-1].CreatedAt.Time, rows[limit-1].ID.String())
				nextCursor = &encoded
				break
			}
			data = append(data, subscriberTopicToResponse(row))
		}
		return &listSubscriberTopicsOutput{Body: SubscriberTopicsBody{Data: data, NextCursor: nextCursor}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "subscribeToTopic",
		Method:      http.MethodPost,
		Path:        "/api/v1/in-app/topics/{slug}/subscribe",
		Summary:     "Subscribe the subscriber to a topic",
	}, func(ctx context.Context, input *subscribeTopicInput) (*subscribeTopicOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, ok := SubscriberFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "subscriber context missing")
		}
		source := "api"
		var metadata []byte
		if input.Body != nil {
			if input.Body.Source != nil {
				source = *input.Body.Source
			}
			if len(input.Body.Metadata) > 0 {
				metadata = []byte(input.Body.Metadata)
			}
		}
		if source != "api" && source != "webhook" && source != "manual" {
			return nil, newValidationProblem(map[string]string{"source": "source must be one of api, webhook, manual"})
		}
		if len(metadata) == 0 {
			metadata = []byte("{}")
		}
		topic, err := deps.Queries.GetActiveTopicBySlug(ctx, store.GetActiveTopicBySlugParams{ProjectID: projectID, Slug: input.Slug})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "topic not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get topic")
		}
		tx, err := deps.Pool.Begin(ctx)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
		}
		defer tx.Rollback(ctx)
		txQueries := deps.Queries.WithTx(tx)
		existing, err := txQueries.GetTopicSubscription(ctx, store.GetTopicSubscriptionParams{
			ProjectID:    projectID,
			TopicID:      topic.ID,
			SubscriberID: subscriber.ID,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusInternalServerError, "failed to get topic subscription")
		}
		slug := topic.Slug
		externalID := subscriber.ExternalID
		if err == nil && !existing.UnsubscribedAt.Valid {
			return &subscribeTopicOutput{
				Status: http.StatusOK,
				Body:   TopicActionBody{Detail: "Already subscribed to this topic."},
			}, nil
		}
		if err == nil {
			if _, err := txQueries.ReactivateTopicSubscription(ctx, store.ReactivateTopicSubscriptionParams{
				ID:        existing.ID,
				ProjectID: projectID,
				Source:    source,
				Metadata:  metadata,
			}); err != nil {
				return nil, newProblem(http.StatusInternalServerError, "failed to reactivate topic subscription")
			}
		} else if _, err := txQueries.CreateTopicSubscription(ctx, store.CreateTopicSubscriptionParams{
			ProjectID:    projectID,
			TopicID:      topic.ID,
			SubscriberID: subscriber.ID,
			Source:       source,
			Metadata:     metadata,
		}); err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to create topic subscription")
		}
		if err := txQueries.RecomputeTopicSubscriberCount(ctx, store.RecomputeTopicSubscriberCountParams{
			ID:        topic.ID,
			ProjectID: projectID,
		}); err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to update topic subscriber count")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to commit topic subscription")
		}
		return &subscribeTopicOutput{
			Status: http.StatusCreated,
			Body: TopicActionBody{
				Detail:     "Subscribed successfully.",
				Topic:      &slug,
				Subscriber: &externalID,
			},
		}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "unsubscribeFromTopic",
		Method:      http.MethodPost,
		Path:        "/api/v1/in-app/topics/{slug}/unsubscribe",
		Summary:     "Unsubscribe the subscriber from a topic",
	}, func(ctx context.Context, input *unsubscribeTopicInput) (*unsubscribeTopicOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		subscriber, ok := SubscriberFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "subscriber context missing")
		}
		topic, err := deps.Queries.GetActiveTopicBySlug(ctx, store.GetActiveTopicBySlugParams{ProjectID: projectID, Slug: input.Slug})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "topic not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get topic")
		}
		tx, err := deps.Pool.Begin(ctx)
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
		}
		defer tx.Rollback(ctx)
		txQueries := deps.Queries.WithTx(tx)
		if _, err := txQueries.UnsubscribeTopicSubscription(ctx, store.UnsubscribeTopicSubscriptionParams{
			Now:          pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
			ProjectID:    projectID,
			TopicID:      topic.ID,
			SubscriberID: subscriber.ID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblemWithCode(http.StatusNotFound, "not_subscribed", "not subscribed to this topic")
		} else if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to unsubscribe from topic")
		}
		if err := txQueries.RecomputeTopicSubscriberCount(ctx, store.RecomputeTopicSubscriberCountParams{
			ID:        topic.ID,
			ProjectID: projectID,
		}); err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to update topic subscriber count")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to commit topic unsubscription")
		}
		slug := topic.Slug
		externalID := subscriber.ExternalID
		return &unsubscribeTopicOutput{Body: TopicActionBody{
			Detail:     "Unsubscribed successfully.",
			Topic:      &slug,
			Subscriber: &externalID,
		}}, nil
	})
}
