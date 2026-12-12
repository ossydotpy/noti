// sms preview shows the message body under the project name and hides the push headline
// a template that sends on both channels switches between push and text previews
// an empty message body renders a placeholder instead of an empty bubble
// a text message never shows the picture link
// an in-app template previews the notification feed

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MessagePreview, type PreviewMessage } from "./MessagePreview";

function message(overrides: Partial<PreviewMessage> = {}): PreviewMessage {
  return { appName: "Acme Store", title: "Order shipped", body: "Your order is on the way.", imageUrl: "", ...overrides };
}

describe("MessagePreview", () => {
  afterEach(cleanup);

  it("shows the text message under the project name without the push headline", () => {
    render(<MessagePreview message={message()} channel="sms" />);
    expect(screen.getByText("Your order is on the way.")).toBeTruthy();
    expect(screen.getByText("Acme Store")).toBeTruthy();
    expect(screen.queryByText("Order shipped")).toBeNull();
  });

  it("switches between push and text previews for a template that sends on both channels", () => {
    render(<MessagePreview message={message()} channel="*" />);
    expect(screen.queryByText("Text Message")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Text preview" }));

    expect(screen.getByText("Text Message")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Push preview" })).toBeTruthy();
  });

  it("renders a placeholder when the message body is empty", () => {
    render(<MessagePreview message={message({ title: "", body: "" })} channel="sms" />);
    expect(screen.getByText("Your message text appears here.")).toBeTruthy();
  });

  it("previews the notification feed for an in-app template", () => {
    render(<MessagePreview message={message()} channel="in_app" />);
    expect(screen.getByText("Notifications")).toBeTruthy();
    expect(screen.getByText("Order shipped")).toBeTruthy();
    expect(screen.getByText("Your order is on the way.")).toBeTruthy();
  });

  it("keeps the picture link out of the text preview", () => {
    render(<MessagePreview message={message({ imageUrl: "https://example.com/photo.jpg" })} channel="sms" />);
    expect(screen.queryByAltText("Message image")).toBeNull();
  });
});
