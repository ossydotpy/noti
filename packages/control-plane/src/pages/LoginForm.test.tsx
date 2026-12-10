// login form submits the entered admin key
// login form shows the server error message
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LoginForm } from "./LoginForm";

describe("LoginForm", () => {
  it("submits the entered admin key", async () => {
    const onSubmit = vi.fn(async () => {});
    render(<LoginForm onSubmit={onSubmit} error={null} />);
    fireEvent.change(screen.getByLabelText("Your sign-in key"), { target: { value: "ns_admin_example" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(onSubmit).toHaveBeenCalledWith("ns_admin_example");
  });

  it("shows the server error message", () => {
    render(<LoginForm onSubmit={async () => {}} error="invalid admin key" />);
    expect(screen.getByRole("alert").textContent).toContain("invalid admin key");
  });
});
