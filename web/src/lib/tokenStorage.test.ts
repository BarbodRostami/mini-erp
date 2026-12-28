import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ACCESS_TOKEN_KEY,
  REFRESH_TOKEN_KEY,
  clearTokens,
  getAccessToken,
  getRefreshToken,
  setTokens,
} from '@/lib/tokenStorage'

describe('tokenStorage', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    localStorage.clear()
  })

  it('stores, reads and clears tokens under the expected keys', () => {
    setTokens('access-1', 'refresh-1')

    expect(localStorage.getItem('minierp.access_token')).toBe('access-1')
    expect(localStorage.getItem('minierp.refresh_token')).toBe('refresh-1')
    expect(ACCESS_TOKEN_KEY).toBe('minierp.access_token')
    expect(REFRESH_TOKEN_KEY).toBe('minierp.refresh_token')
    expect(getAccessToken()).toBe('access-1')
    expect(getRefreshToken()).toBe('refresh-1')

    clearTokens()

    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBeNull()
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBeNull()
  })

  it('is resilient when localStorage is unavailable', () => {
    vi.stubGlobal('localStorage', undefined)

    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
    expect(() => setTokens('access-1', 'refresh-1')).not.toThrow()
    expect(() => clearTokens()).not.toThrow()
  })

  it('is resilient when localStorage operations throw', () => {
    const throwingStorage: Storage = {
      length: 0,
      clear: vi.fn(),
      getItem: vi.fn(() => {
        throw new Error('blocked')
      }),
      key: vi.fn(() => null),
      removeItem: vi.fn(() => {
        throw new Error('blocked')
      }),
      setItem: vi.fn(() => {
        throw new Error('blocked')
      }),
    }
    vi.stubGlobal('localStorage', throwingStorage)

    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
    expect(() => setTokens('access-1', 'refresh-1')).not.toThrow()
    expect(() => clearTokens()).not.toThrow()
  })
})
