/*
create loads a stored pair into memory with zero network calls
restore loads a stored pair into memory with zero network calls
empty storage yields a null access token and local invalid_token errors with zero fetch calls
feed list maps wire fields to camelCase and serializes cursor limit and read query parameters
feed list omits undefined query parameters
unreadCount parses the wire count
markRead sends PATCH with the bearer token and maps the returned item
topics list maps wire fields to camelCase and serializes cursor and limit
topics subscribe maps 201 to alreadySubscribed false and sends an empty JSON object body
topics subscribe maps 200 to alreadySubscribed true
topics unsubscribe resolves on 200 and propagates the not_subscribed problem code on 404
problem responses preserve status code title detail fields and the raw problem object
non-JSON error responses map to http status codes
network failures map to network_error with the original cause
thrown errors never contain access or refresh token values
*/
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { MemoryTokenStorage, NotiClient } from '../src/index.js'
import {
  FakeFetch,
  assertErrorExcludesTokens,
  baseUrl,
  captureNotiError,
  jsonResponse,
  newPair,
  oldPair,
  problemResponse,
  textResponse,
} from './helpers.js'

const feedWireItem = {
  id: 'feed-item-1',
  notification: 'notification-1',
  title: 'Hello',
  body: 'World',
  data: { deep: [1, 2] },
  category: 'info',
  action_url: 'https://example.test/open',
  image_url: 'https://example.test/image.png',
  seen_at: '2026-01-01T01:00:00Z',
  read_at: null,
  archived_at: null,
  expires_at: '2027-01-01T00:00:00Z',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T01:00:00Z',
}

const feedMappedItem = {
  id: 'feed-item-1',
  notificationId: 'notification-1',
  title: 'Hello',
  body: 'World',
  data: { deep: [1, 2] },
  category: 'info',
  actionUrl: 'https://example.test/open',
  imageUrl: 'https://example.test/image.png',
  seenAt: '2026-01-01T01:00:00Z',
  readAt: null,
  archivedAt: null,
  expiresAt: '2027-01-01T00:00:00Z',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T01:00:00Z',
}

async function clientWithOldPair(queue: Array<Response | Error>): Promise<{ client: NotiClient; fetch: FakeFetch }> {
  const fakeFetch = new FakeFetch(queue)
  const client = await NotiClient.create({
    baseUrl,
    storage: new MemoryTokenStorage(oldPair),
    fetch: fakeFetch.asFetch(),
  })
  return { client, fetch: fakeFetch }
}

test('create loads a stored pair into memory with zero network calls', async () => {
  const { client, fetch } = await clientWithOldPair([])
  assert.equal(client.accessToken, oldPair.accessToken)
  assert.equal(fetch.calls.length, 0)
})

test('restore loads a stored pair into memory with zero network calls', async () => {
  const fakeFetch = new FakeFetch([])
  const client = new NotiClient({
    baseUrl,
    storage: new MemoryTokenStorage(oldPair),
    fetch: fakeFetch.asFetch(),
  })
  assert.equal(client.accessToken, null)
  await client.restore()
  assert.equal(client.accessToken, oldPair.accessToken)
  assert.equal(fakeFetch.calls.length, 0)
})

test('empty storage yields null token and local invalid_token with zero fetch calls', async () => {
  const fakeFetch = new FakeFetch([])
  const client = await NotiClient.create({
    baseUrl,
    storage: new MemoryTokenStorage(),
    fetch: fakeFetch.asFetch(),
  })
  assert.equal(client.accessToken, null)
  const error = await captureNotiError(client.inApp.feed.list())
  assert.equal(error.status, 401)
  assert.equal(error.code, 'invalid_token')
  assert.equal(error.title, 'Unauthorized')
  assert.equal(error.detail, 'no access token available')
  assert.equal(error.message, 'no access token available')
  assert.equal(fakeFetch.calls.length, 0)
})

test('feed list maps wire fields and serializes cursor limit and read', async () => {
  const { client, fetch } = await clientWithOldPair([
    jsonResponse(200, { data: [feedWireItem], next_cursor: 'cursor-2' }),
  ])
  const page = await client.inApp.feed.list({ cursor: 'cursor-1', limit: 10, read: false })
  assert.deepEqual(page, { data: [feedMappedItem], nextCursor: 'cursor-2' })
  assert.equal(fetch.calls.length, 1)
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(call.method, 'GET')
  const url = new URL(call.url)
  assert.equal(url.pathname, '/api/v1/in-app')
  assert.equal(url.searchParams.get('cursor'), 'cursor-1')
  assert.equal(url.searchParams.get('limit'), '10')
  assert.equal(url.searchParams.get('read'), 'false')
  assert.equal(call.headers.authorization, `Bearer ${oldPair.accessToken}`)
})

test('feed list omits undefined query parameters and maps null fields', async () => {
  const sparseWireItem = {
    ...feedWireItem,
    title: null,
    body: null,
    data: null,
    action_url: null,
    image_url: null,
    seen_at: null,
    expires_at: null,
  }
  const { client, fetch } = await clientWithOldPair([
    jsonResponse(200, { data: [sparseWireItem], next_cursor: null }),
  ])
  const page = await client.inApp.feed.list()
  assert.equal(page.nextCursor, null)
  assert.equal(page.data.length, 1)
  const mapped = page.data[0]
  assert.ok(mapped !== undefined)
  assert.equal(mapped.title, null)
  assert.equal(mapped.body, null)
  assert.equal(mapped.data, null)
  assert.equal(mapped.actionUrl, null)
  assert.equal(mapped.imageUrl, null)
  assert.equal(mapped.seenAt, null)
  assert.equal(mapped.expiresAt, null)
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(new URL(call.url).search, '')
})

test('unreadCount parses the wire count', async () => {
  const { client, fetch } = await clientWithOldPair([jsonResponse(200, { count: 7 })])
  assert.equal(await client.inApp.unreadCount(), 7)
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(call.method, 'GET')
  assert.equal(call.pathname, '/api/v1/in-app/unread-count')
  assert.equal(call.headers.authorization, `Bearer ${oldPair.accessToken}`)
})

test('markRead sends PATCH with the bearer token and maps the item', async () => {
  const { client, fetch } = await clientWithOldPair([jsonResponse(200, feedWireItem)])
  const item = await client.inApp.markRead('feed-item-1')
  assert.deepEqual(item, feedMappedItem)
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(call.method, 'PATCH')
  assert.equal(call.pathname, '/api/v1/in-app/feed-item-1/read')
  assert.equal(call.headers.authorization, `Bearer ${oldPair.accessToken}`)
})

test('topics list maps wire fields and serializes cursor and limit', async () => {
  const wireTopic = {
    id: 'topic-1',
    name: 'Announcements',
    slug: 'announcements',
    description: null,
    is_active: true,
    subscriber_count: 42,
    is_subscribed: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  }
  const { client, fetch } = await clientWithOldPair([
    jsonResponse(200, { data: [wireTopic], next_cursor: 'topic-cursor-2' }),
  ])
  const page = await client.topics.list({ cursor: 'topic-cursor-1', limit: 5 })
  assert.deepEqual(page, {
    data: [
      {
        id: 'topic-1',
        name: 'Announcements',
        slug: 'announcements',
        description: null,
        isActive: true,
        subscriberCount: 42,
        isSubscribed: true,
        createdAt: '2026-01-01T00:00:00Z',
        updatedAt: '2026-01-02T00:00:00Z',
      },
    ],
    nextCursor: 'topic-cursor-2',
  })
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  const url = new URL(call.url)
  assert.equal(url.pathname, '/api/v1/in-app/topics')
  assert.equal(url.searchParams.get('cursor'), 'topic-cursor-1')
  assert.equal(url.searchParams.get('limit'), '5')
})

test('topics subscribe maps 201 to alreadySubscribed false with an empty JSON body', async () => {
  const { client, fetch } = await clientWithOldPair([
    jsonResponse(201, { detail: 'Subscribed successfully.', topic: 'announcements', subscriber: 'user_1' }),
  ])
  const result = await client.topics.subscribe('announcements')
  assert.deepEqual(result, { alreadySubscribed: false })
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(call.method, 'POST')
  assert.equal(call.pathname, '/api/v1/in-app/topics/announcements/subscribe')
  assert.equal(call.body, '{}')
  assert.equal(call.headers['content-type'], 'application/json')
  assert.equal(call.headers.authorization, `Bearer ${oldPair.accessToken}`)
})

test('topics subscribe maps 200 to alreadySubscribed true', async () => {
  const { client, fetch } = await clientWithOldPair([
    jsonResponse(200, { detail: 'Already subscribed to this topic.' }),
  ])
  const result = await client.topics.subscribe('announcements')
  assert.deepEqual(result, { alreadySubscribed: true })
  assert.equal(fetch.calls.length, 1)
})

test('topics unsubscribe resolves on 200', async () => {
  const { client, fetch } = await clientWithOldPair([
    jsonResponse(200, { detail: 'Unsubscribed successfully.', topic: 'announcements', subscriber: 'user_1' }),
  ])
  await client.topics.unsubscribe('announcements')
  const call = fetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(call.method, 'POST')
  assert.equal(call.pathname, '/api/v1/in-app/topics/announcements/unsubscribe')
})

test('topics unsubscribe propagates the not_subscribed problem code', async () => {
  const { client } = await clientWithOldPair([
    problemResponse(404, 'not_subscribed', 'Not Found', 'not subscribed to this topic'),
  ])
  const error = await captureNotiError(client.topics.unsubscribe('announcements'))
  assert.equal(error.status, 404)
  assert.equal(error.code, 'not_subscribed')
  assert.equal(error.detail, 'not subscribed to this topic')
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken])
})

test('problem responses preserve status code title detail fields and raw problem', async () => {
  const { client } = await clientWithOldPair([
    problemResponse(422, 'validation_failed', 'Validation Failed', 'invalid feed query', {
      limit: 'limit must be an integer between 1 and 100',
    }),
  ])
  const error = await captureNotiError(client.inApp.feed.list())
  assert.equal(error.status, 422)
  assert.equal(error.code, 'validation_failed')
  assert.equal(error.title, 'Validation Failed')
  assert.equal(error.detail, 'invalid feed query')
  assert.equal(error.message, 'invalid feed query')
  assert.deepEqual(error.fields, { limit: 'limit must be an integer between 1 and 100' })
  assert.deepEqual(error.problem, {
    type: 'about:blank',
    title: 'Validation Failed',
    status: 422,
    detail: 'invalid feed query',
    code: 'validation_failed',
    fields: { limit: 'limit must be an integer between 1 and 100' },
  })
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken])
})

test('non-JSON error responses map to http status codes', async () => {
  const { client } = await clientWithOldPair([textResponse(500, 'internal boom')])
  const error = await captureNotiError(client.inApp.unreadCount())
  assert.equal(error.status, 500)
  assert.equal(error.code, 'http_500')
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken])
})

test('network failures map to network_error with the original cause', async () => {
  const failure = new Error('socket hang up')
  const { client, fetch } = await clientWithOldPair([failure])
  const error = await captureNotiError(client.inApp.feed.list())
  assert.equal(error.code, 'network_error')
  assert.equal(error.status, 0)
  assert.equal(error.cause, failure)
  assert.equal(fetch.calls.length, 1)
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken, newPair.accessToken])
})
