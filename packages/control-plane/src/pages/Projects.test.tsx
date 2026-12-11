// send scope hides the new project control
// full scope shows the new project control

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { listProjects } from "../api/client";
import { ProjectsPage } from "./Projects";

const auth = vi.hoisted(() => ({ scope: "send" }));

vi.mock("../auth/AuthContext", () => ({
  useAuth: () => ({
    session: { name: "device", prefix: "ns_admin_abcd", scope: auth.scope, expires_at: "", csrf_token: "" },
    loading: false,
    login: vi.fn(),
    logout: vi.fn(),
  }),
}));

vi.mock("../api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../api/client")>();
  return { ...actual, listProjects: vi.fn(), createProject: vi.fn() };
});

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter>
        <ProjectsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("ProjectsPage", () => {
  beforeEach(() => {
    auth.scope = "send";
    vi.mocked(listProjects).mockResolvedValue([]);
  });

  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it("hides the new project control for a send key", async () => {
    renderPage();
    await waitFor(() => expect(vi.mocked(listProjects)).toHaveBeenCalled());
    expect(screen.queryByRole("button", { name: "New project" })).toBeNull();
  });

  it("shows the new project control for a full key", async () => {
    auth.scope = "full";
    renderPage();
    await waitFor(() => expect(screen.getByRole("button", { name: "New project" })).toBeTruthy());
  });
});
