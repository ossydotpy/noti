/*
token_expired triggers exactly one refresh and one retry carrying the new access token
the refreshed pair is saved to storage before the retry request fires
a second token_expired after the retry is final and never triggers a second refresh
invalid_token never triggers a refresh attempt
a failed refresh inside a request surfaces the refresh error and leaves storage and memory untouched
public refresh without a stored refresh token fails locally with zero fetch calls
public refresh success persists the new pair updates memory returns the pair and sends no authorization header
public refresh failure leaves storage and memory untouched
thrown refresh errors never contain access or refresh token values
concurrent token_expired responses each rotate the refresh token and all but one of the retries fail
concurrent public refresh calls each rotate the refresh token
a refresh after a shared refresh settles reuses the settled result instead of rotating again
a failed shared refresh is replayed to a later caller instead of rotating again
*/
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { NotiClient } from '../src/index.js'
import {
  FakeFetch,
  RecordingTokenStorage,
  assertErrorExcludesTokens,
  baseUrl,
  captureNotiError,
  jsonResponse,
  newPair,
  oldPair,
  problemResponse,
  sessionWireBody,
} from './helpers.js'

const feedWireItem = {
  id: 'feed-item-1',
  notification: 'notification-1',
  title: 'Hello',
  body: 'World',
  data: {},
  category: 'info',
  action_url: null,
  image_url: null,
  seen_at: null,
  read_at: null,
  archived_at: null,
  expires_at: null,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T01:00:00Z',
}

function tokenExpiredResponse(): Response {
  return problemResponse(401, 'token_expired', 'Unauthorized', 'access token expired')
}

test('token_expired triggers one refresh and one retry with the new access token', async () => {
  const events: string[] = []
  const storage = new RecordingTokenStorage(oldPair, events)
  const fakeFetch = new FakeFetch(
    [
      tokenExpiredResponse(),
      jsonResponse(200, sessionWireBody(newPair)),
      jsonResponse(200, { data: [feedWireItem], next_cursor: null }),
    ],
    events,
  )
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const page = await client.inApp.feed.list()
  assert.equal(page.data.length, 1)
  assert.equal(fakeFetch.calls.length, 3)
  assert.deepEqual(
    fakeFetch.calls.map((call) => `${call.method} ${call.pathname}`),
    ['GET /api/v1/in-app', 'POST /api/v1/in-app/sessions/refresh', 'GET /api/v1/in-app'],
  )
  assert.equal(fakeFetch.calls[0]?.headers.authorization, `Bearer ${oldPair.accessToken}`)
  assert.equal(fakeFetch.calls[1]?.headers.authorization, undefined)
  assert.deepEqual(JSON.parse(fakeFetch.calls[1]?.body ?? '{}'), { refresh_token: oldPair.refreshToken })
  assert.equal(fakeFetch.calls[2]?.headers.authorization, `Bearer ${newPair.accessToken}`)
  assert.equal(client.accessToken, newPair.accessToken)
  assert.deepEqual(await storage.load(), newPair)
  assertErrorFreeOfTokens(page)
})

test('the refreshed pair is saved to storage before the retry fires', async () => {
  const events: string[] = []
  const storage = new RecordingTokenStorage(oldPair, events)
  const fakeFetch = new FakeFetch(
    [
      tokenExpiredResponse(),
      jsonResponse(200, sessionWireBody(newPair)),
      jsonResponse(200, { count: 3 }),
    ],
    events,
  )
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  assert.equal(await client.inApp.unreadCount(), 3)
  assert.deepEqual(storage.savedPairs, [newPair])
  assert.deepEqual(events, [
    'fetch GET /api/v1/in-app/unread-count',
    'fetch POST /api/v1/in-app/sessions/refresh',
    'storage.save',
    'fetch GET /api/v1/in-app/unread-count',
  ])
})

test('a second token_expired is final and never triggers a second refresh', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([
    tokenExpiredResponse(),
    jsonResponse(200, sessionWireBody(newPair)),
    tokenExpiredResponse(),
  ])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const error = await captureNotiError(client.inApp.feed.list())
  assert.equal(error.code, 'token_expired')
  assert.equal(error.status, 401)
  assert.equal(error.detail, 'access token expired')
  assert.equal(fakeFetch.calls.length, 3)
  assert.equal(fakeFetch.callsTo('/api/v1/in-app/sessions/refresh').length, 1)
  assert.deepEqual(await storage.load(), newPair)
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken, newPair.accessToken, newPair.refreshToken])
})

test('invalid_token never triggers a refresh attempt', async () => {
  const fakeFetch = new FakeFetch([
    problemResponse(401, 'invalid_token', 'Unauthorized', 'access token is invalid'),
  ])
  const client = await NotiClient.create({
    baseUrl,
    storage: new RecordingTokenStorage(oldPair),
    fetch: fakeFetch.asFetch(),
  })
  const error = await captureNotiError(client.inApp.feed.list())
  assert.equal(error.code, 'invalid_token')
  assert.equal(error.detail, 'access token is invalid')
  assert.equal(fakeFetch.calls.length, 1)
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken])
})

test('a failed refresh surfaces the refresh error and leaves storage and memory untouched', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([
    tokenExpiredResponse(),
    problemResponse(401, 'invalid_token', 'Unauthorized', 'invalid refresh token'),
  ])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const error = await captureNotiError(client.inApp.feed.list())
  assert.equal(error.code, 'invalid_token')
  assert.equal(error.detail, 'invalid refresh token')
  assert.equal(fakeFetch.calls.length, 2)
  assert.deepEqual(await storage.load(), oldPair)
  assert.equal(client.accessToken, oldPair.accessToken)
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken, newPair.accessToken, newPair.refreshToken])
})

test('public refresh without a stored refresh token fails locally with zero fetch calls', async () => {
  const fakeFetch = new FakeFetch([])
  const client = await NotiClient.create({
    baseUrl,
    storage: new RecordingTokenStorage(null),
    fetch: fakeFetch.asFetch(),
  })
  const error = await captureNotiError(client.refresh())
  assert.equal(error.status, 401)
  assert.equal(error.code, 'invalid_token')
  assert.equal(error.title, 'Unauthorized')
  assert.equal(error.detail, 'no refresh token stored')
  assert.equal(fakeFetch.calls.length, 0)
})

test('public refresh success persists the pair updates memory and sends no authorization header', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([jsonResponse(200, sessionWireBody(newPair))])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const pair = await client.refresh()
  assert.deepEqual(pair, newPair)
  assert.deepEqual(await storage.load(), newPair)
  assert.equal(client.accessToken, newPair.accessToken)
  assert.equal(fakeFetch.calls.length, 1)
  const call = fakeFetch.calls[0]
  assert.ok(call !== undefined)
  assert.equal(call.method, 'POST')
  assert.equal(call.pathname, '/api/v1/in-app/sessions/refresh')
  assert.equal(call.headers.authorization, undefined)
  assert.equal(call.headers['content-type'], 'application/json')
  assert.deepEqual(JSON.parse(call.body ?? '{}'), { refresh_token: oldPair.refreshToken })
})

test('public refresh failure leaves storage and memory untouched', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([
    problemResponse(401, 'invalid_token', 'Unauthorized', 'invalid refresh token'),
  ])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const error = await captureNotiError(client.refresh())
  assert.equal(error.code, 'invalid_token')
  assert.deepEqual(await storage.load(), oldPair)
  assert.equal(client.accessToken, oldPair.accessToken)
  assert.deepEqual(storage.savedPairs, [])
  assertErrorExcludesTokens(error, [oldPair.accessToken, oldPair.refreshToken])
})

function assertErrorFreeOfTokens(page: { data: unknown[] }): void {
  const serialized = JSON.stringify(page)
  assert.ok(!serialized.includes(oldPair.accessToken))
  assert.ok(!serialized.includes(newPair.accessToken))
}

test('concurrent token_expired responses share one refresh and every retry uses the new access token', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([
    tokenExpiredResponse(),
    tokenExpiredResponse(),
    tokenExpiredResponse(),
    jsonResponse(200, sessionWireBody(newPair)),
    jsonResponse(200, { data: [feedWireItem], next_cursor: null }),
    jsonResponse(200, { count: 3 }),
    jsonResponse(200, { data: [feedWireItem], next_cursor: null }),
  ])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const [page, count, pageAgain] = await Promise.all([
    client.inApp.feed.list(),
    client.inApp.unreadCount(),
    client.inApp.feed.list(),
  ])
  assert.equal(page.data.length, 1)
  assert.equal(pageAgain.data.length, 1)
  assert.equal(count, 3)
  assert.equal(fakeFetch.calls.length, 7)
  assert.equal(fakeFetch.callsTo('/api/v1/in-app/sessions/refresh').length, 1)
  const retries = fakeFetch.calls.slice(4)
  assert.equal(retries.length, 3)
  for (const retry of retries) {
    assert.equal(retry.headers.authorization, `Bearer ${newPair.accessToken}`)
  }
  assert.deepEqual(storage.savedPairs, [newPair])
})

test('concurrent public refresh calls share one rotation and resolve to the same pair', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([jsonResponse(200, sessionWireBody(newPair))])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const pairs = await Promise.all([client.refresh(), client.refresh(), client.refresh()])
  assert.deepEqual(pairs, [newPair, newPair, newPair])
  assert.equal(fakeFetch.callsTo('/api/v1/in-app/sessions/refresh').length, 1)
  assert.deepEqual(storage.savedPairs, [newPair])
})

test('a refresh after a shared refresh settles rotates again with the current refresh token', async () => {
  const rotatedPair = {
    accessToken: 'ns_sat_rotated_access_token_value',
    refreshToken: 'ns_srt_rotated_refresh_token_value',
  }
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([
    jsonResponse(200, sessionWireBody(newPair)),
    jsonResponse(200, sessionWireBody(rotatedPair)),
  ])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  await Promise.all([client.refresh(), client.refresh()])
  const pair = await client.refresh()
  assert.deepEqual(pair, rotatedPair)
  assert.equal(fakeFetch.callsTo('/api/v1/in-app/sessions/refresh').length, 2)
  const secondCall = fakeFetch.callsTo('/api/v1/in-app/sessions/refresh')[1]
  assert.deepEqual(JSON.parse(secondCall?.body ?? '{}'), { refresh_token: newPair.refreshToken })
})

test('a failed shared refresh rejects every caller once and a later refresh retries the rotation', async () => {
  const storage = new RecordingTokenStorage(oldPair)
  const fakeFetch = new FakeFetch([
    problemResponse(401, 'invalid_token', 'Unauthorized', 'invalid refresh token'),
    jsonResponse(200, sessionWireBody(newPair)),
  ])
  const client = await NotiClient.create({ baseUrl, storage, fetch: fakeFetch.asFetch() })
  const settled = await Promise.allSettled([client.refresh(), client.refresh(), client.refresh()])
  assert.equal(fakeFetch.callsTo('/api/v1/in-app/sessions/refresh').length, 1)
  for (const result of settled) {
    assert.equal(result.status, 'rejected')
    if (result.status === 'rejected') {
      assert.ok(result.reason instanceof Error)
      assert.equal((result.reason as { code?: unknown }).code, 'invalid_token')
    }
  }
  const pair = await client.refresh()
  assert.deepEqual(pair, newPair)
  assert.equal(fakeFetch.callsTo('/api/v1/in-app/sessions/refresh').length, 2)
  assert.deepEqual(await storage.load(), newPair)
})
