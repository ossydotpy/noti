// topic form stays closed until Add topic is clicked
// the open create form replaces the topics list
// topic rows show the name, a short name chip, and the description
// the create form previews the derived short name from the name

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listTopics, type Topic } from "../api/client";
import { TopicsPanel } from "./TopicsPanel";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return {
    ...actual,
    listTopics: vi.fn(),
    createTopic: vi.fn(),
    updateTopic: vi.fn(),
  };
});

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <TopicsPanel slug="acme" canConfigure />
    </QueryClientProvider>,
  );
}

describe("TopicsPanel", () => {
  beforeEach(() => {
    vi.mocked(listTopics).mockResolvedValue([
      {
        id: "topic-1",
        project_id: "project-1",
        name: "Order updates",
        slug: "order_updates",
        description: "Shipping and delivery updates.",
        created_at: "2026-12-10T00:00:00Z",
        updated_at: "2026-12-10T00:00:00Z",
      } as unknown as Topic,
    ]);
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("shows the name, a short name chip, and the description on each row", async () => {
    renderPanel();
    expect(await screen.findByText("Order updates")).toBeTruthy();
    expect(screen.getByText("order_updates")).toBeTruthy();
    expect(screen.getByText("Shipping and delivery updates.")).toBeTruthy();
  });

  it("previews the derived short name from the name", async () => {
    renderPanel();
    expect(await screen.findByText("Order updates")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Add topic" }));
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "Order updates!" } });
    expect(screen.getAllByText("order-updates").length).toBeGreaterThan(0);
    fireEvent.change(screen.getByLabelText("Short name (optional)"), { target: { value: "shipping" } });
    expect(screen.getByText("shipping")).toBeTruthy();
  });

  it("keeps the topic form closed until Add topic is clicked", async () => {
    renderPanel();
    expect(await screen.findByText("Order updates")).toBeTruthy();
    expect(screen.queryByLabelText("Short name (optional)")).toBeNull();
  });

  it("replaces the topics list with the open create form", async () => {
    renderPanel();
    expect(await screen.findByText("Order updates")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Add topic" }));
    expect(screen.getByLabelText("Name")).toBeTruthy();
    await waitFor(() => expect(screen.queryByText("Shipping and delivery updates.")).toBeNull());
  });
});
