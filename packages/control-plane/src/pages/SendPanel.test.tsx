// review disabled without audience and message
// unavailable channels disabled with reason
// everyone send requires the project slug
// retry after network failure reuses the idempotency key
// empty topic result is terminal without a batch request or activity link
// broadcast result counts deliveries from the batch summary
// fallback sms warning uses the potential fallback reach
// stages reveal in order and collapsed stage fields stay inert
// a completed stage can reopen from its header
// a focused stage does not collapse until focus leaves it
// probe status stays mounted while the next audience lookup runs

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  createAdminBroadcast,
  getAdminBroadcast,
  getAdminNotification,
  getNotificationBatch,
  listTemplates,
  listTopics,
  previewSend,
  sendSubscriberNotification,
  sendTopicNotification,
  type AdminBroadcast,
  type AdminNotification,
  type AdminNotificationDetail,
  type NotificationBatch,
  type SendPreview,
} from "../api/client";
import { PreviewRailProvider } from "../components/previewRail";
import { SendPanel } from "./SendPanel";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return {
    ...actual,
    previewSend: vi.fn(),
    listTopics: vi.fn(),
    listTemplates: vi.fn(),
    sendSubscriberNotification: vi.fn(),
    sendTopicNotification: vi.fn(),
    createAdminBroadcast: vi.fn(),
    getAdminNotification: vi.fn(),
    getNotificationBatch: vi.fn(),
    getAdminBroadcast: vi.fn(),
  };
});

function previewResponse(
  channels: Array<{ channel: "push" | "sms" | "in_app"; configured: boolean; recipient_count: number }>,
  audienceCount = 1,
  subscriber?: { exists: boolean; has_push_device: boolean; has_phone: boolean },
): SendPreview {
  return { audience_count: audienceCount, channels, subscriber } as unknown as SendPreview;
}

function notification(status = "pending"): AdminNotification {
  return {
    id: "notification-1",
    subscriber_external_id: "alice",
    batch_id: "batch-1",
    status,
    delivery_count: 0,
    success_count: 0,
    failure_count: 0,
  } as unknown as AdminNotification;
}

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <PreviewRailProvider>
          <SendPanel slug="acme" projectName="Acme Store" canSend />
        </PreviewRailProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

async function fillSubscriberMessage() {
  fireEvent.change(screen.getByLabelText("Subscriber external ID"), { target: { value: "alice" } });
  fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Hello there" } });
  await waitFor(() => expect((screen.getByRole("button", { name: "Review and send" }) as HTMLButtonElement).disabled).toBe(false));
}

describe("SendPanel", () => {
  beforeEach(() => {
    vi.mocked(listTopics).mockResolvedValue([]);
    vi.mocked(listTemplates).mockResolvedValue([]);
    vi.mocked(previewSend).mockResolvedValue(
      previewResponse(
        [
          { channel: "push", configured: true, recipient_count: 1 },
          { channel: "sms", configured: true, recipient_count: 1 },
          { channel: "in_app", configured: true, recipient_count: 1 },
        ],
        1,
        { exists: true, has_push_device: true, has_phone: true },
      ),
    );
    vi.mocked(getAdminNotification).mockResolvedValue({
      ...notification("completed"),
      delivery_summary: { total: 1, pending: 0, sent: 0, delivered: 1, failed: 0 },
      deliveries: [],
    } as unknown as AdminNotificationDetail);
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("disables review until the audience and message are set", async () => {
    renderPanel();
    const review = screen.getByRole("button", { name: "Review and send" }) as HTMLButtonElement;
    expect(review.disabled).toBe(true);
    await fillSubscriberMessage();
  });

  it("disables unavailable channels and shows the reason", async () => {
    vi.mocked(previewSend).mockResolvedValue(
      previewResponse(
        [
          { channel: "push", configured: false, recipient_count: 0 },
          { channel: "sms", configured: true, recipient_count: 0 },
          { channel: "in_app", configured: true, recipient_count: 1 },
        ],
        1,
        { exists: true, has_push_device: false, has_phone: false },
      ),
    );
    renderPanel();
    fireEvent.change(screen.getByLabelText("Subscriber external ID"), { target: { value: "alice" } });
    await waitFor(() => expect(screen.getByText("No push delivery service is configured.")).toBeTruthy());
    expect((screen.getByLabelText(/^Push/) as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByLabelText(/^Text message/) as HTMLInputElement).disabled).toBe(true);
    expect(screen.getByText("This subscriber has no phone number.")).toBeTruthy();
  });

  it("requires the project short name before an everyone send", async () => {
    vi.mocked(previewSend).mockResolvedValue(
      previewResponse([
        { channel: "push", configured: true, recipient_count: 4 },
        { channel: "sms", configured: true, recipient_count: 4 },
        { channel: "in_app", configured: true, recipient_count: 4 },
      ], 4),
    );
    renderPanel();
    fireEvent.click(screen.getByLabelText(/^Everyone/));
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Hello everyone" } });
    await waitFor(() => expect((screen.getByRole("button", { name: "Review and send" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: "Review and send" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy());
    const send = screen.getByRole("button", { name: "Send now" }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Type acme to confirm"), { target: { value: "wrong" } });
    expect((screen.getByRole("button", { name: "Send now" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Type acme to confirm"), { target: { value: "acme" } });
    expect((screen.getByRole("button", { name: "Send now" }) as HTMLButtonElement).disabled).toBe(false);
  });

  it("reuses the idempotency key when a send is retried after a network failure", async () => {
    vi.mocked(sendSubscriberNotification).mockRejectedValueOnce(new Error("network down")).mockResolvedValueOnce(notification());
    renderPanel();
    await fillSubscriberMessage();
    fireEvent.click(screen.getByRole("button", { name: "Review and send" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Send now" }));
    await waitFor(() => expect(screen.getByText("network down")).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Send now" }));
    await waitFor(() => expect(screen.getByText("Message sent to alice")).toBeTruthy());
    expect(vi.mocked(sendSubscriberNotification).mock.calls.length).toBe(2);
    const firstKey = vi.mocked(sendSubscriberNotification).mock.calls[0][2];
    const secondKey = vi.mocked(sendSubscriberNotification).mock.calls[1][2];
    expect(typeof firstKey).toBe("string");
    expect(secondKey).toBe(firstKey);
  });

  it("counts broadcast deliveries from the batch summary", async () => {
    vi.mocked(previewSend).mockResolvedValue(
      previewResponse([
        { channel: "push", configured: true, recipient_count: 2 },
        { channel: "sms", configured: true, recipient_count: 2 },
        { channel: "in_app", configured: true, recipient_count: 2 },
      ], 2),
    );
    const broadcast = {
      id: "broadcast-1",
      status: "completed",
      notifications_created: 2,
      subscriber_count: 2,
      admin_key_name: "full-key",
    } as unknown as AdminBroadcast;
    vi.mocked(createAdminBroadcast).mockResolvedValue(broadcast);
    vi.mocked(getAdminBroadcast).mockResolvedValue(broadcast);
    vi.mocked(getNotificationBatch).mockResolvedValue({
      batch_id: "broadcast-1",
      first_created_at: new Date().toISOString(),
      last_created_at: new Date().toISOString(),
      total: 2,
      status_counts: { scheduled: 0, pending: 0, processing: 0, completed: 1, failed: 1 },
      delivery_summary: { total: 2, pending: 0, sent: 1, delivered: 0, failed: 1 },
    } as NotificationBatch);
    renderPanel();
    fireEvent.click(screen.getByLabelText(/^Everyone/));
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Hello all" } });
    await waitFor(() => expect((screen.getByRole("button", { name: "Review and send" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: "Review and send" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy());
    fireEvent.change(screen.getByLabelText("Type acme to confirm"), { target: { value: "acme" } });
    fireEvent.click(screen.getByRole("button", { name: "Send now" }));
    await waitFor(() => expect(screen.getByText("Message sent to everyone")).toBeTruthy());
    await waitFor(() => expect(screen.getByText("Delivered")).toBeTruthy());
    const delivered = screen.getByText("Delivered").parentElement;
    const failed = screen.getByText("Failed").parentElement;
    expect(delivered?.textContent?.replace("Delivered", "")).toBe("1");
    expect(failed?.textContent?.replace("Failed", "")).toBe("1");
    await waitFor(() => expect(vi.mocked(getNotificationBatch)).toHaveBeenCalledWith("acme", "broadcast-1"));
  });

  it("shows the fallback sms warning from the potential fallback reach", async () => {
    renderPanel();
    await fillSubscriberMessage();
    fireEvent.click(screen.getByLabelText(/^Send a text message if push fails/));
    fireEvent.click(screen.getByRole("button", { name: "Review and send" }));
    await waitFor(() => expect(screen.getByText(/If push fails, this can send up to 1 text message/)).toBeTruthy());
  });

  it("reveals stages in order and keeps collapsed stage fields inert", async () => {
    renderPanel();
    expect(screen.getByLabelText("Message").closest("[inert]")).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Channels" })).toBeNull();
    fireEvent.change(screen.getByLabelText("Subscriber external ID"), { target: { value: "alice" } });
    await waitFor(() => expect((screen.getByLabelText(/^Push/) as HTMLInputElement).disabled).toBe(false));
    fireEvent.blur(screen.getByLabelText("Subscriber external ID"));
    fireEvent.blur(screen.getByLabelText(/^Push/));
    await waitFor(() => expect(screen.getByLabelText("Message").closest("[inert]")).toBeNull());
  });

  it("keeps the audience stage open while its field has focus", async () => {
    renderPanel();
    const id = screen.getByLabelText("Subscriber external ID");
    fireEvent.change(id, { target: { value: "alice" } });
    expect(id.closest("[inert]")).toBeNull();
    fireEvent.blur(id);
    expect(id.closest("[inert]")).not.toBeNull();
  });

  it("reopens a completed stage from its header", async () => {
    renderPanel();
    await fillSubscriberMessage();
    fireEvent.click(screen.getByRole("button", { name: "Channels" }));
    expect(screen.getByLabelText("Subscriber external ID").closest("[inert]")).not.toBeNull();
    expect(screen.getByLabelText(/^Push/).closest("[inert]")).toBeNull();
  });

  it("keeps the probe status mounted while the next audience lookup runs", async () => {
    renderPanel();
    fireEvent.change(screen.getByLabelText("Subscriber external ID"), { target: { value: "alice" } });
    await waitFor(() => expect(screen.getByText(/Can receive: push text in-app/)).toBeTruthy());
    fireEvent.change(screen.getByLabelText("Subscriber external ID"), { target: { value: "alice2" } });
    expect(screen.getByText(/Can receive: push text in-app/)).toBeTruthy();
  });

  it("shows an empty topic result as finished without polling the batch or linking activity", async () => {
    vi.mocked(listTopics).mockResolvedValue([{ name: "News", slug: "news" } as never]);
    vi.mocked(sendTopicNotification).mockResolvedValue({
      topic_slug: "news",
      channels: ["in_app"],
      subscriber_count: 0,
      notification_ids: [],
      batch_id: "batch-empty",
    });
    renderPanel();
    fireEvent.click(screen.getByLabelText(/^A topic/));
    await waitFor(() => expect(screen.getByRole("option", { name: "News" })).toBeTruthy());
    fireEvent.change(screen.getByLabelText("Topic"), { target: { value: "news" } });
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Hello topic" } });
    await waitFor(() => expect((screen.getByRole("button", { name: "Review and send" }) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button", { name: "Review and send" }));
    await waitFor(() => expect(screen.getByRole("button", { name: "Send now" })).toBeTruthy());
    fireEvent.click(screen.getByRole("button", { name: "Send now" }));
    await waitFor(() => expect(screen.getByText("No one follows this topic, so no message was created.")).toBeTruthy());
    expect(screen.queryByText("See this send in Activity")).toBeNull();
    expect(vi.mocked(getNotificationBatch)).not.toHaveBeenCalled();
  });
});
