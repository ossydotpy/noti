import { LocalStorageTokenStorage, MemoryTokenStorage, NotiClient, NotiError } from '../src/index.js'
import type { StoredTokens } from '../src/index.js'

export async function gettingStartedWithDefaultStorage(): Promise<number> {
  const client = await NotiClient.create({
    baseUrl: 'https://api.example.test',
    storage: new LocalStorageTokenStorage(),
  })
  return client.inApp.unreadCount()
}

export async function gettingStartedWithServerHandoffPair(handedOffPair: StoredTokens): Promise<void> {
  const client = new NotiClient({
    baseUrl: 'https://api.example.test',
    storage: new MemoryTokenStorage(),
  })
  await client.setTokens(handedOffPair)
  const page = await client.inApp.feed.list({ limit: 20, read: false })
  for (const item of page.data) {
    if (item.readAt === null) {
      await client.inApp.markRead(item.id)
    }
  }
  const topics = await client.topics.list()
  for (const topic of topics.data) {
    if (!topic.isSubscribed) {
      await client.topics.subscribe(topic.slug)
    }
  }
}

export async function gettingStartedWithErrorBranching(): Promise<void> {
  const client = await NotiClient.create({ baseUrl: 'https://api.example.test' })
  try {
    await client.topics.unsubscribe('announcements')
  } catch (error) {
    if (error instanceof NotiError && error.code === 'not_subscribed') {
      return
    }
    if (error instanceof NotiError && error.code === 'token_expired') {
      await client.refresh()
      return
    }
    throw error
  }
}
