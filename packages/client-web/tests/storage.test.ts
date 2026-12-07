/*
LocalStorageTokenStorage save writes exactly the noti.accessToken and noti.refreshToken keys
LocalStorageTokenStorage load returns null when only one of the two keys is present
LocalStorageTokenStorage clear removes both keys
LocalStorageTokenStorage without injected storage and without global localStorage throws on first use
NotiClient setTokens keeps the previous in-memory access token when storage save fails
*/
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { LocalStorageTokenStorage, NotiClient } from '../src/index.js'
import type { StoredTokens } from '../src/index.js'
import { FakeStorage, baseUrl, newPair, oldPair } from './helpers.js'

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
