// an unknown channel falls back to both channels
// a channel badge names where the message goes in plain words
// in-app is a template channel with its own preview

import { describe, expect, it } from "vitest";
import { channelBadgeLabel, channelFrom } from "./templateChannel";

describe("channelFrom", () => {
  it("falls back to both channels for an unknown value", () => {
    expect(channelFrom("push")).toBe("push");
    expect(channelFrom("sms")).toBe("sms");
    expect(channelFrom("in_app")).toBe("in_app");
    expect(channelFrom("*")).toBe("*");
    expect(channelFrom("email")).toBe("*");
  });
});

describe("channelBadgeLabel", () => {
  it("names where the message goes in plain words", () => {
    expect(channelBadgeLabel("push")).toBe("Push");
    expect(channelBadgeLabel("sms")).toBe("Text message");
    expect(channelBadgeLabel("in_app")).toBe("In-app");
    expect(channelBadgeLabel("*")).toBe("All channels");
  });
});
