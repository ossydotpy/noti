// provider form renders one field per config property and one env-var field per required secret
// provider form submits schema defaults and the typed secret env var names
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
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
