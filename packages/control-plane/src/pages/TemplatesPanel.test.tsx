// a custom blank adds one default field and fills the preview
// subscriber details fill the preview without asking for a default value
// a blank that only appears in app data gets no default field
// saving sends the default values as the template variables
// removing a blank drops the default value it carried
// malformed app data shows a readable error and does not save
// the rail swaps between instance stats and the preview as the form opens and closes
// message stages reveal in order and collapsed stage fields stay inert
// a focused message stage does not collapse until focus leaves it

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Rail } from "../App";
import { getInstanceHealth, listTemplates, putTemplate, type InstanceHealth, type Template } from "../api/client";
import { PreviewRailProvider } from "../components/previewRail";
import { TemplatesPanel } from "./TemplatesPanel";

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return { ...actual, getInstanceHealth: vi.fn(), listTemplates: vi.fn(), putTemplate: vi.fn() };
});

vi.mock("../auth/AuthContext", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../auth/AuthContext")>();
  return {
    ...actual,
    useAuth: () => ({
      session: { name: "Dev", prefix: "ns_test", scope: "full", expires_at: "2099-01-01T00:00:00Z", csrf_token: "" },
      loading: false,
      login: async () => {},
      logout: async () => {},
    }),
  };
});

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <PreviewRailProvider>
          <TemplatesPanel slug="acme" projectName="Acme Store" canConfigure />
          <Rail />
        </PreviewRailProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function openComposer() {
  renderPanel();
  fireEvent.click(screen.getByRole("button", { name: "New message" }));
}

describe("TemplatesPanel", () => {
  beforeEach(() => {
    vi.mocked(getInstanceHealth).mockResolvedValue({
      doctor: { ok: true },
      status: { database: { reachable: true, latency_ms: 1 }, projects: 2, deliveries_failed: 0 },
    } as unknown as InstanceHealth);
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

  it("reveals message stages in order and keeps collapsed stage fields inert", async () => {
    openComposer();
    expect(screen.queryByRole("button", { name: "Send it as" })).toBeNull();
    expect(screen.getByLabelText("Message name").closest("[inert]")).not.toBeNull();
    fireEvent.change(screen.getByLabelText("Message"), { target: { value: "Order shipped." } });
    expect(screen.getByRole("button", { name: "Send it as" })).toBeTruthy();
    fireEvent.blur(screen.getByLabelText("Message"));
    await waitFor(() => expect(screen.getByLabelText(/^PushA lock screen/).closest("[inert]")).toBeNull());
  });

  it("keeps the message stage open while its field has focus", () => {
    openComposer();
    const message = screen.getByLabelText("Message");
    fireEvent.change(message, { target: { value: "Order shipped." } });
    expect(message.closest("[inert]")).toBeNull();
    fireEvent.blur(message);
    expect(message.closest("[inert]")).not.toBeNull();
  });

  it("swaps the rail between instance stats and the preview as the form opens and closes", () => {
    renderPanel();
    expect(screen.getByText("Undelivered")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "New message" }));
    expect(screen.queryByText("Undelivered")).toBeNull();
    expect(screen.getByText("Your message text appears here.")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByText("Undelivered")).toBeTruthy();
    expect(screen.queryByText("Your message text appears here.")).toBeNull();
  });
});
