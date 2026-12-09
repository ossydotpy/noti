package lifecycle

import "time"

const MaxDeliveryAttempts = 5

type NotificationStatus string

const (
	NotificationScheduled  NotificationStatus = "scheduled"
	NotificationPending    NotificationStatus = "pending"
	NotificationProcessing NotificationStatus = "processing"
	NotificationCompleted  NotificationStatus = "completed"
	NotificationFailed     NotificationStatus = "failed"
)

func (s NotificationStatus) Terminal() bool {
	return s == NotificationCompleted || s == NotificationFailed
}

func CanTransitionNotification(from NotificationStatus, to NotificationStatus) bool {
	switch from {
	case NotificationScheduled:
		return to == NotificationPending
	case NotificationPending:
		return to == NotificationProcessing
	case NotificationProcessing:
		return to == NotificationCompleted || to == NotificationFailed
	default:
		return false
	}
}

func InitialNotificationStatus(scheduledAt *time.Time, now time.Time) NotificationStatus {
	if scheduledAt != nil && scheduledAt.After(now) {
		return NotificationScheduled
	}
	return NotificationPending
}

type NotificationRollup struct {
	Status       NotificationStatus
	SuccessCount int32
	FailureCount int32
	Terminal     bool
}

func RollupNotification(current NotificationStatus, deliveries []DeliveryStatus) NotificationRollup {
	rollup := NotificationRollup{Status: current}
	if len(deliveries) == 0 {
		rollup.Status = NotificationFailed
		rollup.Terminal = true
		return rollup
	}
	allTerminal := true
	for _, delivery := range deliveries {
		switch {
		case delivery.Successful():
			rollup.SuccessCount++
		case delivery == DeliveryFailed:
			rollup.FailureCount++
		default:
			allTerminal = false
		}
	}
	if allTerminal {
		rollup.Terminal = true
		if rollup.SuccessCount >= 1 {
			rollup.Status = NotificationCompleted
		} else {
			rollup.Status = NotificationFailed
		}
	}
	return rollup
}

type DeliveryStatus string

const (
	DeliveryPending   DeliveryStatus = "pending"
	DeliverySent      DeliveryStatus = "sent"
	DeliveryDelivered DeliveryStatus = "delivered"
	DeliveryFailed    DeliveryStatus = "failed"
)

func (s DeliveryStatus) Successful() bool {
	return s == DeliverySent || s == DeliveryDelivered
}

func (s DeliveryStatus) Terminal() bool {
	return s.Successful() || s == DeliveryFailed
}

func (s DeliveryStatus) Executable() bool {
	return s == DeliveryPending
}

type DeliveryAction string

const (
	DeliveryActionSent     DeliveryAction = "sent"
	DeliveryActionRetry    DeliveryAction = "retry"
	DeliveryActionTerminal DeliveryAction = "terminal"
)

func DeliveryActionFor(status DeliveryStatus, retryable bool, retryCount int32, maxAttempts int32) DeliveryAction {
	if status.Successful() {
		return DeliveryActionSent
	}
	if retryable && retryCount+1 < maxAttempts {
		return DeliveryActionRetry
	}
	return DeliveryActionTerminal
}

type BroadcastStatus string

const (
	BroadcastPending    BroadcastStatus = "pending"
	BroadcastFanningOut BroadcastStatus = "fanning_out"
	BroadcastCompleted  BroadcastStatus = "completed"
	BroadcastFailed     BroadcastStatus = "failed"
	BroadcastCancelled  BroadcastStatus = "cancelled"
)

func (s BroadcastStatus) Terminal() bool {
	return s == BroadcastCompleted || s == BroadcastFailed || s == BroadcastCancelled
}

func FanOutComplete(batchLen int, batchSize int) bool {
	return batchLen < batchSize
}

type IdempotencyClaimState string

const (
	IdempotencyAbsent     IdempotencyClaimState = "absent"
	IdempotencyExpired    IdempotencyClaimState = "expired"
	IdempotencyConflict   IdempotencyClaimState = "conflict"
	IdempotencyInProgress IdempotencyClaimState = "in_progress"
	IdempotencyCompleted  IdempotencyClaimState = "completed"
)

func IdempotencyClaimStateFor(exists bool, storedHash string, requestHash string, responseStatusValid bool, expiresAt *time.Time, now time.Time) IdempotencyClaimState {
	if !exists {
		return IdempotencyAbsent
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return IdempotencyExpired
	}
	if storedHash != requestHash {
		return IdempotencyConflict
	}
	if !responseStatusValid {
		return IdempotencyInProgress
	}
	return IdempotencyCompleted
}

type APIKeyState string

const (
	APIKeyLive    APIKeyState = "live"
	APIKeyRevoked APIKeyState = "revoked"
	APIKeyExpired APIKeyState = "expired"
)

func APIKeyStateFor(revokedAt *time.Time, expiresAt *time.Time, now time.Time) APIKeyState {
	if revokedAt != nil {
		return APIKeyRevoked
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return APIKeyExpired
	}
	return APIKeyLive
}

type RefreshTokenState string

const (
	RefreshTokenActive  RefreshTokenState = "active"
	RefreshTokenRevoked RefreshTokenState = "revoked"
	RefreshTokenExpired RefreshTokenState = "expired"
)

func RefreshTokenStateFor(revokedAt *time.Time, expiresAt *time.Time, now time.Time) RefreshTokenState {
	if revokedAt != nil {
		return RefreshTokenRevoked
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return RefreshTokenExpired
	}
	return RefreshTokenActive
}

func SubscriberAccessAllowed(isActive bool, archivedAt *time.Time) bool {
	return isActive && archivedAt == nil
}

type InAppState string

const (
	InAppUnread   InAppState = "unread"
	InAppRead     InAppState = "read"
	InAppExpired  InAppState = "expired"
	InAppArchived InAppState = "archived"
)

func InAppStateAt(seenAt *time.Time, readAt *time.Time, archivedAt *time.Time, expiresAt *time.Time, now time.Time) InAppState {
	if archivedAt != nil {
		return InAppArchived
	}
	if expiresAt != nil && !expiresAt.After(now) {
		return InAppExpired
	}
	if readAt != nil {
		return InAppRead
	}
	return InAppUnread
}
