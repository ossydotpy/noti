// placeholders ignore subscriber fields, repeated blanks, and empty paths
// flattening keeps nested variable paths and turns scalar leaves into text
// saving fills used blanks, removes cleared ones, and keeps unused variables intact
// an unchanged number or boolean keeps its type instead of becoming text
// a blank label uses its last path segment in readable words

import { describe, expect, it } from "vitest";
import { flattenTemplateVariables, mergeTemplateVariables, templateVariableLabel, templateVariablePaths } from "./templateVariables";

describe("templateVariablePaths", () => {
  it("ignores subscriber fields, repeated blanks, and empty paths", () => {
    expect(
      templateVariablePaths([
        "Hi {{subscriber.first_name}}, order {{ order_id }} is ready",
        "{{order_id}} {{}} {{subscriber.email}}",
      ]),
    ).toEqual(["order_id"]);
  });
});

describe("flattenTemplateVariables", () => {
  it("keeps nested paths and turns scalar leaves into text", () => {
    expect(flattenTemplateVariables({ order: { id: 42, note: "packed" }, coupon: true, ignored: null, list: ["x"] })).toEqual({
      "order.id": "42",
      "order.note": "packed",
      coupon: "true",
    });
  });
});

describe("mergeTemplateVariables", () => {
  it("fills used blanks, removes cleared ones, and keeps unused variables intact", () => {
    expect(
      mergeTemplateVariables(
        { customer: { name: "Ada", tier: "gold" }, legacy: "kept", order: { id: "3", note: "gift" } },
        ["customer.name", "order.id"],
        { "customer.name": "Grace", "order.id": "  " },
      ),
    ).toEqual({ customer: { name: "Grace", tier: "gold" }, legacy: "kept", order: { note: "gift" } });
  });

  it("keeps the type of an unchanged number or boolean", () => {
    expect(mergeTemplateVariables({ count: 3, urgent: true }, ["count", "urgent", "note"], { count: "3", urgent: "true", note: "hello" })).toEqual({
      count: 3,
      urgent: true,
      note: "hello",
    });
  });
});

describe("templateVariableLabel", () => {
  it("turns the last path segment into a readable label", () => {
    expect(templateVariableLabel("order.shipping_date")).toBe("Shipping date");
    expect(templateVariableLabel("first-name")).toBe("First name");
  });
});
