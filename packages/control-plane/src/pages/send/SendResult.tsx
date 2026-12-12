import { Link } from "react-router-dom";
import type { AdminBroadcast, AdminNotificationDetail, NotificationBatch } from "../../api/client";
import { Badge, Button, Card, MutedText, PanelTitle } from "../../components/ui";
import { isTerminalBroadcast, isTerminalNotification, type SendResult } from "./types";

export function SendResultPanel({
  slug,
  result,
  notification,
  batch,
  broadcast,
  broadcastBatch,
  onSendAnother,
}: {
  slug: string;
  result: SendResult;
  notification: AdminNotificationDetail | undefined;
  batch: NotificationBatch | undefined;
  broadcast: AdminBroadcast | undefined;
  broadcastBatch: NotificationBatch | undefined;
  onSendAnother: () => void;
}) {
  let created = 0;
  let queued = 0;
  let delivered = 0;
  let failed = 0;
  let batchID: string | null = null;
  let headline = "";
  let detail = "";
  let fanOutTerminal = false;

  if (result.kind === "subscriber") {
    const current = notification;
    headline = `Message sent to ${result.notification.subscriber_external_id}`;
    detail = current ? `Status: ${current.status}` : "The message is queued.";
    created = 1;
    queued = current && (current.status === "pending" || current.status === "processing" || current.status === "scheduled") ? 1 : 0;
    delivered = current?.status === "completed" ? 1 : 0;
    failed = current?.status === "failed" ? 1 : 0;
    batchID = result.notification.batch_id;
  } else if (result.kind === "topic") {
    headline = `Message sent to topic ${result.result.topic_slug}`;
    if (result.result.subscriber_count === 0) {
      detail = "No one follows this topic, so no message was created.";
      created = 0;
    } else if (batch) {
      created = batch.total;
      queued = (batch.status_counts["scheduled"] ?? 0) + (batch.status_counts["pending"] ?? 0) + (batch.status_counts["processing"] ?? 0);
      delivered = batch.status_counts["completed"] ?? 0;
      failed = batch.status_counts["failed"] ?? 0;
      detail = queued === 0 ? "Delivery has finished." : "Deliveries are in progress.";
      batchID = result.result.batch_id;
    } else {
      created = result.result.subscriber_count;
      queued = created;
      detail = "The messages are queued.";
      batchID = result.result.batch_id;
    }
  } else {
    const current = broadcast ?? result.broadcast;
    headline = "Message sent to everyone";
    batchID = current.id;
    fanOutTerminal = isTerminalBroadcast(current.status);
    if (broadcastBatch) {
      created = broadcastBatch.total;
      queued = (broadcastBatch.status_counts["scheduled"] ?? 0) + (broadcastBatch.status_counts["pending"] ?? 0) + (broadcastBatch.status_counts["processing"] ?? 0);
      delivered = broadcastBatch.status_counts["completed"] ?? 0;
      failed = broadcastBatch.status_counts["failed"] ?? 0;
      detail = queued === 0 ? "Delivery has finished." : "Deliveries are in progress.";
    } else if (fanOutTerminal) {
      created = current.notifications_created;
      queued = created;
      detail = "Fan-out has finished. Loading delivery results.";
    } else {
      created = current.notifications_created;
      queued = Math.max(current.subscriber_count - current.notifications_created, 0);
      detail = `Fan-out in progress: created ${current.notifications_created} of ${current.subscriber_count}.`;
    }
  }

  const terminal =
    result.kind === "subscriber"
      ? isTerminalNotification(notification?.status)
      : result.kind === "topic"
        ? queued === 0
        : fanOutTerminal && (created === 0 || (broadcastBatch !== undefined && queued === 0));
  const showActivityLink = batchID !== null && created > 0;

  return (
    <div className="space-y-4">
      <div>
        <PanelTitle>{headline}</PanelTitle>
        <MutedText className="mt-1">{detail}</MutedText>
      </div>
      <Card className="p-5">
        <div className="grid gap-4 sm:grid-cols-4">
          <ResultStat label="Created" value={created} />
          <ResultStat label="Queued" value={queued} />
          <ResultStat label="Delivered" value={delivered} />
          <ResultStat label="Failed" value={failed} />
        </div>
        <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-white/[0.14] pt-4">
          <Badge tone={terminal ? (failed > 0 ? "amber" : "green") : "neutral"}>{terminal ? "Finished" : "In progress"}</Badge>
          {showActivityLink ? (
            <Link
              to={`/projects/${encodeURIComponent(slug)}?tab=activity&batch_id=${encodeURIComponent(batchID ?? "")}`}
              className="inline-flex h-7 items-center rounded-md bg-white/[0.06] px-3 text-[14px] font-[600] text-foreground ring-1 ring-white/[0.14] transition-colors duration-[85ms] ease-out hover:bg-white/[0.09]"
            >
              See this send in Activity
            </Link>
          ) : null}
          <Button onClick={onSendAnother} className="ml-auto">
            Send another
          </Button>
        </div>
      </Card>
    </div>
  );
}

function ResultStat({ label, value }: { label: string; value: number }) {
  return (
    <div>
      <div className="text-[13px] font-[600] leading-5 text-faint">{label}</div>
      <div className="mt-1 text-[24px] font-[600] leading-6 tabular-nums text-foreground">{value}</div>
    </div>
  );
}
