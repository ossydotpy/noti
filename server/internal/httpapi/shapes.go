package httpapi

import (
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/store"
)

type SubscriberResponse struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"project_id"`
	ExternalID  string     `json:"external_id"`
	FirstName   *string    `json:"first_name"`
	LastName    *string    `json:"last_name"`
	Email       *string    `json:"email"`
	PhoneNumber *string    `json:"phone_number"`
	Timezone    string     `json:"timezone"`
	Locale      string     `json:"locale"`
	Data        any        `json:"data"`
	IsActive    bool       `json:"is_active"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type SubscriberDetailResponse struct {
	SubscriberResponse
	Devices []DeviceResponse `json:"devices"`
}

type DeviceResponse struct {
	ID           string     `json:"id"`
	ProjectID    string     `json:"project_id"`
	SubscriberID string     `json:"subscriber_id"`
	PushToken    string     `json:"push_token"`
	Platform     string     `json:"platform"`
	FailureCount int32      `json:"failure_count"`
	IsActive     bool       `json:"is_active"`
	ArchivedAt   *time.Time `json:"archived_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type NotificationResponse struct {
	ID            string         `json:"id"`
	ProjectID     string         `json:"project_id"`
	SubscriberID  string         `json:"subscriber_id"`
	Channels      []string       `json:"channels"`
	Priority      string         `json:"priority"`
	Status        string         `json:"status"`
	FallbackToSMS bool           `json:"fallback_to_sms"`
	Title         *string        `json:"title"`
	Body          *string        `json:"body"`
	DataPayload   map[string]any `json:"data_payload"`
	ImageURL      *string        `json:"image_url"`
	TemplateID    *string        `json:"template_id"`
	ScheduledAt   *time.Time     `json:"scheduled_at"`
	CompletedAt   *time.Time     `json:"completed_at"`
	DeliveryCount int32          `json:"delivery_count"`
	SuccessCount  int32          `json:"success_count"`
	FailureCount  int32          `json:"failure_count"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type BroadcastResponse struct {
	ID                   string     `json:"id"`
	ProjectID            string     `json:"project_id"`
	AudienceType         string     `json:"audience_type"`
	Channels             []string   `json:"channels"`
	Priority             string     `json:"priority"`
	Status               string     `json:"status"`
	SubscriberCount      int32      `json:"subscriber_count"`
	NotificationsCreated int32      `json:"notifications_created"`
	ScheduledAt          *time.Time `json:"scheduled_at"`
	CompletedAt          *time.Time `json:"completed_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type DeliverySummaryResponse struct {
	Total     int `json:"total"`
	Pending   int `json:"pending"`
	Sent      int `json:"sent"`
	Delivered int `json:"delivered"`
	Failed    int `json:"failed"`
}

type DeliveryResponse struct {
	ID             string     `json:"id"`
	ProjectID      string     `json:"project_id"`
	NotificationID string     `json:"notification_id"`
	SubscriberID   string     `json:"subscriber_id"`
	DeviceID       *string    `json:"device_id"`
	Channel        string     `json:"channel"`
	TargetAddress  *string    `json:"target_address"`
	Status         string     `json:"status"`
	ProviderID     *string    `json:"provider_id"`
	ProviderMsgID  *string    `json:"provider_msg_id"`
	ErrorCode      *string    `json:"error_code"`
	ErrorMessage   *string    `json:"error_message"`
	RetryCount     int32      `json:"retry_count"`
	SentAt         *time.Time `json:"sent_at"`
	DeliveredAt    *time.Time `json:"delivered_at"`
	FailedAt       *time.Time `json:"failed_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type NotificationDetailResponse struct {
	NotificationResponse
	DeliverySummary DeliverySummaryResponse `json:"delivery_summary"`
	Deliveries      []DeliveryResponse      `json:"deliveries"`
}

func textToPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func timestamptzToPtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	result := value.Time
	return &result
}

func uuidToPtr(value pgtype.UUID) *string {
	if !value.Valid {
		return nil
	}
	result := value.String()
	return &result
}

func parseUUID(value string) (pgtype.UUID, bool) {
	var parsed pgtype.UUID
	if err := parsed.Scan(value); err != nil {
		return pgtype.UUID{}, false
	}
	return parsed, true
}

func decodeJSONValue(raw []byte) any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return map[string]any{}
	}
	if decoded == nil {
		return map[string]any{}
	}
	return decoded
}

func decodeChannels(raw []byte) []string {
	channels := []string{}
	if len(raw) == 0 {
		return channels
	}
	if err := json.Unmarshal(raw, &channels); err != nil {
		return []string{}
	}
	if channels == nil {
		return []string{}
	}
	return channels
}

func decodeStringMap(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return map[string]any{}
	}
	return decoded
}

func subscriberToResponse(subscriber store.Subscriber) SubscriberResponse {
	return SubscriberResponse{
		ID:          subscriber.ID.String(),
		ProjectID:   subscriber.ProjectID.String(),
		ExternalID:  subscriber.ExternalID,
		FirstName:   textToPtr(subscriber.FirstName),
		LastName:    textToPtr(subscriber.LastName),
		Email:       textToPtr(subscriber.Email),
		PhoneNumber: textToPtr(subscriber.PhoneNumber),
		Timezone:    subscriber.Timezone,
		Locale:      subscriber.Locale,
		Data:        decodeJSONValue(subscriber.Data),
		IsActive:    subscriber.IsActive,
		ArchivedAt:  timestamptzToPtr(subscriber.ArchivedAt),
		CreatedAt:   subscriber.CreatedAt.Time,
		UpdatedAt:   subscriber.UpdatedAt.Time,
	}
}

func upsertedSubscriberRowToSubscriber(row store.UpsertSubscriberRow) store.Subscriber {
	return store.Subscriber{
		ID:              row.ID,
		ProjectID:       row.ProjectID,
		ExternalID:      row.ExternalID,
		Email:           row.Email,
		EmailVerifiedAt: row.EmailVerifiedAt,
		FirstName:       row.FirstName,
		LastName:        row.LastName,
		PhoneNumber:     row.PhoneNumber,
		PhoneVerifiedAt: row.PhoneVerifiedAt,
		Timezone:        row.Timezone,
		Locale:          row.Locale,
		Data:            row.Data,
		IsActive:        row.IsActive,
		ArchivedAt:      row.ArchivedAt,
		CreatedAt:       row.CreatedAt,
		UpdatedAt:       row.UpdatedAt,
	}
}

func deviceToResponse(device store.Device) DeviceResponse {
	return DeviceResponse{
		ID:           device.ID.String(),
		ProjectID:    device.ProjectID.String(),
		SubscriberID: device.SubscriberID.String(),
		PushToken:    device.PushToken,
		Platform:     device.Platform,
		FailureCount: device.FailureCount,
		IsActive:     device.IsActive,
		ArchivedAt:   timestamptzToPtr(device.ArchivedAt),
		CreatedAt:    device.CreatedAt.Time,
		UpdatedAt:    device.UpdatedAt.Time,
	}
}

func upsertedDeviceRowToDevice(row store.UpsertDeviceRow) store.Device {
	return store.Device{
		ID:           row.ID,
		ProjectID:    row.ProjectID,
		SubscriberID: row.SubscriberID,
		PushToken:    row.PushToken,
		Platform:     row.Platform,
		FailureCount: row.FailureCount,
		IsActive:     row.IsActive,
		ArchivedAt:   row.ArchivedAt,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}

func notificationToResponse(notification store.Notification) NotificationResponse {
	return NotificationResponse{
		ID:            notification.ID.String(),
		ProjectID:     notification.ProjectID.String(),
		SubscriberID:  notification.SubscriberID.String(),
		Channels:      decodeChannels(notification.Channels),
		Priority:      notification.Priority,
		Status:        notification.Status,
		FallbackToSMS: notification.FallbackToSms,
		Title:         textToPtr(notification.Title),
		Body:          textToPtr(notification.Body),
		DataPayload:   decodeStringMap(notification.DataPayload),
		ImageURL:      textToPtr(notification.ImageUrl),
		TemplateID:    uuidToPtr(notification.TemplateID),
		ScheduledAt:   timestamptzToPtr(notification.ScheduledAt),
		CompletedAt:   timestamptzToPtr(notification.CompletedAt),
		DeliveryCount: notification.DeliveryCount,
		SuccessCount:  notification.SuccessCount,
		FailureCount:  notification.FailureCount,
		CreatedAt:     notification.CreatedAt.Time,
		UpdatedAt:     notification.UpdatedAt.Time,
	}
}

func broadcastToResponse(broadcast store.Broadcast) BroadcastResponse {
	return BroadcastResponse{
		ID:                   broadcast.ID.String(),
		ProjectID:            broadcast.ProjectID.String(),
		AudienceType:         broadcast.AudienceType,
		Channels:             decodeChannels(broadcast.Channels),
		Priority:             broadcast.Priority,
		Status:               broadcast.Status,
		SubscriberCount:      broadcast.ExpectedCount,
		NotificationsCreated: broadcast.CreatedCount,
		ScheduledAt:          timestamptzToPtr(broadcast.ScheduledAt),
		CompletedAt:          timestamptzToPtr(broadcast.CompletedAt),
		CreatedAt:            broadcast.CreatedAt.Time,
		UpdatedAt:            broadcast.UpdatedAt.Time,
	}
}

func deliveryToResponse(delivery store.Delivery) DeliveryResponse {
	return DeliveryResponse{
		ID:             delivery.ID.String(),
		ProjectID:      delivery.ProjectID.String(),
		NotificationID: delivery.NotificationID.String(),
		SubscriberID:   delivery.SubscriberID.String(),
		DeviceID:       uuidToPtr(delivery.DeviceID),
		Channel:        delivery.Channel,
		TargetAddress:  textToPtr(delivery.TargetAddress),
		Status:         delivery.Status,
		ProviderID:     uuidToPtr(delivery.ProviderID),
		ProviderMsgID:  textToPtr(delivery.ProviderMsgID),
		ErrorCode:      textToPtr(delivery.ErrorCode),
		ErrorMessage:   textToPtr(delivery.ErrorMessage),
		RetryCount:     delivery.RetryCount,
		SentAt:         timestamptzToPtr(delivery.SentAt),
		DeliveredAt:    timestamptzToPtr(delivery.DeliveredAt),
		FailedAt:       timestamptzToPtr(delivery.FailedAt),
		CreatedAt:      delivery.CreatedAt.Time,
		UpdatedAt:      delivery.UpdatedAt.Time,
	}
}
