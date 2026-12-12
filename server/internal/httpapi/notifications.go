package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/jobs"
	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/providers"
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
	Channels             []string        `json:"channels,omitempty" enum:"push,sms,in_app"`
	Content              *SendContent    `json:"content,omitempty"`
	TemplateID           *string         `json:"template_id,omitempty"`
	TemplateName         *string         `json:"template_name,omitempty"`
	TemplateVariables    map[string]any  `json:"template_variables,omitempty" doc:"Per-key overrides of the template's stored variables."`
	Priority             *string         `json:"priority,omitempty" enum:"high,normal" default:"normal"`
	FallbackToSMS        bool            `json:"fallback_to_sms,omitempty"`
	ScheduledAt          *time.Time      `json:"scheduled_at,omitempty"`
	InApp                *InAppOverrides `json:"in_app,omitempty"`
}

type TopicSendRequestBody struct {
	Channels          []string        `json:"channels,omitempty" enum:"push,sms,in_app"`
	Content           *SendContent    `json:"content,omitempty"`
	TemplateID        *string         `json:"template_id,omitempty"`
	TemplateName      *string         `json:"template_name,omitempty"`
	TemplateVariables map[string]any  `json:"template_variables,omitempty" doc:"Per-key overrides of the template's stored variables."`
	Priority          *string         `json:"priority,omitempty" enum:"high,normal" default:"normal"`
	FallbackToSMS     bool            `json:"fallback_to_sms,omitempty"`
	ScheduledAt       *time.Time      `json:"scheduled_at,omitempty"`
	InApp             *InAppOverrides `json:"in_app,omitempty"`
}

func (body TopicSendRequestBody) toSendRequestBody() SendRequestBody {
	return SendRequestBody{
		Channels:          body.Channels,
		Content:           body.Content,
		TemplateID:        body.TemplateID,
		TemplateName:      body.TemplateName,
		TemplateVariables: body.TemplateVariables,
		Priority:          body.Priority,
		FallbackToSMS:     body.FallbackToSMS,
		ScheduledAt:       body.ScheduledAt,
		InApp:             body.InApp,
	}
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
	Channels        []string `json:"channels" enum:"push,sms,in_app"`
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

type sendActor struct {
	AdminKeyID pgtype.UUID
}

type notificationEncoder func(notification store.Notification, subscriberExternalID string) ([]byte, error)

type topicEncoder func(topicSlug string, channels []string, batchID pgtype.UUID, notifications []store.Notification) ([]byte, error)

func newBatchID() (pgtype.UUID, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return pgtype.UUID{}, fmt.Errorf("generate batch id: %w", err)
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return pgtype.UUID{Bytes: raw, Valid: true}, nil
}

func sendProblem(err error, fallback string) error {
	if problemResponse, isProblem := err.(*problem.Problem); isProblem {
		return problemResponse
	}
	return problem.New(http.StatusInternalServerError, fallback)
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
	requestVariables := body.TemplateVariables
	if requestVariables == nil {
		requestVariables = map[string]any{}
	}
	result := validatedSend{}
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
			problem.AddFieldError(fields, "content", "only one of content, template_id, template_name may be provided")
		}
		if templateIDPresent {
			problem.AddFieldError(fields, "template_id", "only one of content, template_id, template_name may be provided")
		}
		if templateNamePresent {
			problem.AddFieldError(fields, "template_name", "only one of content, template_id, template_name may be provided")
		}
	}
	if len(body.Channels) == 0 {
		fields["channels"] = "channels is required and must be non-empty"
	} else {
		seen := map[string]bool{}
		for _, channel := range body.Channels {
			if seen[channel] {
				problem.AddFieldError(fields, "channels", fmt.Sprintf("duplicate channel '%s'", channel))
			}
			seen[channel] = true
		}
	}
	result.Priority = "normal"
	if body.Priority != nil {
		result.Priority = *body.Priority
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
			problem.AddFieldError(fields, "content", "title and body must not both be empty")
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
				problem.AddFieldError(fields, field, fmt.Sprintf("template channel '%s' does not match requested channel '%s'", resolvedTemplate.Channel, channel))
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
			problem.AddFieldError(fields, "channels", fmt.Sprintf("no configured provider for channel '%s'", channel))
		}
	}
	if len(fields) > 0 {
		return validatedSend{}, problem.NewValidation(fields)
	}
	if resolvedTemplate != nil {
		storedVariables := map[string]any{}
		if len(resolvedTemplate.Variables) > 0 {
			if err := json.Unmarshal(resolvedTemplate.Variables, &storedVariables); err != nil {
				return validatedSend{}, fmt.Errorf("decode template %q variables: %w", resolvedTemplate.Name, err)
			}
		}
		result.Variables = controlplane.MergeTemplateVariables(storedVariables, requestVariables)
	} else {
		result.Variables = requestVariables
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

func createNotificationInTx(ctx context.Context, deps RouterDeps, txQueries *store.Queries, tx pgx.Tx, projectID pgtype.UUID, subscriber store.Subscriber, body SendRequestBody, validated validatedSend, batchID pgtype.UUID, adminKeyID pgtype.UUID) (store.Notification, error) {
	var templateID pgtype.UUID
	if validated.Template != nil {
		templateID = pgtype.UUID{Bytes: validated.Template.ID.Bytes, Valid: true}
	}
	var inApp *jobs.NotificationInAppOverrides
	if body.InApp != nil {
		inApp = &jobs.NotificationInAppOverrides{
			Category:  body.InApp.Category,
			ActionURL: body.InApp.ActionURL,
			ExpiresAt: body.InApp.ExpiresAt,
		}
	}
	notification, _, err := jobs.CreateNotificationInTx(ctx, txQueries, tx, jobs.ProcessJobEnqueuerFromClient(deps.RiverClient), projectID, subscriber, jobs.CreateNotificationInput{
		Channels:          body.Channels,
		Priority:          validated.Priority,
		FallbackToSMS:     body.FallbackToSMS,
		ScheduledAt:       body.ScheduledAt,
		TemplateID:        templateID,
		TemplateVariables: validated.Variables,
		Content: jobs.NotificationContent{
			Title:       validated.Source.Title,
			Body:        validated.Source.Body,
			DataPayload: validated.Source.DataPayload,
			ImageURL:    validated.Source.ImageURL,
		},
		InApp:      inApp,
		BatchID:    batchID,
		AdminKeyID: adminKeyID,
	})
	return notification, err
}

func sendSubscriberNotification(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, actor sendActor, body SendRequestBody, encode notificationEncoder) (int, []byte, error) {
	validated, err := validateSendRequest(ctx, deps, projectID, body, true)
	if err != nil {
		return 0, nil, err
	}
	request, hasRequest := idempotencyFromContext(ctx)
	status, rawBody, problemResponse := runIdempotentCreate(ctx, deps, projectID, request, hasRequest, "failed to create notification", "failed to commit notification", func(ctx context.Context, txQueries *store.Queries, tx pgx.Tx) (int, []byte, error) {
		batchID, err := newBatchID()
		if err != nil {
			return 0, nil, err
		}
		notification, err := createNotificationInTx(ctx, deps, txQueries, tx, projectID, validated.Subscriber, body, validated, batchID, actor.AdminKeyID)
		if err != nil {
			return 0, nil, err
		}
		responseBytes, err := encode(notification, validated.Subscriber.ExternalID)
		return http.StatusAccepted, responseBytes, err
	})
	if problemResponse != nil {
		return 0, nil, problemResponse
	}
	return status, rawBody, nil
}

func sendTopicNotification(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, actor sendActor, slug string, body SendRequestBody, encode topicEncoder) (int, []byte, error) {
	topic, err := deps.Queries.GetTopicBySlug(ctx, store.GetTopicBySlugParams{ProjectID: projectID, Slug: slug})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil, problem.New(http.StatusNotFound, "topic not found")
	}
	if err != nil {
		return 0, nil, problem.New(http.StatusInternalServerError, "failed to get topic")
	}
	validated, err := validateSendRequest(ctx, deps, projectID, body, false)
	if err != nil {
		return 0, nil, err
	}
	recipients, err := deps.Queries.ListTopicRecipients(ctx, store.ListTopicRecipientsParams{ProjectID: projectID, TopicID: topic.ID})
	if err != nil {
		return 0, nil, problem.New(http.StatusInternalServerError, "failed to list topic recipients")
	}
	request, hasRequest := idempotencyFromContext(ctx)
	status, rawBody, problemResponse := runIdempotentCreate(ctx, deps, projectID, request, hasRequest, "failed to create notifications", "failed to commit notifications", func(ctx context.Context, txQueries *store.Queries, tx pgx.Tx) (int, []byte, error) {
		batchID, err := newBatchID()
		if err != nil {
			return 0, nil, err
		}
		notifications := make([]store.Notification, 0, len(recipients))
		for _, recipient := range recipients {
			notification, err := createNotificationInTx(ctx, deps, txQueries, tx, projectID, recipient, body, validated, batchID, actor.AdminKeyID)
			if err != nil {
				return 0, nil, err
			}
			notifications = append(notifications, notification)
		}
		responseBytes, err := encode(slug, body.Channels, batchID, notifications)
		return http.StatusAccepted, responseBytes, err
	})
	if problemResponse != nil {
		return 0, nil, problemResponse
	}
	return status, rawBody, nil
}

func registerNotificationHandlers(api huma.API, deps RouterDeps) {
	huma.Register(api, huma.Operation{
		OperationID:   "sendNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/notifications/send",
		Summary:       "Send a notification",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *sendInput) (*sendOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		status, rawBody, err := sendSubscriberNotification(ctx, deps, projectID, sendActor{}, input.Body, func(notification store.Notification, _ string) ([]byte, error) {
			return json.Marshal(notificationToResponse(notification))
		})
		if err != nil {
			return nil, sendProblem(err, "failed to validate send request")
		}
		var response NotificationResponse
		if err := json.Unmarshal(rawBody, &response); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &sendOutput{Status: status, Body: response}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "sendTopicNotification",
		Method:        http.MethodPost,
		Path:          "/api/v1/topics/{slug}/send",
		Summary:       "Send a notification to a topic",
		DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, input *topicSendInput) (*topicSendOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		status, rawBody, err := sendTopicNotification(ctx, deps, projectID, sendActor{}, input.Slug, input.Body, func(topicSlug string, channels []string, _ pgtype.UUID, notifications []store.Notification) ([]byte, error) {
			response := TopicsSendResponse{
				TopicSlug:       topicSlug,
				Channels:        append([]string(nil), channels...),
				NotificationIDs: make([]string, 0, len(notifications)),
				SubscriberCount: len(notifications),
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
		var replayed TopicsSendResponse
		if err := json.Unmarshal(rawBody, &replayed); err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to decode stored response")
		}
		return &topicSendOutput{Status: status, Body: replayed}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "getNotification",
		Method:      http.MethodGet,
		Path:        "/api/v1/notifications/{id}",
		Summary:     "Get a notification with deliveries",
	}, func(ctx context.Context, input *getNotificationInput) (*getNotificationOutput, error) {
		projectID, err := projectIDOrProblem(ctx)
		if err != nil {
			return nil, err
		}
		notificationID, valid := parseUUID(input.ID)
		if !valid {
			return nil, problem.New(http.StatusNotFound, "notification not found")
		}
		notification, err := deps.Queries.GetNotificationByID(ctx, store.GetNotificationByIDParams{ID: notificationID, ProjectID: projectID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, problem.New(http.StatusNotFound, "notification not found")
		}
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to get notification")
		}
		summary := DeliverySummaryResponse{}
		countRows, err := deps.Queries.DeliveryStatusCounts(ctx, store.DeliveryStatusCountsParams{NotificationID: notificationID, ProjectID: projectID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to count deliveries")
		}
		for _, row := range countRows {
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
		deliveryRows, err := deps.Queries.ListDeliveriesByNotification(ctx, store.ListDeliveriesByNotificationParams{NotificationID: notificationID, ProjectID: projectID})
		if err != nil {
			return nil, problem.New(http.StatusInternalServerError, "failed to list deliveries")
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
