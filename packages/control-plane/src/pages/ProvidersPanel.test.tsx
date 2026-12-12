// providers group under their channel headings
// empty channel groups do not render

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listProviders, type Provider } from "../api/client";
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

  it("groups providers under their channel headings", async () => {
    renderPanel();
    expect(await screen.findByText("Push notifications")).toBeTruthy();
    expect(screen.getByText("Text messages (SMS)")).toBeTruthy();
    expect(screen.getByText("2 configured")).toBeTruthy();
    expect(screen.getByText("1 configured")).toBeTruthy();
    expect(screen.queryByText("In-app messages")).toBeNull();
    const headings = screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent);
    expect(headings).toEqual(["Push notifications", "Text messages (SMS)"]);
  });
});
