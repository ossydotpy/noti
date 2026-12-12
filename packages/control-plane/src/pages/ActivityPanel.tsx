import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  cancelAdminBroadcast,
  getAdminNotification,
  listAdminBroadcasts,
  listAdminNotifications,
  type AdminBroadcast,
  type AdminNotification,
  type AdminNotificationDetail,
} from "../api/client";
import { Badge, Button, Card, ErrorBanner, Field, MutedText, PanelTitle, Select, TextInput, errorMessage, formatDateTime } from "../components/ui";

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

function channelList(channels: string[] | null | undefined): string {
  return (channels ?? []).map((channel) => (channel === "in_app" ? "in-app" : channel)).join(", ");
}

function NotificationRow({ slug, notification }: { slug: string; notification: AdminNotification }) {
  const [open, setOpen] = useState(false);
  const detail = useQuery({
    queryKey: ["admin-notification-detail", slug, notification.id],
    queryFn: () => getAdminNotification(slug, notification.id),
    enabled: open,
  });
  return (
    <Card className="p-4">
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        className="flex w-full flex-wrap items-start justify-between gap-3 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/35"
      >
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-mono text-[13px] text-muted-foreground">{notification.subscriber_external_id}</span>
            <Badge tone={statusTone(notification.status)}>{notification.status}</Badge>
            <span className="text-[13px] text-faint">{formatDateTime(notification.created_at)}</span>
          </div>
          <div className="mt-1 truncate text-[14px] font-[600] leading-5 text-foreground">{notification.title ?? notification.body ?? "(no text)"}</div>
          <div className="mt-1 text-[13px] leading-5 text-faint">
            {channelList(notification.channels)} · deliveries {notification.delivery_count} · success {notification.success_count} · failed {notification.failure_count} ·{" "}
            {notification.admin_key_name ?? "API"}
          </div>
        </div>
        <span className="text-[13px] text-faint">{open ? "Hide" : "Details"}</span>
      </button>
      {open ? <NotificationDetail detail={detail} /> : null}
    </Card>
  );
}

function NotificationDetail({ detail }: { detail: { data?: AdminNotificationDetail; error: unknown; isLoading: boolean } }) {
  if (detail.isLoading) {
    return <MutedText className="mt-3">Loading deliveries...</MutedText>;
  }
  if (detail.error) {
    return <ErrorBanner message={errorMessage(detail.error)} />;
  }
  if (!detail.data) {
    return null;
  }
  return (
    <div className="mt-3 border-t border-white/[0.14] pt-3">
      <div className="text-[13px] leading-5 text-faint">
        Created {formatDateTime(detail.data.created_at)} · batch <span className="font-mono">{detail.data.batch_id}</span>
      </div>
      <div className="mt-2 space-y-2">
        {(detail.data.deliveries ?? []).map((delivery) => (
          <div key={delivery.id} className="rounded-md bg-[#1b1b1b] px-3 py-2 text-[13px] leading-5 ring-1 ring-white/[0.16]">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone={statusTone(delivery.status)}>{delivery.status}</Badge>
              <span className="text-foreground-secondary">{delivery.channel}</span>
              <span className="text-faint">{delivery.target_address ?? "no target stored"}</span>
              <span className="font-mono text-faint">{delivery.provider_id ? delivery.provider_id.slice(0, 8) : "no provider"}</span>
              {delivery.error_code ? <span className="font-mono text-danger">{delivery.error_code}</span> : null}
            </div>
            {delivery.error_message ? <div className="mt-1 text-danger">{delivery.error_message}</div> : null}
          </div>
        ))}
        {(detail.data.deliveries ?? []).length === 0 ? <MutedText className="text-[13px]">No deliveries were created.</MutedText> : null}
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
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-b border-white/[0.14] py-2 last:border-b-0">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone={statusTone(broadcast.status)}>{broadcast.status}</Badge>
          <span className="text-[13px] text-faint">{formatDateTime(broadcast.created_at)}</span>
          <span className="text-[13px] text-muted-foreground">
            {broadcast.notifications_created} of {broadcast.subscriber_count} created
          </span>
        </div>
        <div className="mt-1 text-[13px] leading-5 text-faint">by {broadcast.admin_key_name ?? "API"}</div>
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

  const rows = (notifications.data?.pages ?? []).flatMap((page) => page.data);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <PanelTitle>Activity</PanelTitle>
          <MutedText className="mt-1">Every message noti created for this project, newest first.</MutedText>
        </div>
        {batchFilter ? (
          <Button
            onClick={() => {
              const next = new URLSearchParams(searchParams);
              next.delete("batch_id");
              next.set("tab", "activity");
              setSearchParams(next, { replace: true });
              setBatchInput("");
            }}
          >
            Clear send filter
          </Button>
        ) : null}
      </div>
      <ErrorBanner message={notifications.error ? errorMessage(notifications.error) : null} />
      <Card className="space-y-3 p-4">
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label="Status">
            <Select value={status} onChange={(event) => setStatus(event.target.value)}>
              <option value="">All statuses</option>
              <option value="scheduled">Scheduled</option>
              <option value="pending">Pending</option>
              <option value="processing">Processing</option>
              <option value="completed">Completed</option>
              <option value="failed">Failed</option>
            </Select>
          </Field>
          <Field label="Channel">
            <Select value={channel} onChange={(event) => setChannel(event.target.value)}>
              <option value="">All channels</option>
              <option value="push">Push</option>
              <option value="sms">Text message</option>
              <option value="in_app">In-app</option>
            </Select>
          </Field>
          <Field label="Send batch">
            <div className="flex gap-2">
              <TextInput value={batchInput} onChange={(event) => setBatchInput(event.target.value)} placeholder="Batch ID" className="font-mono" />
              <Button onClick={applyBatchFilter}>Filter</Button>
            </div>
          </Field>
        </div>
        {batchFilter ? <MutedText className="text-[13px]">Showing one send: <span className="font-mono">{batchFilter}</span></MutedText> : null}
      </Card>
      {broadcasts.data && broadcasts.data.data.length > 0 ? (
        <Card className="p-4">
          <PanelTitle>Everyone sends</PanelTitle>
          <div className="mt-2">
            {broadcasts.data.data.map((broadcast) => (
              <BroadcastRow key={broadcast.id} slug={slug} broadcast={broadcast} canSend={canSend} />
            ))}
          </div>
        </Card>
      ) : null}
      {notifications.isLoading ? <MutedText>Loading activity...</MutedText> : null}
      {rows.length === 0 && !notifications.isLoading ? <MutedText>No messages match these filters.</MutedText> : null}
      <div className="space-y-3">
        {rows.map((notification) => (
          <NotificationRow key={notification.id} slug={slug} notification={notification} />
        ))}
      </div>
      {notifications.hasNextPage ? (
        <Button disabled={notifications.isFetchingNextPage} onClick={() => void notifications.fetchNextPage()}>
          {notifications.isFetchingNextPage ? "Loading..." : "Load more"}
        </Button>
      ) : null}
    </div>
  );
}
