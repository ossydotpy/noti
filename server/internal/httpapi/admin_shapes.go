package httpapi

import (
	"time"

	"github.com/ossydotpy/noti/server/internal/controlplane"
	"github.com/ossydotpy/noti/server/internal/store"
)

type SessionResponse struct {
	Name      string    `json:"name"`
	Prefix    string    `json:"prefix"`
	Scope     string    `json:"scope" enum:"read,send,full"`
	ExpiresAt time.Time `json:"expires_at"`
	CSRFToken string    `json:"csrf_token"`
}

type WhoamiResponse struct {
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	Scope     string     `json:"scope" enum:"read,send,full"`
	ExpiresAt *time.Time `json:"expires_at"`
	CSRFToken *string    `json:"csrf_token,omitempty"`
}

type ProjectResponse struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ProviderResponse struct {
	ID            string            `json:"id"`
	ProjectID     string            `json:"project_id"`
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	Channel       string            `json:"channel"`
	Priority      int32             `json:"priority"`
	IsActive      bool              `json:"is_active"`
	Config        any               `json:"config"`
	SecretEnvRefs map[string]string `json:"secret_env_refs"`
	SecretStatus  map[string]string `json:"secret_status"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

type TemplateResponse struct {
	ID          string         `json:"id"`
	ProjectID   string         `json:"project_id"`
	Name        string         `json:"name"`
	Channel     string         `json:"channel"`
	Description *string        `json:"description"`
	Content     map[string]any `json:"content"`
	Variables   map[string]any `json:"variables" doc:"Default values used when a send omits a key in template_variables."`
	Version     int32          `json:"version"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type TopicResponse struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ProjectAPIKeyResponse struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}

type CreateProjectAPIKeyResponse struct {
	ProjectAPIKeyResponse
	APIKey string `json:"api_key"`
}

type AdminNotificationResponse struct {
	NotificationResponse
	SubscriberExternalID string  `json:"subscriber_external_id"`
	BatchID              string  `json:"batch_id"`
	AdminKeyName         *string `json:"admin_key_name"`
}

type AdminNotificationDetailResponse struct {
	AdminNotificationResponse
	DeliverySummary DeliverySummaryResponse `json:"delivery_summary"`
	Deliveries      []DeliveryResponse      `json:"deliveries"`
}

type AdminTopicsSendResponse struct {
	TopicSlug       string   `json:"topic_slug"`
	Channels        []string `json:"channels" enum:"push,sms,in_app"`
	SubscriberCount int      `json:"subscriber_count"`
	NotificationIDs []string `json:"notification_ids"`
	BatchID         string   `json:"batch_id"`
}

type AdminBroadcastResponse struct {
	BroadcastResponse
	AdminKeyName *string `json:"admin_key_name"`
}

type NotificationBatchResponse struct {
	BatchID         string                  `json:"batch_id"`
	FirstCreatedAt  time.Time               `json:"first_created_at"`
	LastCreatedAt   time.Time               `json:"last_created_at"`
	Total           int                     `json:"total"`
	StatusCounts    map[string]int          `json:"status_counts"`
	DeliverySummary DeliverySummaryResponse `json:"delivery_summary"`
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

type ProviderTestSendResponse struct {
	Status       string `json:"status"`
	ExternalID   string `json:"external_id"`
	ErrorCode    string `json:"error_code"`
	ErrorMessage string `json:"error_message"`
}

type InstanceHealthResponse struct {
	Status controlplane.StatusReport `json:"status"`
	Doctor controlplane.DoctorReport `json:"doctor"`
}

type ProviderTypesResponse struct {
	Data []controlplane.ProviderTypeCatalogEntry `json:"data"`
}

func projectToResponse(project store.Project) ProjectResponse {
	return ProjectResponse{
		ID:        project.ID.String(),
		Slug:      project.Slug,
		Name:      project.Name,
		CreatedAt: project.CreatedAt.Time,
		UpdatedAt: project.UpdatedAt.Time,
	}
}

func providerToResponse(row store.Provider) ProviderResponse {
	refs, err := controlplane.ParseSecretRefs(row.SecretEnvRefs)
	if err != nil {
		refs = map[string]string{}
	}
	return ProviderResponse{
		ID:            row.ID.String(),
		ProjectID:     row.ProjectID.String(),
		Type:          row.ProviderType,
		Name:          row.Name,
		Channel:       row.Channel,
		Priority:      row.Priority,
		IsActive:      row.IsActive,
		Config:        decodeJSONValue(row.Config),
		SecretEnvRefs: refs,
		SecretStatus:  controlplane.SecretStatuses(refs),
		CreatedAt:     row.CreatedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
	}
}

func templateToResponse(row store.Template) TemplateResponse {
	content := decodeStringMap(row.Content)
	variables := decodeStringMap(row.Variables)
	return TemplateResponse{
		ID:          row.ID.String(),
		ProjectID:   row.ProjectID.String(),
		Name:        row.Name,
		Channel:     row.Channel,
		Description: textToPtr(row.Description),
		Content:     content,
		Variables:   variables,
		Version:     row.Version,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}
}

func topicToResponse(row store.Topic) TopicResponse {
	return TopicResponse{
		ID:          row.ID.String(),
		ProjectID:   row.ProjectID.String(),
		Slug:        row.Slug,
		Name:        row.Name,
		Description: textToPtr(row.Description),
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}
}

func projectAPIKeyToResponse(row store.ApiKey) ProjectAPIKeyResponse {
	return ProjectAPIKeyResponse{
		ID:         row.ID.String(),
		Name:       row.Name,
		KeyPrefix:  row.KeyPrefix,
		CreatedAt:  row.CreatedAt.Time,
		ExpiresAt:  timestamptzToPtr(row.ExpiresAt),
		RevokedAt:  timestamptzToPtr(row.RevokedAt),
		LastUsedAt: timestamptzToPtr(row.LastUsedAt),
	}
}
