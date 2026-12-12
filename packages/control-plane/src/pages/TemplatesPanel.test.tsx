// a custom blank adds one default field and fills the preview
// subscriber details fill the preview without asking for a default value
// a blank that only appears in app data gets no default field
// saving sends the default values as the template variables
// removing a blank drops the default value it carried
// malformed app data shows a readable error and does not save

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listTemplates, putTemplate, type Template } from "../api/client";
import { MessagePreview, PreviewRailProvider, usePreviewRailState } from "../components/MessagePreview";
import { TemplatesPanel } from "./TemplatesPanel";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return { ...actual, listTemplates: vi.fn(), putTemplate: vi.fn() };
});

function RailPreview() {
  const preview = usePreviewRailState();
  return preview ? <MessagePreview message={preview.message} channel={preview.channel} /> : null;
}

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <PreviewRailProvider>
        <TemplatesPanel slug="acme" projectName="Acme Store" canConfigure />
        <RailPreview />
      </PreviewRailProvider>
    </QueryClientProvider>,
  );
}

function openComposer() {
  renderPanel();
  fireEvent.click(screen.getByRole("button", { name: "New message" }));
}

describe("TemplatesPanel", () => {
  beforeEach(() => {
    vi.mocked(listTemplates).mockResolvedValue([]);
    vi.mocked(putTemplate).mockResolvedValue({ name: "order_shipped", variables: { order_number: "1042" } } as unknown as Template);
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("adds one default field for a custom blank and fills the preview", () => {
    openComposer();
    fireEvent.change(screen.getByLabelText("Message"), {
      target: { value: "Hi {{subscriber.first_name}}, order {{order_number}} is on its way." },
    });

    fireEvent.change(screen.getByLabelText("Order number"), { target: { value: "1042" } });

    expect(screen.getByText("Hi Ada, order 1042 is on its way.")).toBeTruthy();
  });

  it("fills subscriber details without asking for a default value", () => {
    openComposer();
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Hello {{subscriber.first_name}}." } });

    expect(screen.getByText("Hello Ada.")).toBeTruthy();
    expect(screen.queryByLabelText("First name")).toBeNull();
  });

  it("ignores a blank that only appears in app data", () => {
    openComposer();
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Order shipped." } });
    fireEvent.click(screen.getByText("Advanced options"));
    fireEvent.change(screen.getByLabelText("App data (optional)"), { target: { value: '{"pickup_code":"{{pickup_code}}"}' } });

    expect(screen.queryByLabelText("Pickup code")).toBeNull();
  });

  it("saves the default values as the template variables", async () => {
    openComposer();
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Order {{order_number}} is on its way." } });
    fireEvent.change(screen.getByLabelText("Order number"), { target: { value: "1042" } });
    fireEvent.change(screen.getByLabelText("Message name"), { target: { value: "order_shipped" } });

    fireEvent.click(screen.getByRole("button", { name: "Create message" }));

    await waitFor(() => expect(putTemplate).toHaveBeenCalled());
    expect(putTemplate).toHaveBeenCalledWith("acme", "order_shipped", expect.objectContaining({ variables: { order_number: "1042" } }));
  });

  it("drops the default value when its blank leaves the message", async () => {
    vi.mocked(listTemplates).mockResolvedValue([
      {
        id: "template-id",
        project_id: "project-id",
        name: "order_shipped",
        channel: "push",
        description: null,
        content: { body: "Order {{order_number}} is on its way." },
        variables: { order_number: "1042" },
        version: 1,
        created_at: "2026-12-11T00:00:00Z",
        updated_at: "2026-12-11T00:00:00Z",
      } as unknown as Template,
    ]);
    renderPanel();
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Order shipped." } });

    fireEvent.click(screen.getByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(putTemplate).toHaveBeenCalled());
    expect(putTemplate).toHaveBeenCalledWith("acme", "order_shipped", expect.objectContaining({ variables: {} }));
  });

  it("shows a readable error and does not save malformed app data", async () => {
    openComposer();
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Order shipped." } });
    fireEvent.change(screen.getByLabelText("Message name"), { target: { value: "order_shipped" } });
    fireEvent.click(screen.getByText("Advanced options"));
    fireEvent.change(screen.getByLabelText("App data (optional)"), { target: { value: "not json" } });

    fireEvent.click(screen.getByRole("button", { name: "Create message" }));

    expect(await screen.findByText('App data must be a JSON object, like {"order_id": "123"}.')).toBeTruthy();
    expect(putTemplate).not.toHaveBeenCalled();
  });
});
