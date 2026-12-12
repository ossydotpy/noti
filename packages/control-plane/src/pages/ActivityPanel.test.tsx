// activity rows lead with the message text and a human status
// an active batch filter shows one dismissible pill
// everyone sends show fan-out progress
// expanded rows show each delivery with its channel and target

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { getAdminNotification, listAdminBroadcasts, listAdminNotifications, type AdminBroadcast, type AdminNotification } from "../api/client";
import { ActivityPanel } from "./ActivityPanel";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return {
    ...actual,
    listAdminNotifications: vi.fn(),
    listAdminBroadcasts: vi.fn(),
    getAdminNotification: vi.fn(),
    cancelAdminBroadcast: vi.fn(),
  };
});

function notification(overrides: Partial<AdminNotification> = {}): AdminNotification {
  return {
    id: "notification-1",
    subscriber_external_id: "alice",
    status: "completed",
    created_at: "2026-12-11T10:00:00Z",
    title: "Order shipped",
    body: "Your order is on its way.",
    channels: ["push", "in_app"],
    delivery_count: 3,
    success_count: 2,
    failure_count: 1,
    admin_key_name: "dashboard",
    ...overrides,
  } as unknown as AdminNotification;
}

function broadcast(overrides: Partial<AdminBroadcast> = {}): AdminBroadcast {
  return {
    id: "broadcast-1",
    status: "fanning_out",
    created_at: "2026-12-11T09:00:00Z",
    notifications_created: 4,
    subscriber_count: 10,
    admin_key_name: "dashboard",
    ...overrides,
  } as unknown as AdminBroadcast;
}

function renderPanel(route = "/projects/acme?tab=activity") {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[route]}>
        <ActivityPanel slug="acme" canSend />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("ActivityPanel", () => {
  beforeEach(() => {
    vi.mocked(listAdminNotifications).mockResolvedValue({ data: [], next_cursor: null } as never);
    vi.mocked(listAdminBroadcasts).mockResolvedValue({ data: [] } as never);
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("leads rows with the message text, a human status, and an outcome summary", async () => {
    vi.mocked(listAdminNotifications).mockResolvedValue({ data: [notification()], next_cursor: null } as never);
    renderPanel();
    const headline = await screen.findByText("Order shipped");
    expect(within(headline.closest("button") as HTMLElement).getByText("Completed")).toBeTruthy();
    expect(screen.queryByText("completed")).toBeNull();
    expect(screen.getByText(/2 delivered/)).toBeTruthy();
    expect(screen.getByText(/1 failed/)).toBeTruthy();
    expect(screen.getByText(/alice/)).toBeTruthy();
    expect(screen.getByText("Recipient")).toBeTruthy();
    expect(screen.getByText("Channels")).toBeTruthy();
    expect(screen.getByText("Result")).toBeTruthy();
    expect(screen.getByText("Sent")).toBeTruthy();
  });

  it("shows one dismissible pill for an active batch filter", async () => {
    renderPanel("/projects/acme?tab=activity&batch_id=batch-123");
    expect(await screen.findByText("batch-123")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Clear send filter" }));
    await waitFor(() => expect(screen.queryByText("batch-123")).toBeNull());
  });

  it("shows fan-out progress for everyone sends", async () => {
    vi.mocked(listAdminBroadcasts).mockResolvedValue({ data: [broadcast()] } as never);
    renderPanel();
    expect(await screen.findByText("Fanning out")).toBeTruthy();
    expect(screen.getByText("4 of 10 created")).toBeTruthy();
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe("4");
    expect(bar.getAttribute("aria-valuemax")).toBe("10");
  });

  it("shows each delivery with its channel and target when a row expands", async () => {
    vi.mocked(listAdminNotifications).mockResolvedValue({ data: [notification()], next_cursor: null } as never);
    vi.mocked(getAdminNotification).mockResolvedValue({
      created_at: "2026-12-11T10:00:00Z",
      batch_id: "batch-123",
      deliveries: [
        {
          id: "delivery-1",
          status: "failed",
          channel: "sms",
          target_address: "+233200000000",
          provider_id: "provider-123456",
          error_code: "NO_ROUTE",
          error_message: "No route to handset.",
        },
      ],
    } as never);
    renderPanel();
    fireEvent.click(await screen.findByRole("button", { name: /Order shipped/ }));
    expect(await screen.findByText("No route to handset.")).toBeTruthy();
    expect(screen.getByText("+233200000000")).toBeTruthy();
    const row = screen.getByRole("button", { name: /Order shipped/ }).parentElement as HTMLElement;
    expect(within(row).getByText("Text message")).toBeTruthy();
  });
});
