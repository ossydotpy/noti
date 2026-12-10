// preview substitutes dotted variables including numeric leaves
// preview renders missing variables as empty text
// provider config schema ignores malformed documents
// provider config values fall back to the schema default for missing booleans
// provider config payload drops empty optional strings and keeps explicit false booleans
import { describe, expect, it } from "vitest";
import { parseProviderConfigSchema, providerConfigFormValues, providerConfigPayload, renderTemplateString } from "./render";

describe("renderTemplateString", () => {
  it("substitutes dotted sample variables", () => {
    expect(renderTemplateString("Hello {{user.name}}, you have {{count}} messages", { user: { name: "Grace" }, count: 3 })).toBe("Hello Grace, you have 3 messages");
  });

  it("renders missing variables as empty text", () => {
    expect(renderTemplateString("Hi {{missing.deep}}!", {})).toBe("Hi !");
  });
});

describe("provider config schema", () => {
  it("ignores malformed documents", () => {
    expect(parseProviderConfigSchema("not a schema")).toEqual({ properties: {}, required: [] });
    expect(parseProviderConfigSchema({ properties: [], required: "team_id" })).toEqual({ properties: {}, required: [] });
  });

  it("falls back to the schema default for missing booleans", () => {
    const schema = parseProviderConfigSchema({
      required: ["team_id"],
      properties: {
        team_id: { type: "string" },
        use_fcm_v1: { type: "boolean", default: true },
        use_sandbox: { type: "boolean" },
      },
    });
    expect(providerConfigFormValues(schema, { team_id: "abc" })).toEqual({ team_id: "abc", use_fcm_v1: true, use_sandbox: false });
  });

  it("drops empty optional strings and keeps explicit false booleans", () => {
    const schema = parseProviderConfigSchema({
      required: ["team_id"],
      properties: {
        team_id: { type: "string" },
        endpoint: { type: "string" },
        use_fcm_v1: { type: "boolean", default: true },
      },
    });
    expect(providerConfigPayload(schema, { team_id: "abc", endpoint: "  ", use_fcm_v1: false })).toEqual({ team_id: "abc", use_fcm_v1: false });
  });
});
