import { NotiError } from "./errors.js";

export interface HttpRequestSpec {
  method: string;
  path: string;
  body?: unknown;
  headers?: Record<string, string>;
  retryable: boolean;
}

export interface HttpClientOptions {
  apiKey: string;
  baseUrl: string;
  maxRetries: number;
  fetchFn: typeof fetch;
  sleepFn: (ms: number) => Promise<void>;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export class HttpClient {
  private readonly apiKey: string;
  private readonly baseUrl: string;
  private readonly maxRetries: number;
  private readonly fetchFn: typeof fetch;
  private readonly sleepFn: (ms: number) => Promise<void>;

  constructor(opts: HttpClientOptions) {
    this.apiKey = opts.apiKey;
    this.baseUrl = opts.baseUrl;
    this.maxRetries = opts.maxRetries;
    this.fetchFn = opts.fetchFn;
    this.sleepFn = opts.sleepFn;
  }

  async request<T>(spec: HttpRequestSpec): Promise<T> {
    const headers: Record<string, string> = {
      Authorization: `Bearer ${this.apiKey}`,
    };
    if (spec.body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    if (spec.headers !== undefined) {
      Object.assign(headers, spec.headers);
    }
    const init: RequestInit = { method: spec.method, headers };
    if (spec.body !== undefined) {
      init.body = JSON.stringify(spec.body);
    }
    const retriesAllowed = spec.retryable ? this.maxRetries : 0;
    for (let attempt = 0; ; attempt += 1) {
      let response: Response;
      try {
        response = await this.fetchFn(`${this.baseUrl}${spec.path}`, init);
      } catch (cause) {
        const error = this.networkError(cause);
        if (attempt >= retriesAllowed) {
          throw error;
        }
        await this.sleepFn(this.delayFor(attempt, null));
        continue;
      }
      if (response.ok) {
        if (response.status === 204) {
          return undefined as T;
        }
        const text = await response.text();
        if (text.length === 0) {
          return undefined as T;
        }
        try {
          return JSON.parse(text) as T;
        } catch {
          throw this.errorFromBody(response.status, text);
        }
      }
      const retryAfterSeconds = this.retryAfterSeconds(response);
      const text = await response.text();
      const error = this.errorFromBody(response.status, text);
      const statusRetryable = response.status === 429 || response.status >= 500;
      if (!statusRetryable || attempt >= retriesAllowed) {
        throw error;
      }
      await this.sleepFn(this.delayFor(attempt, retryAfterSeconds));
    }
  }

  private redact(text: string): string {
    if (this.apiKey.length === 0) {
      return text;
    }
    return text.split(this.apiKey).join("[redacted]");
  }

  private networkError(cause: unknown): NotiError {
    const detail = cause instanceof Error ? cause.message : String(cause);
    return new NotiError({
      status: 0,
      code: "network_error",
      title: "Network error",
      detail: this.redact(detail),
      cause,
    });
  }

  private errorFromBody(status: number, text: string): NotiError {
    let parsed: unknown;
    try {
      parsed = JSON.parse(text) as unknown;
    } catch {
      parsed = undefined;
    }
    if (
      isRecord(parsed) &&
      typeof parsed.code === "string" &&
      typeof parsed.title === "string" &&
      typeof parsed.detail === "string" &&
      typeof parsed.status === "number"
    ) {
      const init: {
        status: number;
        code: string;
        title: string;
        detail: string;
        fields?: Record<string, string>;
        problem?: unknown;
      } = {
        status: parsed.status,
        code: this.redact(parsed.code),
        title: this.redact(parsed.title),
        detail: this.redact(parsed.detail),
        problem: parsed,
      };
      if (isRecord(parsed.fields)) {
        init.fields = parsed.fields as Record<string, string>;
      }
      return new NotiError(init);
    }
    return new NotiError({
      status,
      code: `http_${status}`,
      title: `HTTP ${status}`,
      detail: this.redact(text.slice(0, 500)),
    });
  }

  private retryAfterSeconds(response: Response): number | null {
    const raw = response.headers.get("retry-after");
    if (raw === null) {
      return null;
    }
    const trimmed = raw.trim();
    if (!/^\d+$/.test(trimmed)) {
      return null;
    }
    const seconds = Number(trimmed);
    if (!Number.isInteger(seconds)) {
      return null;
    }
    return seconds;
  }

  private delayFor(attempt: number, retryAfterSeconds: number | null): number {
    const backoff = Math.min(2000, 100 * 2 ** attempt) + Math.random() * 100;
    if (retryAfterSeconds === null) {
      return backoff;
    }
    return Math.max(backoff, retryAfterSeconds * 1000);
  }
}
