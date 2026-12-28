import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { getMe, login, logout, refresh } from '@/api/auth'
import { ACCESS_TOKEN_KEY } from '@/lib/tokenStorage'
import { mockResponse } from '@/test/mockResponse'

const user = {
  id: 'u1',
  username: 'admin',
  display_name: 'مدیر',
  role: 'admin' as const,
  is_active: true,
}

const authResult = {
  access_token: 'access-1',
  refresh_token: 'refresh-1',
  token_type: 'Bearer',
  expires_in: 900,
  user: {
    id: 'u1',
    username: 'admin',
    display_name: 'مدیر',
    role: 'admin' as const,
  },
}

describe('auth api', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('login posts credentials to /v1/auth/login', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: authResult }))

    const result = await login('admin', 'admin123')

    expect(result).toEqual(authResult)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/auth/login')
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({ username: 'admin', password: 'admin123' })
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
  })

  it('refresh posts the refresh token to /v1/auth/refresh', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: authResult }))

    const result = await refresh('refresh-1')

    expect(result).toEqual(authResult)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/auth/refresh')
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({ refresh_token: 'refresh-1' })
  })

  it('logout posts to /v1/auth/logout with the bearer token', async () => {
    localStorage.setItem(ACCESS_TOKEN_KEY, 'access-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { status: 'ok' } }))

    const result = await logout()

    expect(result).toEqual({ status: 'ok' })
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/auth/logout')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer access-1')
  })

  it('getMe gets /v1/me with the bearer token', async () => {
    localStorage.setItem(ACCESS_TOKEN_KEY, 'access-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: user }))

    const result = await getMe()

    expect(result).toEqual(user)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/me')
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer access-1')
  })
})
