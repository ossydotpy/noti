// notification scheduled in the future is created pending and processed early
// notification scheduled in the past is created scheduled and never dispatched
// a duplicate process job reprocesses a notification that already left pending
// a terminal notification transitions back to processing
// a notification with zero deliveries stays processing forever
// a notification with a pending delivery is marked completed or failed early
// a notification whose deliveries all failed is marked completed
// a notification with one success and some failures is marked failed
// rollup counts diverge from the delivery statuses they were derived from
// a non-pending delivery is executed against its provider again
// a retryable delivery failure at the attempt limit stays pending forever
// a retryable delivery failure before the attempt limit is marked failed
// a provider success is recorded as a delivery failure or the reverse
// a terminal broadcast fans out again and duplicates notifications
// a broadcast is marked completed after a full batch instead of the final short batch
// a broadcast is never marked completed when the audience size is an exact multiple of the batch size
// a non-terminal broadcast is reported terminal
// an archived in-app notification is reported live
// an expired in-app notification is reported live
// a read in-app notification is reported unread
// an unseen in-app notification is reported read
// an idempotency key reused with a different request hash is replayed instead of rejected
// an idempotency key reused with the same request hash executes again instead of replaying
// an expired idempotency claim blocks reuse of its key
// an in-progress idempotency claim is treated as completed
// a completed idempotency claim with a mismatched hash is treated as in progress
// an expired api key is reported live
// a revoked api key is reported live
// a revoked and expired api key is reported expired
// an expired refresh token is reported active
// a revoked refresh token is reported active
// an inactive subscriber's access token verifies
// an archived subscriber's access token verifies
// an active subscriber is denied access
package lifecycle

import (
	"testing"
	"time"
)

func TestInitialNotificationStatus(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	cases := []struct {
		name        string
		scheduledAt *time.Time
		want        NotificationStatus
	}{
		{"future is scheduled", &future, NotificationScheduled},
		{"past is pending", &past, NotificationPending},
		{"now is pending", &now, NotificationPending},
		{"unset is pending", nil, NotificationPending},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := InitialNotificationStatus(tc.scheduledAt, now); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCanTransitionNotification(t *testing.T) {
	allowed := [][2]NotificationStatus{
		{NotificationScheduled, NotificationPending},
		{NotificationPending, NotificationProcessing},
		{NotificationProcessing, NotificationCompleted},
		{NotificationProcessing, NotificationFailed},
	}
	for _, pair := range allowed {
		if !CanTransitionNotification(pair[0], pair[1]) {
			t.Fatalf("transition %q -> %q should be allowed", pair[0], pair[1])
		}
	}
	denied := [][2]NotificationStatus{
		{NotificationProcessing, NotificationPending},
		{NotificationProcessing, NotificationProcessing},
		{NotificationCompleted, NotificationProcessing},
		{NotificationFailed, NotificationPending},
		{NotificationPending, NotificationCompleted},
		{NotificationScheduled, NotificationProcessing},
	}
	for _, pair := range denied {
		if CanTransitionNotification(pair[0], pair[1]) {
			t.Fatalf("transition %q -> %q should be denied", pair[0], pair[1])
		}
	}
	if !NotificationCompleted.Terminal() || !NotificationFailed.Terminal() {
		t.Fatal("completed and failed must be terminal")
	}
	if NotificationPending.Terminal() || NotificationProcessing.Terminal() || NotificationScheduled.Terminal() {
		t.Fatal("non-terminal statuses reported terminal")
	}
}

func TestRollupNotification(t *testing.T) {
	cases := []struct {
		name       string
		deliveries []DeliveryStatus
		want       NotificationRollup
	}{
		{"zero deliveries fails", nil, NotificationRollup{Status: NotificationFailed, Terminal: true}},
		{"pending delivery stays processing", []DeliveryStatus{DeliveryPending, DeliverySent}, NotificationRollup{Status: NotificationProcessing, SuccessCount: 1}},
		{"one success among failures completes", []DeliveryStatus{DeliverySent, DeliveryFailed, DeliveryDelivered}, NotificationRollup{Status: NotificationCompleted, SuccessCount: 2, FailureCount: 1, Terminal: true}},
		{"all failed fails", []DeliveryStatus{DeliveryFailed, DeliveryFailed}, NotificationRollup{Status: NotificationFailed, FailureCount: 2, Terminal: true}},
		{"all delivered completes", []DeliveryStatus{DeliveryDelivered}, NotificationRollup{Status: NotificationCompleted, SuccessCount: 1, Terminal: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RollupNotification(NotificationProcessing, tc.deliveries)
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDeliveryTransitionsAndActions(t *testing.T) {
	if !DeliveryPending.Executable() {
		t.Fatal("pending delivery must be executable")
	}
	for _, status := range []DeliveryStatus{DeliverySent, DeliveryDelivered, DeliveryFailed} {
		if status.Executable() {
			t.Fatalf("terminal delivery %q must not be executable", status)
		}
		if !status.Terminal() {
			t.Fatalf("delivery %q must be terminal", status)
		}
	}
	cases := []struct {
		name       string
		status     DeliveryStatus
		retryable  bool
		retryCount int32
		want       DeliveryAction
	}{
		{"sent outcome", DeliverySent, false, 0, DeliveryActionSent},
		{"delivered outcome", DeliveryDelivered, true, 4, DeliveryActionSent},
		{"retryable failure before limit retries", DeliveryFailed, true, 0, DeliveryActionRetry},
		{"retryable failure before limit retries late", DeliveryFailed, true, 3, DeliveryActionRetry},
		{"retryable failure at limit is terminal", DeliveryFailed, true, 4, DeliveryActionTerminal},
		{"non-retryable failure is terminal", DeliveryFailed, false, 0, DeliveryActionTerminal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeliveryActionFor(tc.status, tc.retryable, tc.retryCount, MaxDeliveryAttempts); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBroadcastTransitions(t *testing.T) {
	for _, status := range []BroadcastStatus{BroadcastCompleted, BroadcastFailed, BroadcastCancelled} {
		if !status.Terminal() {
			t.Fatalf("broadcast %q must be terminal", status)
		}
	}
	for _, status := range []BroadcastStatus{BroadcastPending, BroadcastFanningOut} {
		if status.Terminal() {
			t.Fatalf("broadcast %q must not be terminal", status)
		}
	}
	if FanOutComplete(500, 500) {
		t.Fatal("a full batch must not complete fan-out")
	}
	if !FanOutComplete(0, 500) || !FanOutComplete(499, 500) {
		t.Fatal("a short or empty batch must complete fan-out")
	}
}

func TestInAppStateAt(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	cases := []struct {
		name       string
		seenAt     *time.Time
		readAt     *time.Time
		archivedAt *time.Time
		expiresAt  *time.Time
		want       InAppState
	}{
		{"unseen is unread", nil, nil, nil, nil, InAppUnread},
		{"seen without read is unread", &past, nil, nil, nil, InAppUnread},
		{"read is read", &past, &past, nil, nil, InAppRead},
		{"expired unread is expired", nil, nil, nil, &past, InAppExpired},
		{"expired read is expired", &past, &past, nil, &past, InAppExpired},
		{"archived beats expired and read", &past, &past, &past, &past, InAppArchived},
		{"future expiry is not expired", nil, nil, nil, &future, InAppUnread},
		{"expiry exactly now is expired", nil, nil, nil, &now, InAppExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := InAppStateAt(tc.seenAt, tc.readAt, tc.archivedAt, tc.expiresAt, now); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIdempotencyClaimStateFor(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	cases := []struct {
		name                string
		exists              bool
		storedHash          string
		requestHash         string
		responseStatusValid bool
		expiresAt           *time.Time
		want                IdempotencyClaimState
	}{
		{"absent claim", false, "", "", false, nil, IdempotencyAbsent},
		{"absent claim ignores expiry", false, "a", "b", true, &past, IdempotencyAbsent},
		{"matching completed claim", true, "h", "h", true, &future, IdempotencyCompleted},
		{"matching in-progress claim", true, "h", "h", false, &future, IdempotencyInProgress},
		{"mismatched hash is conflict", true, "a", "b", true, &future, IdempotencyConflict},
		{"mismatched hash beats in-progress", true, "a", "b", false, &future, IdempotencyConflict},
		{"expired claim", true, "h", "h", true, &past, IdempotencyExpired},
		{"expired claim beats mismatch", true, "a", "b", true, &past, IdempotencyExpired},
		{"expiry exactly now is expired", true, "h", "h", true, &now, IdempotencyExpired},
		{"unset expiry never expires", true, "h", "h", true, nil, IdempotencyCompleted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := IdempotencyClaimStateFor(tc.exists, tc.storedHash, tc.requestHash, tc.responseStatusValid, tc.expiresAt, now)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAPIKeyStateFor(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	cases := []struct {
		name      string
		revokedAt *time.Time
		expiresAt *time.Time
		want      APIKeyState
	}{
		{"no expiry is live", nil, nil, APIKeyLive},
		{"future expiry is live", nil, &future, APIKeyLive},
		{"past expiry is expired", nil, &past, APIKeyExpired},
		{"expiry exactly now is expired", nil, &now, APIKeyExpired},
		{"revoked is revoked", &past, nil, APIKeyRevoked},
		{"revoked beats expired", &past, &past, APIKeyRevoked},
		{"revoked beats future expiry", &past, &future, APIKeyRevoked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := APIKeyStateFor(tc.revokedAt, tc.expiresAt, now); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRefreshTokenStateFor(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	cases := []struct {
		name      string
		revokedAt *time.Time
		expiresAt *time.Time
		want      RefreshTokenState
	}{
		{"future expiry is active", nil, &future, RefreshTokenActive},
		{"past expiry is expired", nil, &past, RefreshTokenExpired},
		{"expiry exactly now is expired", nil, &now, RefreshTokenExpired},
		{"revoked is revoked", &past, &future, RefreshTokenRevoked},
		{"revoked beats expired", &past, &past, RefreshTokenRevoked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RefreshTokenStateFor(tc.revokedAt, tc.expiresAt, now); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSubscriberAccessAllowed(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name       string
		isActive   bool
		archivedAt *time.Time
		want       bool
	}{
		{"active and unarchived is allowed", true, nil, true},
		{"inactive is denied", false, nil, false},
		{"archived is denied", true, &now, false},
		{"inactive and archived is denied", false, &now, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SubscriberAccessAllowed(tc.isActive, tc.archivedAt); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
