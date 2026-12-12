// providers group under their channel headings in delivery order
// channel headings count the configured providers
// empty channel groups do not render
// provider form stays closed until Add is clicked
// the open form replaces the providers list

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listProviders, listProviderTypes, type Provider } from "../api/client";
import { ProvidersPanel } from "./ProvidersPanel";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return {
    ...actual,
    listProviders: vi.fn(),
    listProviderTypes: vi.fn(),
    createProvider: vi.fn(),
    updateProvider: vi.fn(),
    deleteProvider: vi.fn(),
    testSendProvider: vi.fn(),
  };
});

function provider(type: string, name: string, channel: string): Provider {
  return {
    id: `${type}-1`,
    project_id: "project-1",
    type,
    name,
    channel,
    priority: 0,
    is_active: true,
    config: {},
    secret_env_refs: {},
    secret_status: {},
    created_at: "2026-12-11T00:00:00Z",
    updated_at: "2026-12-11T00:00:00Z",
  } as unknown as Provider;
}

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <ProvidersPanel slug="acme" canConfigure />
    </QueryClientProvider>,
  );
}

describe("ProvidersPanel", () => {
  beforeEach(() => {
    vi.mocked(listProviderTypes).mockResolvedValue([
      { type: "apns", channel: "push", required_secrets: [], config_schema: { type: "object", properties: {} } },
    ] as never);
    vi.mocked(listProviders).mockResolvedValue([
      provider("apns", "production", "push"),
      provider("expo", "staging", "push"),
      provider("arkesel", "main", "sms"),
    ]);
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("groups providers under their channel headings in delivery order", async () => {
    renderPanel();
    expect(await screen.findByText("Push notifications")).toBeTruthy();
    const headings = screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent);
    expect(headings).toEqual(["Push notifications", "Text messages (SMS)"]);
  });

  it("counts configured providers per channel", async () => {
    renderPanel();
    expect(await screen.findByText("2 configured")).toBeTruthy();
    expect(screen.getByText("1 configured")).toBeTruthy();
  });

  it("does not render empty channel groups", async () => {
    renderPanel();
    expect(await screen.findByText("Push notifications")).toBeTruthy();
    expect(screen.queryByText("In-app messages")).toBeNull();
  });

  it("keeps the provider form closed until Add is clicked", async () => {
    renderPanel();
    expect(await screen.findByText(/production/)).toBeTruthy();
    expect(screen.queryByLabelText(/Apns/)).toBeNull();
  });

  it("replaces the providers list with the open form", async () => {
    renderPanel();
    expect(await screen.findByText(/production/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Add delivery service" }));
    expect(await screen.findByLabelText(/Apns/)).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Edit" })).toBeNull());
  });
});
