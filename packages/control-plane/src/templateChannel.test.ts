// an unknown channel falls back to both channels
// a channel badge names where the message goes in plain words

import { describe, expect, it } from "vitest";
import { channelFrom, channelLabel } from "./templateChannel";

describe("channelFrom", () => {
  it("falls back to both channels for an unknown value", () => {
    expect(channelFrom("push")).toBe("push");
    expect(channelFrom("sms")).toBe("sms");
    expect(channelFrom("*")).toBe("*");
    expect(channelFrom("email")).toBe("*");
  });
});

describe("channelLabel", () => {
  it("names where the message goes in plain words", () => {
    expect(channelLabel("push")).toBe("Push");
    expect(channelLabel("sms")).toBe("Text");
    expect(channelLabel("*")).toBe("Push + text");
  });
});
