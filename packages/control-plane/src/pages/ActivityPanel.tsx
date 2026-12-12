import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CaretDown, X } from "@phosphor-icons/react";
import { useState, type ReactNode } from "react";
import { useSearchParams } from "react-router-dom";
import {
  cancelAdminBroadcast,
  getAdminNotification,
  listAdminBroadcasts,
  listAdminNotifications,
  type AdminBroadcast,
  type AdminNotification,
  type AdminNotificationDetail,
  type SendChannel,
} from "../api/client";
import { Badge, Button, Card, ErrorBanner, MutedText, Reveal, SectionHeader, Select, StatRow, TextInput, errorMessage, formatDateTime } from "../components/ui";
import { humanizeName } from "../render";
import { channelLabels } from "./send/types";

function statusTone(status: string): "neutral" | "green" | "red" | "amber" {
  if (status === "completed") {
    return "green";
  }
  if (status === "failed" || status === "cancelled") {
    return "red";
  }
  if (status === "processing" || status === "pending" || status === "scheduled" || status === "fanning_out") {
    return "amber";
  }
  return "neutral";
}

function statusLabel(status: string): string {
  if (status === "fanning_out") {
    return "Fanning out";
  }
  return humanizeName(status);
}

function channelText(channels: string[] | null | undefined): string {
  return (channels ?? []).map((channel) => channelLabels[channel as SendChannel] ?? humanizeName(channel)).join(", ");
}

function shortDateTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString(undefined, { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });
}

function MetaCell({ label, children }: { label: string; children: ReactNode }) {
  return (
    <span className="min-w-0">
      <span className="block text-badge font-semibold tracking-wide text-faint uppercase">{label}</span>
      <span className="mt-0.5 block truncate text-caption text-muted-foreground">{children}</span>
    </span>
  );
}

function outcomeText(notification: AdminNotification): ReactNode {
  if (notification.delivery_count === 0) {
    return "No deliveries";
  }
  if (notification.success_count === 0 && notification.failure_count === 0) {
    return `${notification.delivery_count} ${notification.delivery_count === 1 ? "delivery" : "deliveries"}`;
  }
  return (
    <>
      {notification.success_count} delivered
      {notification.failure_count > 0 ? <span className="text-danger"> · {notification.failure_count} failed</span> : null}
    </>
  );
}

function NotificationRow({ slug, notification }: { slug: string; notification: AdminNotification }) {
  const [open, setOpen] = useState(false);
  const detail = useQuery({
    queryKey: ["admin-notification-detail", slug, notification.id],
    queryFn: () => getAdminNotification(slug, notification.id),
    enabled: open,
  });
  const headline = notification.title ?? notification.body ?? "(no text)";
  return (
    <div>
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        className="flex w-full items-start justify-between gap-3 rounded-md px-4 py-3 text-left transition-colors duration-fast ease-out hover:bg-fill-subtle focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-focus"
      >
        <span className="min-w-0 flex-1">
          <span className="block truncate text-body font-semibold text-foreground">{headline}</span>
          <span className="mt-1.5 grid grid-cols-2 gap-x-4 gap-y-2 lg:grid-cols-4">
            <MetaCell label="Recipient">
              <span className="font-mono">{notification.subscriber_external_id}</span>
            </MetaCell>
            <MetaCell label="Channels">{notification.channels?.length ? channelText(notification.channels) : "—"}</MetaCell>
            <MetaCell label="Result">{outcomeText(notification)}</MetaCell>
            <MetaCell label="Sent">{shortDateTime(notification.created_at)}</MetaCell>
          </span>
        </span>
        <span className="flex shrink-0 items-center gap-2 pt-0.5">
          <Badge tone={statusTone(notification.status)}>{statusLabel(notification.status)}</Badge>
          <CaretDown size={14} className={`text-faint transition-transform duration-200 ease-out ${open ? "rotate-180" : ""}`} />
        </span>
      </button>
      <Reveal open={open}>
        <div className="px-4 pb-4">
          <NotificationDetail detail={detail} headline={headline} />
        </div>
      </Reveal>
    </div>
  );
}

function NotificationDetail({ detail, headline }: { detail: { data?: AdminNotificationDetail; error: unknown; isLoading: boolean }; headline: string }) {
  if (detail.isLoading) {
    return <MutedText className="text-caption">Loading deliveries...</MutedText>;
  }
  if (detail.error) {
    return <ErrorBanner message={errorMessage(detail.error)} />;
  }
  if (!detail.data) {
    return null;
  }
  return (
    <div>
      <dl>
        <StatRow label="Message" value={<span className="break-words">{headline}</span>} />
        <StatRow label="Created" value={formatDateTime(detail.data.created_at)} />
        <StatRow label="Sent by" value={detail.data.admin_key_name ?? "API"} />
        <StatRow label="Batch" value={<span className="break-all font-mono text-caption">{detail.data.batch_id}</span>} />
      </dl>
      <div className="mt-3 space-y-2">
        {(detail.data.deliveries ?? []).map((delivery) => (
          <div key={delivery.id} className="rounded-md bg-field px-3 py-2 ring-1 ring-line">
            <div className="flex flex-wrap items-center gap-2 text-caption">
              <Badge tone={statusTone(delivery.status)}>{statusLabel(delivery.status)}</Badge>
              <span className="font-semibold text-muted-foreground">{channelLabels[delivery.channel as SendChannel] ?? humanizeName(delivery.channel)}</span>
              <span className="text-muted-foreground">{delivery.target_address ?? "no target stored"}</span>
              <span className="ml-auto font-mono text-faint">{delivery.provider_id ? delivery.provider_id.slice(0, 8) : "no provider"}</span>
              {delivery.error_code ? <span className="font-mono text-danger">{delivery.error_code}</span> : null}
            </div>
            {delivery.error_message ? <div className="mt-1 text-caption text-danger">{delivery.error_message}</div> : null}
          </div>
        ))}
        {(detail.data.deliveries ?? []).length === 0 ? <MutedText className="text-caption">No deliveries were created.</MutedText> : null}
      </div>
    </div>
  );
}

function BroadcastRow({ slug, broadcast, canSend }: { slug: string; broadcast: AdminBroadcast; canSend: boolean }) {
  const queryClient = useQueryClient();
  const cancel = useMutation({
    mutationFn: () => cancelAdminBroadcast(slug, broadcast.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["admin-broadcasts", slug] });
      await queryClient.invalidateQueries({ queryKey: ["admin-notifications", slug] });
    },
  });
  const active = broadcast.status === "pending" || broadcast.status === "fanning_out";
  const percent = broadcast.subscriber_count > 0 ? Math.min(100, Math.round((broadcast.notifications_created / broadcast.subscriber_count) * 100)) : 0;
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone={statusTone(broadcast.status)}>{statusLabel(broadcast.status)}</Badge>
          <span className="text-body font-semibold tabular-nums text-foreground">
            {broadcast.notifications_created} of {broadcast.subscriber_count} created
          </span>
        </div>
        <div
          role="progressbar"
          aria-valuemin={0}
          aria-valuemax={broadcast.subscriber_count}
          aria-valuenow={broadcast.notifications_created}
          aria-label="Fan-out progress"
          className="mt-2 h-1.5 w-full max-w-105 overflow-hidden rounded-full bg-fill"
        >
          <div className="h-full rounded-full bg-foreground transition-[width] duration-200 ease-out motion-reduce:transition-none" style={{ width: `${percent}%` }} />
        </div>
        <p className="mt-1.5 text-caption text-faint">
          {shortDateTime(broadcast.created_at)} · by {broadcast.admin_key_name ?? "API"}
        </p>
        {cancel.error ? <ErrorBanner message={errorMessage(cancel.error)} /> : null}
      </div>
      {canSend && active ? (
        <Button variant="danger" disabled={cancel.isPending} onClick={() => cancel.mutate()}>
          {cancel.isPending ? "Cancelling..." : "Cancel"}
        </Button>
      ) : null}
    </div>
  );
}

export function ActivityPanel({ slug, canSend }: { slug: string; canSend: boolean }) {
  const [searchParams, setSearchParams] = useSearchParams();
  const batchFilter = searchParams.get("batch_id") ?? "";
  const [status, setStatus] = useState("");
  const [channel, setChannel] = useState("");
  const [batchInput, setBatchInput] = useState(batchFilter);

  const notifications = useInfiniteQuery({
    queryKey: ["admin-notifications", slug, status, channel, batchFilter],
    queryFn: ({ pageParam }) =>
      listAdminNotifications(slug, {
        limit: 20,
        status: status || undefined,
        channel: channel || undefined,
        batch_id: batchFilter || undefined,
        cursor: pageParam || undefined,
      }),
    initialPageParam: "",
    getNextPageParam: (last) => last.next_cursor ?? undefined,
  });

  const broadcasts = useQuery({
    queryKey: ["admin-broadcasts", slug],
    queryFn: () => listAdminBroadcasts(slug, { limit: 10 }),
  });

  function clearBatchFilter() {
    const next = new URLSearchParams(searchParams);
    next.delete("batch_id");
    next.set("tab", "activity");
    setSearchParams(next, { replace: true });
    setBatchInput("");
  }

  function applyBatchFilter() {
    const next = new URLSearchParams(searchParams);
    if (batchInput.trim() === "") {
      next.delete("batch_id");
    } else {
      next.set("batch_id", batchInput.trim());
    }
    next.set("tab", "activity");
    setSearchParams(next, { replace: true });
  }

  function clearFilters() {
    setStatus("");
    setChannel("");
    clearBatchFilter();
  }

  const rows = (notifications.data?.pages ?? []).flatMap((page) => page.data);
  const filtersActive = status !== "" || channel !== "" || batchFilter !== "";

  return (
    <div className="space-y-6">
      <SectionHeader title="Activity" caption="Every message noti created for this project, newest first." />
      <div className="flex flex-wrap items-center gap-2">
        <div className="w-44 shrink-0">
          <Select aria-label="Status" value={status} onChange={(event) => setStatus(event.target.value)}>
          <option value="">All statuses</option>
          <option value="scheduled">Scheduled</option>
          <option value="pending">Pending</option>
          <option value="processing">Processing</option>
          <option value="completed">Completed</option>
            <option value="failed">Failed</option>
          </Select>
        </div>
        <div className="w-44 shrink-0">
          <Select aria-label="Channel" value={channel} onChange={(event) => setChannel(event.target.value)}>
          <option value="">All channels</option>
          <option value="push">Push</option>
          <option value="sms">Text message</option>
            <option value="in_app">In-app</option>
          </Select>
        </div>
        <div className="flex min-w-52 flex-1 gap-2 sm:max-w-80">
          <TextInput aria-label="Send batch" value={batchInput} onChange={(event) => setBatchInput(event.target.value)} placeholder="Batch ID" className="font-mono" />
          <Button onClick={applyBatchFilter}>Filter</Button>
        </div>
        {batchFilter ? (
          <span className="inline-flex h-8 items-center gap-1.5 rounded-md bg-fill px-2.5 text-caption text-muted-foreground ring-1 ring-line">
            One send: <span className="font-mono">{batchFilter}</span>
            <button
              type="button"
              aria-label="Clear send filter"
              onClick={clearBatchFilter}
              className="rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus"
            >
              <X size={13} weight="bold" />
            </button>
          </span>
        ) : null}
      </div>
      <ErrorBanner message={notifications.error ? errorMessage(notifications.error) : null} />
      {broadcasts.data && broadcasts.data.data.length > 0 ? (
        <section className="space-y-3">
          <SectionHeader title="Everyone sends" caption="Broadcasts to every subscriber in this project." />
          <Card className="divide-y divide-line">
            {broadcasts.data.data.map((broadcast) => (
              <BroadcastRow key={broadcast.id} slug={slug} broadcast={broadcast} canSend={canSend} />
            ))}
          </Card>
        </section>
      ) : null}
      {notifications.isLoading ? <MutedText>Loading activity...</MutedText> : null}
      <Card className="divide-y divide-line">
        {rows.map((notification) => (
          <NotificationRow key={notification.id} slug={slug} notification={notification} />
        ))}
        {rows.length === 0 && !notifications.isLoading ? (
          <div className="space-y-3 px-4 py-6 text-center">
            <MutedText>{filtersActive ? "No messages match these filters." : "No messages yet. Sends will appear here."}</MutedText>
            {filtersActive ? (
              <Button onClick={clearFilters}>Clear filters</Button>
            ) : null}
          </div>
        ) : null}
      </Card>
      {notifications.hasNextPage ? (
        <div className="flex justify-center">
          <Button disabled={notifications.isFetchingNextPage} onClick={() => void notifications.fetchNextPage()}>
            {notifications.isFetchingNextPage ? "Loading..." : "Load more"}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
