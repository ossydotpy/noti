import { NotiError } from './errors.js'
import type { Problem } from './errors.js'
import { MemoryTokenStorage } from './storage.js'
import type { StoredTokens, TokenStorage } from './storage.js'

export interface FeedItem {
  id: string
  notificationId: string
  title: string | null
  body: string | null
  data: unknown
  category: string
  actionUrl: string | null
  imageUrl: string | null
  seenAt: string | null
  readAt: string | null
  archivedAt: string | null
  expiresAt: string | null
  createdAt: string
  updatedAt: string
}

export interface TopicEntry {
  id: string
  name: string
  slug: string
  description: string | null
  isActive: boolean
  subscriberCount: number
  isSubscribed: boolean
  createdAt: string
  updatedAt: string
}

export interface FeedListOptions {
  cursor?: string
  limit?: number
  read?: boolean
}

export interface TopicsListOptions {
  cursor?: string
  limit?: number
}

export interface NotiClientOptions {
  baseUrl: string
  storage?: TokenStorage
  fetch?: typeof fetch
}

interface FeedItemWire {
  id: string
  notification: string
  title: string | null
  body: string | null
  data: unknown
  category: string
  action_url: string | null
  image_url: string | null
  seen_at: string | null
  read_at: string | null
  archived_at: string | null
  expires_at: string | null
  created_at: string
  updated_at: string
}

interface TopicWire {
  id: string
  name: string
  slug: string
  description: string | null
  is_active: boolean
  subscriber_count: number
  is_subscribed: boolean
  created_at: string
  updated_at: string
}

interface SessionWire {
  access_token: string
  refresh_token: string
}

interface PageWire<T> {
  data: T[] | null
  next_cursor: string | null
}

interface RequestSpec {
  method: string
  headers?: Record<string, string>
  body?: string
}

interface RequestResult {
  status: number
  body: unknown
}

const refreshPath = '/api/v1/in-app/sessions/refresh'

function noAccessTokenError(): NotiError {
  return new NotiError({
    status: 401,
    code: 'invalid_token',
    title: 'Unauthorized',
    detail: 'no access token available',
  })
}

function httpFallbackError(status: number): NotiError {
  return new NotiError({
    status,
    code: `http_${status}`,
    title: `HTTP ${status}`,
    detail: `HTTP ${status}`,
  })
}

function extractFields(value: unknown): Record<string, string> | undefined {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    return undefined
  }
  const fields: Record<string, string> = {}
  for (const [key, entry] of Object.entries(value)) {
    if (typeof entry === 'string') {
      fields[key] = entry
    }
  }
  return fields
}

function errorFromResponseBody(status: number, text: string): NotiError {
  let parsed: unknown = null
  try {
    parsed = JSON.parse(text) as unknown
  } catch {
    parsed = null
  }
  if (parsed !== null && typeof parsed === 'object' && !Array.isArray(parsed)) {
    const record = parsed as Record<string, unknown>
    if (typeof record.code === 'string' && typeof record.detail === 'string') {
      const fields = extractFields(record.fields)
      return new NotiError({
        status: typeof record.status === 'number' ? record.status : status,
        code: record.code,
        title: typeof record.title === 'string' ? record.title : `HTTP ${status}`,
        detail: record.detail,
        fields,
        problem: parsed as Problem,
      })
    }
  }
  return httpFallbackError(status)
}

function mapFeedItem(wire: FeedItemWire): FeedItem {
  return {
    id: wire.id,
    notificationId: wire.notification,
    title: wire.title ?? null,
    body: wire.body ?? null,
    data: wire.data,
    category: wire.category,
    actionUrl: wire.action_url ?? null,
    imageUrl: wire.image_url ?? null,
    seenAt: wire.seen_at ?? null,
    readAt: wire.read_at ?? null,
    archivedAt: wire.archived_at ?? null,
    expiresAt: wire.expires_at ?? null,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  }
}

function mapTopicEntry(wire: TopicWire): TopicEntry {
  return {
    id: wire.id,
    name: wire.name,
    slug: wire.slug,
    description: wire.description ?? null,
    isActive: wire.is_active,
    subscriberCount: wire.subscriber_count,
    isSubscribed: wire.is_subscribed,
    createdAt: wire.created_at,
    updatedAt: wire.updated_at,
  }
}

function feedPath(opts?: FeedListOptions): string {
  const params = new URLSearchParams()
  if (opts?.cursor !== undefined) {
    params.set('cursor', opts.cursor)
  }
  if (opts?.limit !== undefined) {
    params.set('limit', String(opts.limit))
  }
  if (opts?.read !== undefined) {
    params.set('read', opts.read ? 'true' : 'false')
  }
  const query = params.toString()
  return query === '' ? '/api/v1/in-app' : `/api/v1/in-app?${query}`
}

function topicsPath(opts?: TopicsListOptions): string {
  const params = new URLSearchParams()
  if (opts?.cursor !== undefined) {
    params.set('cursor', opts.cursor)
  }
  if (opts?.limit !== undefined) {
    params.set('limit', String(opts.limit))
  }
  const query = params.toString()
  return query === '' ? '/api/v1/in-app/topics' : `/api/v1/in-app/topics?${query}`
}

export class NotiClient {
  private readonly baseUrl: string
  private readonly storage: TokenStorage
  private readonly fetchFn: typeof fetch
  private currentAccessToken: string | null = null
  private currentRefreshToken: string | null = null
  private refreshInFlight: Promise<StoredTokens> | null = null

  readonly inApp: {
    feed: {
      list(opts?: FeedListOptions): Promise<{ data: FeedItem[]; nextCursor: string | null }>
    }
    unreadCount(): Promise<number>
    markRead(id: string): Promise<FeedItem>
  }

  readonly topics: {
    list(opts?: TopicsListOptions): Promise<{ data: TopicEntry[]; nextCursor: string | null }>
    subscribe(slug: string): Promise<{ alreadySubscribed: boolean }>
    unsubscribe(slug: string): Promise<void>
  }

  constructor(opts: NotiClientOptions) {
    this.baseUrl = opts.baseUrl.replace(/\/+$/, '')
    this.storage = opts.storage ?? new MemoryTokenStorage()
    this.fetchFn =
      opts.fetch ??
      ((input: RequestInfo | URL, init?: RequestInit): Promise<Response> => globalThis.fetch(input, init))
    this.inApp = {
      feed: {
        list: (listOpts?: FeedListOptions): Promise<{ data: FeedItem[]; nextCursor: string | null }> =>
          this.listFeed(listOpts),
      },
      unreadCount: (): Promise<number> => this.getUnreadCount(),
      markRead: (id: string): Promise<FeedItem> => this.markFeedItemRead(id),
    }
    this.topics = {
      list: (listOpts?: TopicsListOptions): Promise<{ data: TopicEntry[]; nextCursor: string | null }> =>
        this.listTopics(listOpts),
      subscribe: (slug: string): Promise<{ alreadySubscribed: boolean }> => this.subscribeToTopic(slug),
      unsubscribe: (slug: string): Promise<void> => this.unsubscribeFromTopic(slug),
    }
  }

  static async create(opts: NotiClientOptions): Promise<NotiClient> {
    const client = new NotiClient(opts)
    await client.restore()
    return client
  }

  get accessToken(): string | null {
    return this.currentAccessToken
  }

  async restore(): Promise<void> {
    const pair = await this.storage.load()
    this.currentAccessToken = pair === null ? null : pair.accessToken
    this.currentRefreshToken = pair === null ? null : pair.refreshToken
  }

  async setTokens(pair: StoredTokens): Promise<void> {
    await this.storage.save({ accessToken: pair.accessToken, refreshToken: pair.refreshToken })
    this.currentAccessToken = pair.accessToken
    this.currentRefreshToken = pair.refreshToken
  }

  async refresh(): Promise<StoredTokens> {
    if (this.refreshInFlight === null) {
      this.refreshInFlight = this.performRefresh().finally(() => {
        this.refreshInFlight = null
      })
    }
    return this.refreshInFlight
  }

  private async performRefresh(): Promise<StoredTokens> {
    const storedRefreshToken =
      this.currentRefreshToken ?? (await this.storage.load())?.refreshToken ?? null
    if (storedRefreshToken === null || storedRefreshToken === '') {
      throw new NotiError({
        status: 401,
        code: 'invalid_token',
        title: 'Unauthorized',
        detail: 'no refresh token stored',
      })
    }
    const result = await this.execute(
      refreshPath,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refresh_token: storedRefreshToken }),
      },
      null,
    )
    const wire = result.body as SessionWire
    const pair: StoredTokens = { accessToken: wire.access_token, refreshToken: wire.refresh_token }
    await this.storage.save({ ...pair })
    this.currentAccessToken = pair.accessToken
    this.currentRefreshToken = pair.refreshToken
    return { ...pair }
  }

  private async listFeed(opts?: FeedListOptions): Promise<{ data: FeedItem[]; nextCursor: string | null }> {
    const result = await this.satRequest(feedPath(opts), { method: 'GET' })
    const wire = result.body as PageWire<FeedItemWire>
    const items = wire.data ?? []
    return { data: items.map(mapFeedItem), nextCursor: wire.next_cursor ?? null }
  }

  private async getUnreadCount(): Promise<number> {
    const result = await this.satRequest('/api/v1/in-app/unread-count', { method: 'GET' })
    const wire = result.body as { count: number }
    return wire.count
  }

  private async markFeedItemRead(id: string): Promise<FeedItem> {
    const result = await this.satRequest(`/api/v1/in-app/${encodeURIComponent(id)}/read`, { method: 'PATCH' })
    return mapFeedItem(result.body as FeedItemWire)
  }

  private async listTopics(opts?: TopicsListOptions): Promise<{ data: TopicEntry[]; nextCursor: string | null }> {
    const result = await this.satRequest(topicsPath(opts), { method: 'GET' })
    const wire = result.body as PageWire<TopicWire>
    const items = wire.data ?? []
    return { data: items.map(mapTopicEntry), nextCursor: wire.next_cursor ?? null }
  }

  private async subscribeToTopic(slug: string): Promise<{ alreadySubscribed: boolean }> {
    const result = await this.satRequest(`/api/v1/in-app/topics/${encodeURIComponent(slug)}/subscribe`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
    })
    return { alreadySubscribed: result.status === 200 }
  }

  private async unsubscribeFromTopic(slug: string): Promise<void> {
    await this.satRequest(`/api/v1/in-app/topics/${encodeURIComponent(slug)}/unsubscribe`, { method: 'POST' })
  }

  private async satRequest(path: string, init: RequestSpec): Promise<RequestResult> {
    if (this.currentAccessToken === null) {
      throw noAccessTokenError()
    }
    try {
      return await this.execute(path, init, this.currentAccessToken)
    } catch (error) {
      if (!(error instanceof NotiError) || error.code !== 'token_expired') {
        throw error
      }
      await this.refresh()
      if (this.currentAccessToken === null) {
        throw noAccessTokenError()
      }
      return this.execute(path, init, this.currentAccessToken)
    }
  }

  private async execute(path: string, init: RequestSpec, accessToken: string | null): Promise<RequestResult> {
    const headers: Record<string, string> = { ...(init.headers ?? {}) }
    if (accessToken !== null) {
      headers.Authorization = `Bearer ${accessToken}`
    }
    let response: Response
    try {
      response = await this.fetchFn(`${this.baseUrl}${path}`, {
        method: init.method,
        headers,
        ...(init.body === undefined ? {} : { body: init.body }),
      })
    } catch (cause) {
      throw new NotiError({
        status: 0,
        code: 'network_error',
        title: 'Network Error',
        detail: 'Network request failed',
        cause,
      })
    }
    const text = await response.text()
    if (!response.ok) {
      throw errorFromResponseBody(response.status, text)
    }
    if (text === '') {
      return { status: response.status, body: null }
    }
    try {
      return { status: response.status, body: JSON.parse(text) as unknown }
    } catch {
      throw httpFallbackError(response.status)
    }
  }
}
