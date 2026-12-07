/*
MemoryTokenStorage load returns null before any save and a copy after save, isolated from caller mutation
LocalStorageTokenStorage save writes exactly the noti.accessToken and noti.refreshToken keys
LocalStorageTokenStorage load returns null when only one of the two keys is present
LocalStorageTokenStorage clear removes both keys
LocalStorageTokenStorage without injected storage and without global localStorage throws on first use
NotiClient setTokens through LocalStorageTokenStorage persists both keys and updates the in-memory access token
NotiClient setTokens keeps the previous in-memory access token when storage save fails
*/
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  LocalStorageTokenStorage,
  MemoryTokenStorage,
  NotiClient,
} from '../src/index.js'
import type { StoredTokens } from '../src/index.js'
import { FakeStorage, baseUrl, newPair, oldPair } from './helpers.js'

test('MemoryTokenStorage returns null before save and an isolated copy after save', async () => {
  const storage = new MemoryTokenStorage()
  assert.equal(await storage.load(), null)
  await storage.save(oldPair)
  const loaded = await storage.load()
  assert.deepEqual(loaded, oldPair)
  assert.ok(loaded !== null)
  loaded.accessToken = 'mutated-access-token'
  loaded.refreshToken = 'mutated-refresh-token'
  assert.deepEqual(await storage.load(), oldPair)
  await storage.clear()
  assert.equal(await storage.load(), null)
})

test('LocalStorageTokenStorage writes exactly the frozen keys', async () => {
  const fake = new FakeStorage()
  const storage = new LocalStorageTokenStorage(fake)
  await storage.save(oldPair)
  assert.deepEqual([...fake.entries.keys()].sort(), ['noti.accessToken', 'noti.refreshToken'])
  assert.equal(fake.entries.get('noti.accessToken'), oldPair.accessToken)
  assert.equal(fake.entries.get('noti.refreshToken'), oldPair.refreshToken)
  assert.deepEqual(await storage.load(), oldPair)
})

test('LocalStorageTokenStorage load returns null when only one key is present', async () => {
  const fake = new FakeStorage()
  const storage = new LocalStorageTokenStorage(fake)
  fake.setItem('noti.accessToken', oldPair.accessToken)
  assert.equal(await storage.load(), null)
  fake.removeItem('noti.accessToken')
  fake.setItem('noti.refreshToken', oldPair.refreshToken)
  assert.equal(await storage.load(), null)
})

test('LocalStorageTokenStorage clear removes both keys', async () => {
  const fake = new FakeStorage()
  const storage = new LocalStorageTokenStorage(fake)
  await storage.save(oldPair)
  await storage.clear()
  assert.equal(fake.entries.size, 0)
  assert.equal(await storage.load(), null)
})

test('LocalStorageTokenStorage without storage throws a clear error on first use', async () => {
  const storage = new LocalStorageTokenStorage()
  let caught: unknown = null
  try {
    await storage.load()
  } catch (error) {
    caught = error
  }
  assert.ok(caught instanceof Error)
  assert.equal((caught as Error).message, 'localStorage is not available')
})

test('NotiClient setTokens persists both localStorage keys and updates memory', async () => {
  const fake = new FakeStorage()
  const storage = new LocalStorageTokenStorage(fake)
  const client = new NotiClient({ baseUrl, storage })
  assert.equal(client.accessToken, null)
  await client.setTokens(newPair)
  assert.equal(fake.entries.get('noti.accessToken'), newPair.accessToken)
  assert.equal(fake.entries.get('noti.refreshToken'), newPair.refreshToken)
  assert.equal(client.accessToken, newPair.accessToken)
  assert.deepEqual(await storage.load(), newPair)
})

test('NotiClient setTokens keeps the previous access token when save fails', async () => {
  const failingStorage = {
    load: (): Promise<StoredTokens | null> => Promise.resolve(oldPair),
    save: (): Promise<void> => Promise.reject(new Error('storage unavailable')),
    clear: (): Promise<void> => Promise.resolve(),
  }
  const client = new NotiClient({ baseUrl, storage: failingStorage })
  await client.restore()
  assert.equal(client.accessToken, oldPair.accessToken)
  let caught: unknown = null
  try {
    await client.setTokens(newPair)
  } catch (error) {
    caught = error
  }
  assert.ok(caught instanceof Error)
  assert.equal(client.accessToken, oldPair.accessToken)
})
