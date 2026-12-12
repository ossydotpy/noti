// provider form renders one field per config property and one env-var field per required secret
// provider form submits schema defaults and the typed secret env var names
// provider stages reveal in order and collapsed stage fields stay inert
// a focused provider stage does not collapse until focus leaves it
// provider types group by channel in the form picker
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ProviderType } from "../api/client";
import { ProviderForm } from "./ProviderForm";

const catalog: ProviderType[] = [
  {
    type: "apns",
    channel: "push",
    required_secrets: ["auth_key"],
    config_schema: {
      type: "object",
      required: ["team_id"],
      properties: {
        team_id: { type: "string" },
        use_sandbox: { type: "boolean", default: false },
      },
    },
  },
];

describe("ProviderForm", () => {
  afterEach(cleanup);

  it("renders one field per config property and one env-var field per required secret", () => {
    render(<ProviderForm catalog={catalog} editing={null} submitting={false} onSave={() => {}} onCancel={() => {}} />);
    expect(screen.getByLabelText("Team id")).toBeTruthy();
    expect(screen.getByLabelText("Use sandbox")).toBeTruthy();
    expect(screen.getByLabelText("Auth key environment variable")).toBeTruthy();
  });

  it("reveals provider stages in order and keeps collapsed stage fields inert", async () => {
    render(<ProviderForm catalog={catalog} editing={null} submitting={false} onSave={() => {}} onCancel={() => {}} />);
    expect(screen.getByLabelText("Team id").closest("[inert]")).not.toBeNull();
    fireEvent.blur(screen.getByLabelText(/^Apns/));
    await waitFor(() => expect(screen.getByLabelText("Name within this project").closest("[inert]")).toBeNull());
    fireEvent.change(screen.getByLabelText("Name within this project"), { target: { value: "prod" } });
    fireEvent.blur(screen.getByLabelText("Name within this project"));
    await waitFor(() => expect(screen.getByLabelText("Team id").closest("[inert]")).toBeNull());
  });

  it("keeps a focused provider stage open while its field has focus", () => {
    render(<ProviderForm catalog={catalog} editing={null} submitting={false} onSave={() => {}} onCancel={() => {}} />);
    fireEvent.blur(screen.getByLabelText(/^Apns/));
    const name = screen.getByLabelText("Name within this project");
    fireEvent.change(name, { target: { value: "prod" } });
    expect(name.closest("[inert]")).toBeNull();
    fireEvent.blur(name);
    expect(name.closest("[inert]")).not.toBeNull();
  });

  it("groups provider types by channel in the form picker", () => {
    const multiChannelCatalog: ProviderType[] = [
      { type: "arkesel", channel: "sms", required_secrets: [], config_schema: { type: "object", properties: {} } },
      { type: "apns", channel: "push", required_secrets: [], config_schema: { type: "object", properties: {} } },
      { type: "expo", channel: "push", required_secrets: [], config_schema: { type: "object", properties: {} } },
      { type: "feed", channel: "in_app", required_secrets: [], config_schema: { type: "object", properties: {} } },
    ];
    render(<ProviderForm catalog={multiChannelCatalog} editing={null} submitting={false} onSave={() => {}} onCancel={() => {}} />);
    const headings = screen.getAllByRole("heading", { level: 3 }).map((heading) => heading.textContent);
    expect(headings).toEqual(["Push notifications", "Text messages (SMS)", "In-app messages"]);
    expect(screen.getByLabelText(/^Apns/)).toBeTruthy();
    expect(screen.getByLabelText(/^Arkesel/)).toBeTruthy();
  });

  it("submits schema defaults and the typed secret env var names", () => {
    const onSave = vi.fn();
    render(<ProviderForm catalog={catalog} editing={null} submitting={false} onSave={onSave} onCancel={() => {}} />);
    fireEvent.change(screen.getByLabelText("Name within this project"), { target: { value: "prod" } });
    fireEvent.change(screen.getByLabelText("Team id"), { target: { value: "ABCDE12345" } });
    fireEvent.change(screen.getByLabelText("Auth key environment variable"), { target: { value: "APNS_AUTH_KEY" } });
    fireEvent.click(screen.getByRole("button", { name: "Add delivery service" }));
    expect(onSave).toHaveBeenCalledWith({
      type: "apns",
      name: "prod",
      priority: 0,
      is_active: true,
      config: { team_id: "ABCDE12345", use_sandbox: false },
      secret_env_refs: { auth_key: "APNS_AUTH_KEY" },
    });
  });
});
