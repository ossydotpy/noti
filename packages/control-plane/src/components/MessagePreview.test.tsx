// sms preview shows the message body under the project name and hides the push headline
// a template that sends on both channels switches between push and text previews
// an empty message body renders a placeholder instead of an empty bubble

import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { MessagePreview } from "./MessagePreview";

describe("MessagePreview", () => {
  afterEach(cleanup);

  it("shows the text message under the project name without the push headline", () => {
    render(<MessagePreview appName="Acme Store" title="Order shipped" body="Your order is on the way." imageUrl="" channel="sms" />);
    expect(screen.getByText("Your order is on the way.")).toBeTruthy();
    expect(screen.getByText("Acme Store")).toBeTruthy();
    expect(screen.queryByText("Order shipped")).toBeNull();
  });

  it("switches between push and text previews for a template that sends on both channels", () => {
    render(<MessagePreview appName="Acme Store" title="Order shipped" body="Your order is on the way." imageUrl="" channel="*" />);
    expect(screen.queryByText("Text Message")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Text message" }));

    expect(screen.getByText("Text Message")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Push notification" })).toBeTruthy();
  });

  it("renders a placeholder when the message body is empty", () => {
    render(<MessagePreview appName="Acme Store" title="" body="" imageUrl="" channel="sms" />);
    expect(screen.getByText("Your message text appears here.")).toBeTruthy();
  });
});
