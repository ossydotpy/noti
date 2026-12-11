package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/problem"
	"github.com/ossydotpy/noti/server/internal/store"
)

type adminSendPreviewInput struct {
	Slug string `path:"slug"`
	Body AdminSendPreviewBody
}

type adminSendPreviewOutput struct {
	Body AdminSendPreviewResponse
}

type AdminSendAudience struct {
	Type                 string  `json:"type" enum:"subscriber,topic,all"`
	SubscriberExternalID *string `json:"subscriber_external_id,omitempty"`
	TopicSlug            *string `json:"topic_slug,omitempty"`
}

type AdminSendPreviewBody struct {
	Audience AdminSendAudience `json:"audience"`
	Channels []string          `json:"channels" enum:"push,sms,in_app"`
}

type AdminChannelReadiness struct {
	Channel        string `json:"channel" enum:"push,sms,in_app"`
	Configured     bool   `json:"configured"`
	RecipientCount int    `json:"recipient_count"`
}

type AdminSubscriberReachability struct {
	Exists        bool `json:"exists"`
	HasPushDevice bool `json:"has_push_device"`
	HasPhone      bool `json:"has_phone"`
}

type AdminSendPreviewResponse struct {
	AudienceCount int                          `json:"audience_count"`
	Channels      []AdminChannelReadiness      `json:"channels"`
	Subscriber    *AdminSubscriberReachability `json:"subscriber,omitempty"`
}

func registerAdminPreviewHandlers(sendAPI huma.API, deps RouterDeps) {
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

func channelFlagsFor(channel string) (hasPush bool, hasSMS bool, hasInApp bool) {
	return channel == "push", channel == "sms", channel == "in_app"
}
