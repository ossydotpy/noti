package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/rendering"
	"github.com/ossydotpy/noti/server/internal/store"
)

type SendContent struct {
	Title       *string        `json:"title,omitempty"`
	Body        *string        `json:"body,omitempty"`
	DataPayload map[string]any `json:"data_payload,omitempty"`
	ImageURL    *string        `json:"image_url,omitempty"`
}

type InAppOverrides struct {
	Category  *string    `json:"category,omitempty"`
	ActionURL *string    `json:"action_url,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type SendRequestBody struct {
	SubscriberExternalID *string         `json:"subscriber_external_id,omitempty"`
	Channels             []string        `json:"channels,omitempty"`
	Content              *SendContent    `json:"content,omitempty"`
	TemplateID           *string         `json:"template_id,omitempty"`
	TemplateName         *string         `json:"template_name,omitempty"`
	TemplateVariables    map[string]any  `json:"template_variables,omitempty"`
	Priority             string          `json:"priority,omitempty"`
	FallbackToSMS        bool            `json:"fallback_to_sms,omitempty"`
	ScheduledAt          *time.Time      `json:"scheduled_at,omitempty"`
	InApp                *InAppOverrides `json:"in_app,omitempty"`
}

type sendInput struct {
	Body SendRequestBody
}

type sendOutput struct {
	Status int
	Body   NotificationResponse
}

type topicSendInput struct {
	Slug string `path:"slug"`
	Body SendRequestBody
}

type topicSendOutput struct {
	Status int
	Body   TopicsSendResponse
}

type TopicsSendResponse struct {
	TopicSlug       string   `json:"topic_slug"`
	Channels        []string `json:"channels"`
	SubscriberCount int      `json:"subscriber_count"`
	NotificationIDs []string `json:"notification_ids"`
}

type getNotificationInput struct {
	ID string `path:"id"`
}

type getNotificationOutput struct {
	Body NotificationDetailResponse
}

type validatedSend struct {
	Subscriber store.Subscriber
	Template   *store.Template
	Source     SendContent
	Priority   string
	Variables  map[string]any
}

func hasChannel(channels []string, target string) bool {
	for _, channel := range channels {
		if channel == target {
			return true
		}
	}
	return false
}

func distinctChannels(channels []string) []string {
	seen := map[string]bool{}
	distinct := []string{}
	for _, channel := range channels {
		if seen[channel] {
			continue
		}
		seen[channel] = true
		distinct = append(distinct, channel)
	}
	return distinct
}

func channelConfigured(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, channel string) (bool, error) {
	rows, err := deps.Queries.ListActiveProvidersForChannel(ctx, store.ListActiveProvidersForChannelParams{ProjectID: projectID, Channel: channel})
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if _, ok := deps.Registry.Get(row.ProviderType); !ok {
			continue
		}
		if err := deps.Registry.ValidateConfig(row.ProviderType, json.RawMessage(row.Config)); err != nil {
			continue
		}
		if _, err := providers.ResolveSecrets(json.RawMessage(row.SecretEnvRefs)); err != nil {
			continue
		}
		return true, nil
	}
	return false, nil
}

func validateSendRequest(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, body SendRequestBody, subscriberRequired bool) (validatedSend, error) {
	fields := map[string]string{}
	result := validatedSend{Variables: body.TemplateVariables}
	if result.Variables == nil {
		result.Variables = map[string]any{}
	}
	contentPresent := body.Content != nil
	templateIDPresent := body.TemplateID != nil
	templateNamePresent := body.TemplateName != nil
	sourceCount := 0
	if contentPresent {
		sourceCount++
	}
	if templateIDPresent {
		sourceCount++
	}
	if templateNamePresent {
		sourceCount++
	}
	if sourceCount == 0 {
		fields["content"] = "exactly one of content, template_id, template_name is required"
	}
	if sourceCount > 1 {
		if contentPresent {
			addFieldError(fields, "content", "only one of content, template_id, template_name may be provided")
		}
		if templateIDPresent {
			addFieldError(fields, "template_id", "only one of content, template_id, template_name may be provided")
		}
		if templateNamePresent {
			addFieldError(fields, "template_name", "only one of content, template_id, template_name may be provided")
		}
	}
	if len(body.Channels) == 0 {
		fields["channels"] = "channels is required and must be non-empty"
	} else {
		seen := map[string]bool{}
		for _, channel := range body.Channels {
			if channel != "push" && channel != "sms" && channel != "in_app" {
				addFieldError(fields, "channels", fmt.Sprintf("unknown channel '%s'", channel))
			}
			if seen[channel] {
				addFieldError(fields, "channels", fmt.Sprintf("duplicate channel '%s'", channel))
			}
			seen[channel] = true
		}
	}
	result.Priority = body.Priority
	if result.Priority == "" {
		result.Priority = "normal"
	} else if result.Priority != "high" && result.Priority != "normal" {
		fields["priority"] = "priority must be high or normal"
	}
	if body.InApp != nil && !hasChannel(body.Channels, "in_app") {
		fields["in_app"] = "in_app overrides require the in_app channel"
	}
	if body.FallbackToSMS && !hasChannel(body.Channels, "push") {
		fields["fallback_to_sms"] = "fallback_to_sms requires the push channel"
	}
	if subscriberRequired {
		if body.SubscriberExternalID == nil || *body.SubscriberExternalID == "" {
			fields["subscriber_external_id"] = "subscriber_external_id is required"
		} else {
			subscriber, err := deps.Queries.GetSubscriberByExternalID(ctx, store.GetSubscriberByExternalIDParams{ProjectID: projectID, ExternalID: *body.SubscriberExternalID})
			if errors.Is(err, pgx.ErrNoRows) {
				fields["subscriber_external_id"] = "subscriber not found"
			} else if err != nil {
				return validatedSend{}, err
			} else {
				result.Subscriber = subscriber
			}
		}
	}
	if contentPresent {
		titleEmpty := body.Content.Title == nil || *body.Content.Title == ""
		bodyEmpty := body.Content.Body == nil || *body.Content.Body == ""
		if titleEmpty && bodyEmpty {
			addFieldError(fields, "content", "title and body must not both be empty")
		}
	}
	var resolvedTemplate *store.Template
	if templateIDPresent {
		templateUUID, valid := parseUUID(*body.TemplateID)
		if !valid {
			fields["template_id"] = "template_id must be a valid UUID"
		} else {
			template, err := deps.Queries.GetTemplateByIDForSend(ctx, store.GetTemplateByIDForSendParams{ID: templateUUID, ProjectID: projectID})
			if errors.Is(err, pgx.ErrNoRows) {
				fields["template_id"] = "template not found"
			} else if err != nil {
				return validatedSend{}, err
			} else {
				resolvedTemplate = &template
			}
		}
	}
	if templateNamePresent {
		template, err := deps.Queries.GetLatestTemplateByName(ctx, store.GetLatestTemplateByNameParams{Name: *body.TemplateName, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			fields["template_name"] = "template not found"
		} else if err != nil {
			return validatedSend{}, err
		} else if resolvedTemplate == nil {
			resolvedTemplate = &template
		}
	}
	if resolvedTemplate != nil && len(body.Channels) > 0 && resolvedTemplate.Channel != "*" {
		for _, channel := range body.Channels {
			if channel != resolvedTemplate.Channel {
				field := "template_name"
				if templateIDPresent {
					field = "template_id"
				}
				addFieldError(fields, field, fmt.Sprintf("template channel '%s' does not match requested channel '%s'", resolvedTemplate.Channel, channel))
				break
			}
		}
	}
	for _, channel := range distinctChannels(body.Channels) {
		if channel != "push" && channel != "sms" {
			continue
		}
		configured, err := channelConfigured(ctx, deps, projectID, channel)
		if err != nil {
			return validatedSend{}, err
		}
		if !configured {
			addFieldError(fields, "channels", fmt.Sprintf("no configured provider for channel '%s'", channel))
		}
	}
	if len(fields) > 0 {
		return validatedSend{}, newValidationProblem(fields)
	}
	result.Template = resolvedTemplate
	if contentPresent {
		result.Source = *body.Content
	} else if resolvedTemplate != nil {
		var content SendContent
		if len(resolvedTemplate.Content) > 0 {
			if err := json.Unmarshal(resolvedTemplate.Content, &content); err != nil {
				return validatedSend{}, fmt.Errorf("decode template content: %w", err)
			}
		}
		result.Source = content
	}
	return result, nil
}

func renderNotificationFields(source SendContent, subscriber store.Subscriber, variables map[string]any) (title *string, body *string, dataPayload map[string]any, imageURL *string) {
	renderingSubscriber := subscriberToRenderingContext(subscriber)
	if source.Title != nil {
		rendered := rendering.RenderString(*source.Title, renderingSubscriber, variables)
		title = &rendered
	}
	if source.Body != nil {
		rendered := rendering.RenderString(*source.Body, renderingSubscriber, variables)
		body = &rendered
	}
	dataPayload = rendering.RenderPayload(source.DataPayload, renderingSubscriber, variables)
	imageURL = source.ImageURL
	return title, body, dataPayload, imageURL
}

func createNotificationInTx(ctx context.Context, deps RouterDeps, txQueries *store.Queries, tx pgx.Tx, projectID pgtype.UUID, subscriber store.Subscriber, body SendRequestBody, validated validatedSend) (store.Notification, error) {
	title, renderedBody, dataPayload, imageURL := renderNotificationFields(validated.Source, subscriber, validated.Variables)
	channelsJSON, err := json.Marshal(body.Channels)
	if err != nil {
		return store.Notification{}, err
	}
	dataJSON, err := json.Marshal(dataPayload)
	if err != nil {
		return store.Notification{}, err
	}
	now := time.Now().UTC()
	status := "pending"
	if body.ScheduledAt != nil && body.ScheduledAt.After(now) {
		status = "scheduled"
	}
	params := store.CreateNotificationParams{
		ProjectID:     projectID,
		SubscriberID:  subscriber.ID,
		Channels:      channelsJSON,
		Priority:      validated.Priority,
		Status:        status,
		FallbackToSms: body.FallbackToSMS,
		DataPayload:   dataJSON,
	}
	if title != nil {
		params.Title = pgtype.Text{String: *title, Valid: true}
	}
	if renderedBody != nil {
		params.Body = pgtype.Text{String: *renderedBody, Valid: true}
	}
	if imageURL != nil {
		params.ImageUrl = pgtype.Text{String: *imageURL, Valid: true}
	}
	if body.ScheduledAt != nil {
		params.ScheduledAt = pgtype.Timestamptz{Time: *body.ScheduledAt, Valid: true}
	}
	if validated.Template != nil {
		params.TemplateID = pgtype.UUID{Bytes: validated.Template.ID.Bytes, Valid: true}
	}
	if body.InApp != nil {
		if body.InApp.Category != nil {
			params.InAppCategory = pgtype.Text{String: *body.InApp.Category, Valid: true}
		}
		if body.InApp.ActionURL != nil {
			params.InAppActionUrl = pgtype.Text{String: *body.InApp.ActionURL, Valid: true}
		}
		if body.InApp.ExpiresAt != nil {
			params.InAppExpiresAt = pgtype.Timestamptz{Time: *body.InApp.ExpiresAt, Valid: true}
		}
	}
	notification, err := txQueries.CreateNotification(ctx, params)
	if err != nil {
		return store.Notification{}, err
	}
	if status == "pending" {
		if deps.RiverClient == nil {
			return store.Notification{}, fmt.Errorf("river client is not configured")
		}
		if _, err := deps.RiverClient.InsertTx(ctx, tx, jobs.ProcessNotificationJobArgs{
			NotificationID: notification.ID.String(),
			ProjectID:      projectID.String(),
		}, &river.InsertOpts{MaxAttempts: 5}); err != nil {
			return store.Notification{}, fmt.Errorf("enqueue process notification job: %w", err)
		}
	}
	return notification, nil
}

func claimOutcome(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, request idempotencyRequest) (storedBody string, storedStatus int, outcome string, err error) {
	claim, lookupErr := deps.Queries.GetIdempotencyClaim(ctx, store.GetIdempotencyClaimParams{ProjectID: projectID, Key: request.Key})
	if errors.Is(lookupErr, pgx.ErrNoRows) {
		return "", 0, "retry", nil
	}
	if lookupErr != nil {
		return "", 0, "", lookupErr
	}
	now := time.Now().UTC()
	if claim.ExpiresAt.Valid && !claim.ExpiresAt.Time.After(now) {
		if err := deps.Queries.DeleteIdempotencyClaim(ctx, store.DeleteIdempotencyClaimParams{ProjectID: projectID, Key: request.Key}); err != nil {
			return "", 0, "", err
		}
		return "", 0, "retry", nil
	}
	if claim.RequestHash != request.Hash {
		return "", 0, "conflict", nil
	}
	if !claim.ResponseStatus.Valid {
		return "", 0, "in_progress", nil
	}
	return claim.ResponseBody.String, int(claim.ResponseStatus.Int32), "replay", nil
}

func claimProblem(outcome string) error {
	if outcome == "conflict" {
		return newProblemWithCode(http.StatusConflict, "idempotency_key_conflict", "idempotency key already used with a different request")
	}
	return newProblemWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
}

func registerNotificationHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID:   "sendNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/notifications/send",
		Summary:       "Send a notification",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *sendInput) (*sendOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		validated, err := validateSendRequest(ctx, deps, projectID, input.Body, true)
		if err != nil {
			if problem, isProblem := err.(*Problem); isProblem {
				return nil, problem
			}
			return nil, newProblem(http.StatusInternalServerError, "failed to validate send request")
		}
		request, hasRequest := idempotencyFromContext(ctx)
		for attempt := 0; attempt < 3; attempt++ {
			tx, err := deps.Pool.Begin(ctx)
			if err != nil {
				return nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
			}
			txQueries := deps.Queries.WithTx(tx)
			if hasRequest && request.Key != "" {
				_, claimErr := txQueries.InsertIdempotencyClaim(ctx, store.InsertIdempotencyClaimParams{
					ProjectID:   projectID,
					Key:         request.Key,
					RequestHash: request.Hash,
					ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(24 * time.Hour), Valid: true},
				})
				if errors.Is(claimErr, pgx.ErrNoRows) {
					_ = tx.Rollback(ctx)
					storedBody, _, outcome, outcomeErr := claimOutcome(ctx, deps, projectID, request)
					if outcomeErr != nil {
						return nil, newProblem(http.StatusInternalServerError, "failed to read idempotency claim")
					}
					if outcome == "retry" {
						continue
					}
					if outcome != "replay" {
						return nil, claimProblem(outcome)
					}
					var replayed NotificationResponse
					if err := json.Unmarshal([]byte(storedBody), &replayed); err != nil {
						return nil, newProblem(http.StatusInternalServerError, "failed to decode stored response")
					}
					return &sendOutput{Status: http.StatusAccepted, Body: replayed}, nil
				}
				if claimErr != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to claim idempotency key")
				}
			}
			notification, err := createNotificationInTx(ctx, deps, txQueries, tx, projectID, validated.Subscriber, input.Body, validated)
			if err != nil {
				_ = tx.Rollback(ctx)
				return nil, newProblem(http.StatusInternalServerError, "failed to create notification")
			}
			response := notificationToResponse(notification)
			if hasRequest && request.Key != "" {
				responseBytes, err := json.Marshal(response)
				responseBytes = append(responseBytes, '\n')
				if err != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to encode response")
				}
				if _, err := txQueries.CompleteIdempotencyClaim(ctx, store.CompleteIdempotencyClaimParams{
					ProjectID:      projectID,
					Key:            request.Key,
					ResponseStatus: pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
					ResponseBody:   pgtype.Text{String: string(responseBytes), Valid: true},
				}); err != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to complete idempotency claim")
				}
			}
			if err := tx.Commit(ctx); err != nil {
				_ = tx.Rollback(ctx)
				return nil, newProblem(http.StatusInternalServerError, "failed to commit notification")
			}
			return &sendOutput{Status: http.StatusAccepted, Body: response}, nil
		}
		return nil, newProblemWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
	})

	huma.Register(api, huma.Operation{
		OperationID:   "sendTopicNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/topics/{slug}/send",
		Summary:       "Send a notification to a topic",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *topicSendInput) (*topicSendOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		topic, err := deps.Queries.GetTopicBySlug(ctx, store.GetTopicBySlugParams{ProjectID: projectID, Slug: input.Slug})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "topic not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get topic")
		}
		validated, err := validateSendRequest(ctx, deps, projectID, input.Body, false)
		if err != nil {
			if problem, isProblem := err.(*Problem); isProblem {
				return nil, problem
			}
			return nil, newProblem(http.StatusInternalServerError, "failed to validate send request")
		}
		recipients, err := deps.Queries.ListTopicRecipients(ctx, store.ListTopicRecipientsParams{ProjectID: projectID, TopicID: topic.ID})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list topic recipients")
		}
		request, hasRequest := idempotencyFromContext(ctx)
		response := TopicsSendResponse{
			TopicSlug:       input.Slug,
			Channels:        append([]string(nil), input.Body.Channels...),
			NotificationIDs: []string{},
		}
		if response.Channels == nil {
			response.Channels = []string{}
		}
		if hasRequest && request.Key != "" && len(recipients) == 0 {
			for attempt := 0; attempt < 3; attempt++ {
				tx, err := deps.Pool.Begin(ctx)
				if err != nil {
					return nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
				}
				txQueries := deps.Queries.WithTx(tx)
				_, claimErr := txQueries.InsertIdempotencyClaim(ctx, store.InsertIdempotencyClaimParams{
					ProjectID:   projectID,
					Key:         request.Key,
					RequestHash: request.Hash,
					ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(24 * time.Hour), Valid: true},
				})
				if errors.Is(claimErr, pgx.ErrNoRows) {
					_ = tx.Rollback(ctx)
					storedBody, _, outcome, outcomeErr := claimOutcome(ctx, deps, projectID, request)
					if outcomeErr != nil {
						return nil, newProblem(http.StatusInternalServerError, "failed to read idempotency claim")
					}
					if outcome == "retry" {
						continue
					}
					if outcome != "replay" {
						return nil, claimProblem(outcome)
					}
					var replayed TopicsSendResponse
					if err := json.Unmarshal([]byte(storedBody), &replayed); err != nil {
						return nil, newProblem(http.StatusInternalServerError, "failed to decode stored response")
					}
					return &topicSendOutput{Status: http.StatusAccepted, Body: replayed}, nil
				}
				if claimErr != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to claim idempotency key")
				}
				responseBytes, err := json.Marshal(response)
				responseBytes = append(responseBytes, '\n')
				if err != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to encode response")
				}
				if _, err := txQueries.CompleteIdempotencyClaim(ctx, store.CompleteIdempotencyClaimParams{
					ProjectID:      projectID,
					Key:            request.Key,
					ResponseStatus: pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
					ResponseBody:   pgtype.Text{String: string(responseBytes), Valid: true},
				}); err != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to complete idempotency claim")
				}
				if err := tx.Commit(ctx); err != nil {
					_ = tx.Rollback(ctx)
					return nil, newProblem(http.StatusInternalServerError, "failed to commit idempotency claim")
				}
				return &topicSendOutput{Status: http.StatusAccepted, Body: response}, nil
			}
			return nil, newProblemWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
		}
		notificationIDs := []string{}
		claimInserted := !(hasRequest && request.Key != "")
		for _, recipient := range recipients {
			created := false
			for attempt := 0; attempt < 3 && !created; attempt++ {
				tx, err := deps.Pool.Begin(ctx)
				if err != nil {
					return nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
				}
				txQueries := deps.Queries.WithTx(tx)
				claimInsertedThisAttempt := false
				if hasRequest && request.Key != "" && !claimInserted {
					_, claimErr := txQueries.InsertIdempotencyClaim(ctx, store.InsertIdempotencyClaimParams{
						ProjectID:   projectID,
						Key:         request.Key,
						RequestHash: request.Hash,
						ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(24 * time.Hour), Valid: true},
					})
					if errors.Is(claimErr, pgx.ErrNoRows) {
						_ = tx.Rollback(ctx)
						storedBody, _, outcome, outcomeErr := claimOutcome(ctx, deps, projectID, request)
						if outcomeErr != nil {
							return nil, newProblem(http.StatusInternalServerError, "failed to read idempotency claim")
						}
						if outcome == "retry" {
							continue
						}
						if outcome != "replay" {
							return nil, claimProblem(outcome)
						}
						var replayed TopicsSendResponse
						if err := json.Unmarshal([]byte(storedBody), &replayed); err != nil {
							return nil, newProblem(http.StatusInternalServerError, "failed to decode stored response")
						}
						return &topicSendOutput{Status: http.StatusAccepted, Body: replayed}, nil
					}
					if claimErr != nil {
						_ = tx.Rollback(ctx)
						return nil, newProblem(http.StatusInternalServerError, "failed to claim idempotency key")
					}
					claimInserted = true
					claimInsertedThisAttempt = true
				}
				notification, err := createNotificationInTx(ctx, deps, txQueries, tx, projectID, recipient, input.Body, validated)
				if err != nil {
					_ = tx.Rollback(ctx)
					if claimInsertedThisAttempt {
						claimInserted = false
					}
					continue
				}
				if err := tx.Commit(ctx); err != nil {
					_ = tx.Rollback(ctx)
					if claimInsertedThisAttempt {
						claimInserted = false
					}
					continue
				}
				notificationIDs = append(notificationIDs, notification.ID.String())
				created = true
			}
			if !created {
				return nil, newProblemWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
			}
		}
		response.NotificationIDs = notificationIDs
		response.SubscriberCount = len(notificationIDs)
		if hasRequest && request.Key != "" {
			tx, err := deps.Pool.Begin(ctx)
			if err != nil {
				return nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
			}
			txQueries := deps.Queries.WithTx(tx)
			responseBytes, err := json.Marshal(response)
			responseBytes = append(responseBytes, '\n')
			if err != nil {
				_ = tx.Rollback(ctx)
				return nil, newProblem(http.StatusInternalServerError, "failed to encode response")
			}
			if _, err := txQueries.CompleteIdempotencyClaim(ctx, store.CompleteIdempotencyClaimParams{
				ProjectID:      projectID,
				Key:            request.Key,
				ResponseStatus: pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
				ResponseBody:   pgtype.Text{String: string(responseBytes), Valid: true},
			}); err != nil {
				_ = tx.Rollback(ctx)
				return nil, newProblem(http.StatusInternalServerError, "failed to complete idempotency claim")
			}
			if err := tx.Commit(ctx); err != nil {
				_ = tx.Rollback(ctx)
				return nil, newProblem(http.StatusInternalServerError, "failed to commit idempotency claim")
			}
		}
		return &topicSendOutput{Status: http.StatusAccepted, Body: response}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getNotification",
		Method:      http.MethodGet,
		Path:        "/api/v1/notifications/{id}",
		Summary:     "Get a notification with deliveries",
	}, func(ctx context.Context, input *getNotificationInput) (*getNotificationOutput, error) {
		projectID, ok := ProjectIDFromContext(ctx)
		if !ok {
			return nil, newProblem(http.StatusInternalServerError, "project context missing")
		}
		notificationID, valid := parseUUID(input.ID)
		if !valid {
			return nil, newProblem(http.StatusNotFound, "notification not found")
		}
		notification, err := deps.Queries.GetNotificationByID(ctx, store.GetNotificationByIDParams{ID: notificationID, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, newProblem(http.StatusNotFound, "notification not found")
		}
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to get notification")
		}
		summary := DeliverySummaryResponse{}
		countRows, err := deps.Queries.DeliveryStatusCounts(ctx, store.DeliveryStatusCountsParams{NotificationID: notificationID, ProjectID: projectID})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to count deliveries")
		}
		for _, row := range countRows {
			summary.Total += int(row.Count)
			switch row.Status {
			case "pending":
				summary.Pending = int(row.Count)
			case "sent":
				summary.Sent = int(row.Count)
			case "delivered":
				summary.Delivered = int(row.Count)
			case "failed":
				summary.Failed = int(row.Count)
			}
		}
		deliveryRows, err := deps.Queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notificationID, ProjectID: projectID})
		if err != nil {
			return nil, newProblem(http.StatusInternalServerError, "failed to list deliveries")
		}
		deliveries := make([]DeliveryResponse, 0, len(deliveryRows))
		for _, delivery := range deliveryRows {
			deliveries = append(deliveries, deliveryToResponse(delivery))
		}
		return &getNotificationOutput{Body: NotificationDetailResponse{
			NotificationResponse: notificationToResponse(notification),
			DeliverySummary:      summary,
			Deliveries:           deliveries,
		}}, nil
	})
}
