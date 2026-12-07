export interface StoredTokens {
  accessToken: string
  refreshToken: string
}

export interface TokenStorage {
  load(): Promise<StoredTokens | null>
  save(pair: StoredTokens): Promise<void>
  clear(): Promise<void>
}

export interface StorageLike {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

const accessTokenKey = 'noti.accessToken'
const refreshTokenKey = 'noti.refreshToken'

export class MemoryTokenStorage implements TokenStorage {
  private tokens: StoredTokens | null

  constructor(initial?: StoredTokens | null) {
    this.tokens = initial === undefined || initial === null ? null : { ...initial }
  }

  load(): Promise<StoredTokens | null> {
    return Promise.resolve(this.tokens === null ? null : { ...this.tokens })
  }

  save(pair: StoredTokens): Promise<void> {
    this.tokens = { accessToken: pair.accessToken, refreshToken: pair.refreshToken }
    return Promise.resolve()
  }

  clear(): Promise<void> {
    this.tokens = null
    return Promise.resolve()
  }
}

export class LocalStorageTokenStorage implements TokenStorage {
  private readonly storage: StorageLike | undefined

  constructor(storage?: StorageLike) {
    this.storage = storage
  }

  load(): Promise<StoredTokens | null> {
    const storage = this.resolveStorage()
    const accessToken = storage.getItem(accessTokenKey)
    const refreshToken = storage.getItem(refreshTokenKey)
    if (accessToken === null || accessToken === '' || refreshToken === null || refreshToken === '') {
      return Promise.resolve(null)
    }
    return Promise.resolve({ accessToken, refreshToken })
  }

  save(pair: StoredTokens): Promise<void> {
    const storage = this.resolveStorage()
    storage.setItem(accessTokenKey, pair.accessToken)
    storage.setItem(refreshTokenKey, pair.refreshToken)
    return Promise.resolve()
  }

  clear(): Promise<void> {
    const storage = this.resolveStorage()
    storage.removeItem(accessTokenKey)
    storage.removeItem(refreshTokenKey)
    return Promise.resolve()
  }

  private resolveStorage(): StorageLike {
    if (this.storage !== undefined) {
      return this.storage
    }
    const candidate = (globalThis as { localStorage?: StorageLike }).localStorage
    if (candidate === undefined || candidate === null) {
      throw new Error('localStorage is not available')
    }
    return candidate
  }
}
