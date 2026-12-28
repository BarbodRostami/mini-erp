export const ACCESS_TOKEN_KEY = 'minierp.access_token'
export const REFRESH_TOKEN_KEY = 'minierp.refresh_token'

function getStorage(): Storage | null {
  try {
    if (typeof localStorage === 'undefined') {
      return null
    }
    return localStorage
  } catch {
    return null
  }
}

export function getAccessToken(): string | null {
  try {
    return getStorage()?.getItem(ACCESS_TOKEN_KEY) ?? null
  } catch {
    return null
  }
}

export function getRefreshToken(): string | null {
  try {
    return getStorage()?.getItem(REFRESH_TOKEN_KEY) ?? null
  } catch {
    return null
  }
}

export function setTokens(accessToken: string, refreshToken: string): void {
  try {
    const storage = getStorage()
    if (!storage) {
      return
    }
    storage.setItem(ACCESS_TOKEN_KEY, accessToken)
    storage.setItem(REFRESH_TOKEN_KEY, refreshToken)
  } catch {
    // Storage may be unavailable or read-only (private mode, tests).
  }
}

export function clearTokens(): void {
  try {
    const storage = getStorage()
    if (!storage) {
      return
    }
    storage.removeItem(ACCESS_TOKEN_KEY)
    storage.removeItem(REFRESH_TOKEN_KEY)
  } catch {
    // Storage may be unavailable or read-only (private mode, tests).
  }
}
