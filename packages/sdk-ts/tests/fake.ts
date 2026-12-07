export interface RecordedRequest {
  url: string;
  init: RequestInit | undefined;
}

export type FakeStep = () => Response;

export const apiKey = "test-api-key-secret-123";
export const baseUrl = "https://api.example.test";

export function createFakeFetch(steps: FakeStep[]): { fetchFn: typeof fetch; requests: RecordedRequest[] } {
  const requests: RecordedRequest[] = [];
  let index = 0;
  const fetchFn = (async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    requests.push({ url: String(input), init });
    const step = steps[index];
    index += 1;
    if (step === undefined) {
      throw new Error("fake fetch exhausted");
    }
    return step();
  }) as typeof fetch;
  return { fetchFn, requests };
}

export function jsonStep(body: unknown, status = 200, headers: Record<string, string> = {}): FakeStep {
  return () =>
    new Response(JSON.stringify(body), {
      status,
      headers: { "content-type": "application/json", ...headers },
    });
}

export function textStep(body: string, status: number, headers: Record<string, string> = {}): FakeStep {
  return () => new Response(body.length === 0 ? null : body, { status, headers });
}

export function throwingStep(error: Error): FakeStep {
  return () => {
    throw error;
  };
}

export function createSleepRecorder(): { sleep: (ms: number) => Promise<void>; delays: number[] } {
  const delays: number[] = [];
  const sleep = async (ms: number): Promise<void> => {
    delays.push(ms);
  };
  return { sleep, delays };
}

export function headersOf(request: RecordedRequest): Record<string, string> {
  return (request.init?.headers ?? {}) as Record<string, string>;
}

export function bodyOf(request: RecordedRequest): Record<string, unknown> {
  return JSON.parse(String(request.init?.body)) as Record<string, unknown>;
}

export async function captureError(promise: Promise<unknown>): Promise<unknown> {
  try {
    await promise;
  } catch (error) {
    return error;
  }
  throw new Error("expected promise to reject");
}

export function subscriberWire(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: "sub-1",
    project_id: "proj-1",
    external_id: "user_123",
    first_name: "Ada",
    last_name: "Lovelace",
    email: "ada@example.test",
    phone_number: "+10000000000",
    timezone: "Europe/London",
    locale: "en-GB",
    data: { tier: "gold" },
    is_active: true,
    archived_at: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
    ...overrides,
  };
}

export function deviceWire(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: "dev-1",
    project_id: "proj-1",
    subscriber_id: "sub-1",
    push_token: "push-token-1",
    platform: "ios",
    failure_count: 2,
    is_active: true,
    archived_at: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
    ...overrides,
  };
}

export function notificationWire(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: "notif-1",
    project_id: "proj-1",
    subscriber_id: "sub-1",
    channels: ["push", "in_app"],
    priority: "normal",
    status: "pending",
    fallback_to_sms: false,
    title: "Hello",
    body: "Body text",
    data_payload: { deep: true },
    image_url: null,
    template_id: null,
    scheduled_at: null,
    completed_at: null,
    delivery_count: 2,
    success_count: 1,
    failure_count: 0,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
    ...overrides,
  };
}

export function deliveryWire(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: "del-1",
    project_id: "proj-1",
    notification_id: "notif-1",
    subscriber_id: "sub-1",
    device_id: "dev-1",
    channel: "push",
    target_address: "push-token-1",
    status: "sent",
    provider_id: null,
    provider_msg_id: "msg-1",
    error_code: null,
    error_message: null,
    retry_count: 1,
    sent_at: "2026-01-01T01:00:00Z",
    delivered_at: null,
    failed_at: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
    ...overrides,
  };
}

export function sessionWire(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    access_token: "access-1",
    refresh_token: "refresh-1",
    token_type: "Bearer",
    expires_in: 3600,
    subscriber_id: "sub-1",
    external_id: "user_123",
    ...overrides,
  };
}
