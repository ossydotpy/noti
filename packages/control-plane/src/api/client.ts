import type { components } from "../schema";

export type Session = components["schemas"]["SessionResponse"];
export type Whoami = components["schemas"]["WhoamiResponse"];
export type Project = components["schemas"]["ProjectResponse"];
export type Provider = components["schemas"]["ProviderResponse"];
export type Template = components["schemas"]["TemplateResponse"];
export type Topic = components["schemas"]["TopicResponse"];
export type ProjectAPIKey = components["schemas"]["ProjectAPIKeyResponse"];
export type CreatedProjectAPIKey = components["schemas"]["CreateProjectAPIKeyResponse"];
export type InstanceHealth = components["schemas"]["InstanceHealthResponse"];
export type TestSendResult = components["schemas"]["ProviderTestSendResponse"];
export type ProviderType = components["schemas"]["ProviderTypeCatalogEntry"];
export type ProviderWrite = components["schemas"]["ProviderWriteBody"];

export class ApiError extends Error {
  status: number;
  code: string;
  fields: Record<string, string>;

  constructor(status: number, code: string, message: string, fields: Record<string, string>) {
    super(message);
    this.status = status;
    this.code = code;
    this.fields = fields;
  }
}

let csrfToken: string | null = null;

export function setCsrfToken(token: string | null): void {
  csrfToken = token;
}

function isMutation(method: string): boolean {
  return method !== "GET" && method !== "HEAD" && method !== "OPTIONS";
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  if (isMutation(method) && csrfToken !== null) {
    headers["X-CSRF-Token"] = csrfToken;
  }
  const response = await fetch(path, {
    method,
    credentials: "same-origin",
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (response.status === 204) {
    return undefined as T;
  }
  const payload: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const problem = (payload ?? {}) as { detail?: string; code?: string; fields?: Record<string, string> };
    throw new ApiError(
      response.status,
      problem.code ?? "error",
      problem.detail ?? response.statusText,
      problem.fields ?? {},
    );
  }
  return payload as T;
}

export async function login(apiKey: string): Promise<Session> {
  const session = await request<Session>("POST", "/api/v1/admin/session/login", { api_key: apiKey });
  setCsrfToken(session.csrf_token);
  return session;
}

export async function logout(): Promise<void> {
  await request<void>("POST", "/api/v1/admin/session/logout", {});
}

export async function whoami(): Promise<Whoami> {
  const identity = await request<Whoami>("GET", "/api/v1/admin/session/whoami");
  if (identity.csrf_token) {
    setCsrfToken(identity.csrf_token);
  }
  return identity;
}

export async function listProjects(): Promise<Project[]> {
  const body = await request<{ data: Project[] }>("GET", "/api/v1/admin/projects");
  return body.data ?? [];
}

export async function createProject(slug: string, name: string): Promise<Project> {
  return request<Project>("POST", "/api/v1/admin/projects", { slug, name });
}

export async function getProject(slug: string): Promise<Project> {
  return request<Project>("GET", `/api/v1/admin/projects/${encodeURIComponent(slug)}`);
}

export async function updateProject(slug: string, name: string): Promise<Project> {
  return request<Project>("PATCH", `/api/v1/admin/projects/${encodeURIComponent(slug)}`, { name });
}

export async function listProviders(slug: string): Promise<Provider[]> {
  const body = await request<{ data: Provider[] }>("GET", `/api/v1/admin/projects/${encodeURIComponent(slug)}/providers`);
  return body.data ?? [];
}

export async function listProviderTypes(): Promise<ProviderType[]> {
  const body = await request<{ data: ProviderType[] }>("GET", "/api/v1/admin/provider-types");
  return body.data ?? [];
}

export async function createProvider(slug: string, provider: ProviderWrite): Promise<Provider> {
  return request<Provider>("POST", `/api/v1/admin/projects/${encodeURIComponent(slug)}/providers`, provider);
}

export async function updateProvider(slug: string, type: string, name: string, provider: ProviderWrite): Promise<Provider> {
  return request<Provider>(
    "PUT",
    `/api/v1/admin/projects/${encodeURIComponent(slug)}/providers/${encodeURIComponent(type)}/${encodeURIComponent(name)}`,
    provider,
  );
}

export async function deleteProvider(slug: string, type: string, name: string): Promise<void> {
  await request<void>(
    "DELETE",
    `/api/v1/admin/projects/${encodeURIComponent(slug)}/providers/${encodeURIComponent(type)}/${encodeURIComponent(name)}`,
  );
}

export async function testSendProvider(
  slug: string,
  type: string,
  name: string,
  body: { to: string; title?: string; body: string; data?: Record<string, string> },
): Promise<TestSendResult> {
  return request<TestSendResult>(
    "POST",
    `/api/v1/admin/projects/${encodeURIComponent(slug)}/providers/${encodeURIComponent(type)}/${encodeURIComponent(name)}/test-send`,
    body,
  );
}

export async function listTemplates(slug: string): Promise<Template[]> {
  const body = await request<{ data: Template[] }>("GET", `/api/v1/admin/projects/${encodeURIComponent(slug)}/templates`);
  return body.data ?? [];
}

export interface TemplateWrite {
  channel: string;
  description: string | null;
  content: Record<string, unknown>;
  variables: Record<string, unknown>;
}

export async function putTemplate(slug: string, name: string, template: TemplateWrite): Promise<Template> {
  return request<Template>(
    "PUT",
    `/api/v1/admin/projects/${encodeURIComponent(slug)}/templates/${encodeURIComponent(name)}`,
    template,
  );
}

export async function listTopics(slug: string): Promise<Topic[]> {
  const body = await request<{ data: Topic[] }>("GET", `/api/v1/admin/projects/${encodeURIComponent(slug)}/topics`);
  return body.data ?? [];
}

export async function createTopic(
  slug: string,
  body: { name: string; slug?: string; description?: string },
): Promise<Topic> {
  return request<Topic>("POST", `/api/v1/admin/projects/${encodeURIComponent(slug)}/topics`, body);
}

export async function updateTopic(slug: string, topicSlug: string, body: { name: string; description: string | null }): Promise<Topic> {
  return request<Topic>(
    "PATCH",
    `/api/v1/admin/projects/${encodeURIComponent(slug)}/topics/${encodeURIComponent(topicSlug)}`,
    body,
  );
}

export async function listProjectAPIKeys(slug: string): Promise<ProjectAPIKey[]> {
  const body = await request<{ data: ProjectAPIKey[] }>("GET", `/api/v1/admin/projects/${encodeURIComponent(slug)}/api-keys`);
  return body.data ?? [];
}

export async function createProjectAPIKey(slug: string, name: string, expiresInDays?: number): Promise<CreatedProjectAPIKey> {
  const body: Record<string, unknown> = { name };
  if (expiresInDays !== undefined) {
    body["expires_in_days"] = expiresInDays;
  }
  return request<CreatedProjectAPIKey>("POST", `/api/v1/admin/projects/${encodeURIComponent(slug)}/api-keys`, body);
}

export async function revokeProjectAPIKey(slug: string, prefix: string): Promise<void> {
  await request<void>(
    "DELETE",
    `/api/v1/admin/projects/${encodeURIComponent(slug)}/api-keys/${encodeURIComponent(prefix)}`,
  );
}

export async function getInstanceHealth(): Promise<InstanceHealth> {
  return request<InstanceHealth>("GET", "/api/v1/admin/instance/health");
}
