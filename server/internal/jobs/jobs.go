package jobs

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/providers"
	"github.com/ossydotpy/noti/server/internal/store"
)

const maxDeliveryAttempts = lifecycle.MaxDeliveryAttempts

type ProcessNotificationJobArgs struct {
	NotificationID string `json:"notification_id"`
	ProjectID      string `json:"project_id"`
}

func (args ProcessNotificationJobArgs) Kind() string {
	return "process_notification"
}

type ExecuteDeliveryJobArgs struct {
	DeliveryID string `json:"delivery_id"`
	ProjectID  string `json:"project_id"`
}

func (args ExecuteDeliveryJobArgs) Kind() string {
	return "execute_delivery"
}

type BroadcastFanOutJobArgs struct {
	BroadcastID string `json:"broadcast_id"`
	ProjectID   string `json:"project_id"`
}

func (args BroadcastFanOutJobArgs) Kind() string {
	return "broadcast_fan_out"
}

type BroadcastReaperJobArgs struct{}

func (args BroadcastReaperJobArgs) Kind() string {
	return "broadcast_reap"
}

type DispatchScheduledJobArgs struct{}

func (args DispatchScheduledJobArgs) Kind() string {
	return "dispatch_scheduled"
}

type ArchiveExpiredInAppJobArgs struct{}

func (args ArchiveExpiredInAppJobArgs) Kind() string {
	return "archive_expired_in_app"
}

type CleanupIdempotencyJobArgs struct{}

func (args CleanupIdempotencyJobArgs) Kind() string {
	return "cleanup_idempotency"
}

type WorkerDeps struct {
	Pool        *pgxpool.Pool
	Queries     *store.Queries
	Registry    *providers.Registry
	ArchiveDays int
	Logger      *slog.Logger
}

func (deps WorkerDeps) logger() *slog.Logger {
	if deps.Logger != nil {
		return deps.Logger
	}
	return slog.Default()
}

func NewWorkers(deps WorkerDeps) *river.Workers {
	workers := river.NewWorkers()
	river.AddWorker(workers, &BroadcastFanOutWorker{deps: deps})
	river.AddWorker(workers, &BroadcastReaperWorker{deps: deps})
	river.AddWorker(workers, &ProcessNotificationWorker{deps: deps})
	river.AddWorker(workers, &ExecuteDeliveryWorker{deps: deps})
	river.AddWorker(workers, &DispatchScheduledWorker{deps: deps})
	river.AddWorker(workers, &ArchiveExpiredInAppWorker{deps: deps})
	river.AddWorker(workers, &CleanupIdempotencyWorker{deps: deps})
	return workers
}

type BroadcastReaperWorker struct {
	river.WorkerDefaults[BroadcastReaperJobArgs]
	deps WorkerDeps
}

type BroadcastFanOutWorker struct {
	river.WorkerDefaults[BroadcastFanOutJobArgs]
	deps WorkerDeps
}

type ProcessNotificationWorker struct {
	river.WorkerDefaults[ProcessNotificationJobArgs]
	deps WorkerDeps
}

type ExecuteDeliveryWorker struct {
	river.WorkerDefaults[ExecuteDeliveryJobArgs]
	deps WorkerDeps
}

type DispatchScheduledWorker struct {
	river.WorkerDefaults[DispatchScheduledJobArgs]
	deps WorkerDeps
}

type ArchiveExpiredInAppWorker struct {
	river.WorkerDefaults[ArchiveExpiredInAppJobArgs]
	deps WorkerDeps
}

type CleanupIdempotencyWorker struct {
	river.WorkerDefaults[CleanupIdempotencyJobArgs]
	deps WorkerDeps
}
