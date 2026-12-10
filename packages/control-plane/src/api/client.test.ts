// mutation sends credentials same-origin with the CSRF header attached
// login stores the returned CSRF token for later mutations
import { afterEach, describe, expect, it, vi } from "vitest";
import { createProject, login, setCsrfToken, whoami } from "./client";

function jsonResponse(status: number, payload: unknown): Response {
  return {
    status,
    ok: status >= 200 && status < 300,
    statusText: status === 200 ? "OK" : "Error",
    json: async () => payload,
  } as Response;
}

describe("api client", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    setCsrfToken(null);
  });

  it("sends credentials same-origin and attaches the CSRF header on mutations only", async () => {
    const fetchMock = vi.fn(async (..._args: unknown[]) => jsonResponse(201, { id: "1", slug: "app", name: "App" }));
    vi.stubGlobal("fetch", fetchMock);
    setCsrfToken("csrf-token-1");
    await createProject("app", "App");
    const init = (fetchMock.mock.calls[0] as unknown as [string, RequestInit])[1];
    expect(init.credentials).toBe("same-origin");
    expect((init.headers as Record<string, string>)["X-CSRF-Token"]).toBe("csrf-token-1");
    fetchMock.mockResolvedValue(jsonResponse(200, { name: "n", prefix: "p", scope: "full", csrf_token: "csrf-token-2" }) as never);
    await whoami();
    const getInit = (fetchMock.mock.calls[1] as unknown as [string, RequestInit])[1];
    expect((getInit.headers as Record<string, string>)["X-CSRF-Token"]).toBeUndefined();
  });

  it("stores the CSRF token returned by login", async () => {
    const fetchMock = vi.fn(async (..._args: unknown[]) => jsonResponse(200, { name: "n", prefix: "p", scope: "full", expires_at: "2030-01-01T00:00:00Z", csrf_token: "login-csrf" }));
    vi.stubGlobal("fetch", fetchMock);
    await login("ns_admin_example");
    fetchMock.mockResolvedValue(jsonResponse(201, { id: "1" }) as never);
    await createProject("app", "App");
    const init = (fetchMock.mock.calls[1] as unknown as [string, RequestInit])[1];
    expect((init.headers as Record<string, string>)["X-CSRF-Token"]).toBe("login-csrf");
  });
});
