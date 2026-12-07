import assert from 'node:assert/strict'
import { NotiError } from '../src/index.js'
import { MemoryTokenStorage } from '../src/index.js'
import type { StoredTokens, TokenStorage } from '../src/index.js'

export const baseUrl = 'https://api.example.test'
export const oldAccessToken = 'ns_sat_old_access_token_value'
export const oldRefreshToken = 'ns_srt_old_refresh_token_value'
export const newAccessToken = 'ns_sat_new_access_token_value'
export const newRefreshToken = 'ns_srt_new_refresh_token_value'
export const oldPair: StoredTokens = { accessToken: oldAccessToken, refreshToken: oldRefreshToken }
export const newPair: StoredTokens = { accessToken: newAccessToken, refreshToken: newRefreshToken }

export interface RecordedCall {
  url: string
  pathname: string
  method: string
  headers: Record<string, string>
  body: string | undefined
}

function normalizeHeaders(headers: unknown): Record<string, string> {
  const normalized: Record<string, string> = {}
  if (headers === undefined || headers === null) {
    return normalized
  }
  if (headers instanceof Headers) {
    headers.forEach((value: string, key: string): void => {
      normalized[key.toLowerCase()] = value
    })
    return normalized
  }
  if (Array.isArray(headers)) {
    for (const entry of headers as Array<[string, string]>) {
      normalized[entry[0].toLowerCase()] = entry[1]
    }
    return normalized
  }
  for (const [key, value] of Object.entries(headers as Record<string, string>)) {
    normalized[key.toLowerCase()] = value
  }
  return normalized
}

export class FakeFetch {
  readonly calls: RecordedCall[] = []
  private readonly queue: Array<Response | Error>
  private readonly events: string[] | undefined

  constructor(queue: Array<Response | Error>, events?: string[]) {
    this.queue = [...queue]
    this.events = events
  }

  readonly fetch: typeof fetch = async (
    input: RequestInfo | URL,
    init?: RequestInit,
  ): Promise<Response> => {
    const url = String(input)
    const method = init?.method ?? 'GET'
    const pathname = new URL(url).pathname
    this.calls.push({
      url,
      pathname,
      method,
      headers: normalizeHeaders(init?.headers),
      body: typeof init?.body === 'string' ? init.body : undefined,
    })
    if (this.events !== undefined) {
      this.events.push(`fetch ${method} ${pathname}`)
    }
    const next = this.queue.shift()
    if (next === undefined) {
      throw new Error(`FakeFetch queue exhausted for ${method} ${url}`)
    }
    if (next instanceof Error) {
      throw next
    }
    return next
  }

  asFetch(): typeof fetch {
    return this.fetch as typeof fetch
  }

  callsTo(pathname: string): RecordedCall[] {
    return this.calls.filter((call: RecordedCall): boolean => call.pathname === pathname)
  }
}

export class RecordingTokenStorage implements TokenStorage {
  readonly savedPairs: StoredTokens[] = []
  private readonly delegate: MemoryTokenStorage
  private readonly events: string[] | undefined

  constructor(initial?: StoredTokens | null, events?: string[]) {
    this.delegate = new MemoryTokenStorage(initial ?? null)
    this.events = events
  }

  load(): Promise<StoredTokens | null> {
    return this.delegate.load()
  }

  save(pair: StoredTokens): Promise<void> {
    this.savedPairs.push({ ...pair })
    if (this.events !== undefined) {
      this.events.push('storage.save')
    }
    return this.delegate.save(pair)
  }

  clear(): Promise<void> {
    return this.delegate.clear()
  }
}

export class FakeStorage {
  readonly entries = new Map<string, string>()

  getItem(key: string): string | null {
    const value = this.entries.get(key)
    return value === undefined ? null : value
  }

  setItem(key: string, value: string): void {
    this.entries.set(key, value)
  }

  removeItem(key: string): void {
    this.entries.delete(key)
  }
}

export function jsonResponse(status: number, value: unknown): Response {
  return new Response(JSON.stringify(value), {
    status,
    headers: { 'content-type': 'application/json' },
  })
}

export function problemResponse(
  status: number,
  code: string,
  title: string,
  detail: string,
  fields?: Record<string, string>,
): Response {
  const body: Record<string, unknown> = {
    type: 'about:blank',
    title,
    status,
    detail,
    code,
  }
  if (fields !== undefined) {
    body.fields = fields
  }
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': 'application/problem+json' },
  })
}

export function textResponse(status: number, text: string): Response {
  return new Response(text, { status, headers: { 'content-type': 'text/plain' } })
}

export function sessionWireBody(pair: StoredTokens): Record<string, unknown> {
  return {
    access_token: pair.accessToken,
    refresh_token: pair.refreshToken,
    token_type: 'Bearer',
    expires_in: 900,
    subscriber_id: 'subscriber-1',
    external_id: 'user_1',
  }
}

export async function captureNotiError(promise: Promise<unknown>): Promise<NotiError> {
  try {
    await promise
  } catch (error) {
    assert.ok(error instanceof NotiError, 'expected a NotiError')
    return error as NotiError
  }
  assert.fail('expected promise to reject with NotiError')
}

export function assertErrorExcludesTokens(error: NotiError, tokens: string[]): void {
  const haystack = [error.message, error.code, error.title, error.detail, error.stack ?? ''].join('\n')
  for (const token of tokens) {
    assert.ok(!haystack.includes(token), 'error text must not contain a token value')
  }
}
