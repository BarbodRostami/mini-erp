import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, apiFetch } from '@/lib/api'
import {
  ACCESS_TOKEN_KEY,
  REFRESH_TOKEN_KEY,
  getAccessToken,
  getRefreshToken,
  setTokens,
} from '@/lib/tokenStorage'
import { mockResponse } from '@/test/mockResponse'

const unauthorizedEnvelope = {
  success: false,
  message: 'احراز هویت نامعتبر یا منقضی است.',
  code: 401,
  request_id: 'req-401',
}

const refreshedTokens = {
  access_token: 'new-access',
  refresh_token: 'new-refresh',
  token_type: 'Bearer',
  expires_in: 900,
  user: { id: 'u1', username: 'admin', display_name: 'مدیر', role: 'admin' },
}

function headersOf(init: RequestInit | undefined): Headers {
  return new Headers(init?.headers)
}

describe('apiFetch', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.unstubAllEnvs()
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('attaches the bearer token and JSON headers when a token is stored', async () => {
    localStorage.setItem(ACCESS_TOKEN_KEY, 'access-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { status: 'ok' } }))

    const result = await apiFetch<{ status: string }>('/v1/me')

    expect(result).toEqual({ status: 'ok' })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/me')
    expect(headersOf(init).get('Authorization')).toBe('Bearer access-1')
    expect(headersOf(init).get('Content-Type')).toBe('application/json')
    expect(headersOf(init).get('Accept')).toBe('application/json')
  })

  it('does not attach Authorization when no token is stored', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { status: 'ok' } }))

    await apiFetch('/healthz')

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(headersOf(init).get('Authorization')).toBeNull()
  })

  it('uses VITE_API_BASE_URL for request URLs', async () => {
    vi.stubEnv('VITE_API_BASE_URL', 'https://api.example.com/')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { status: 'ok' } }))

    await apiFetch('/v1/me')

    expect(fetchMock.mock.calls[0]?.[0]).toBe('https://api.example.com/v1/me')
  })

  it('parses the gateway xerror envelope into ApiError', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        status: 400,
        body: {
          success: false,
          message: 'اعتبارسنجی ورودی ناموفق بود.',
          code: 400,
          fields: {
            username: 'این فیلد الزامی است.',
            password: 'طول رمز عبور کافی نیست.',
          },
          request_id: 'req-123',
        },
      }),
    )

    let caught: unknown
    try {
      await apiFetch('/v1/auth/login', { method: 'POST', body: '{}' })
    } catch (error) {
      caught = error
    }

    expect(caught).toBeInstanceOf(ApiError)
    const apiError = caught as ApiError
    expect(apiError.name).toBe('ApiError')
    expect(apiError.status).toBe(400)
    expect(apiError.code).toBe(400)
    expect(apiError.message).toBe('اعتبارسنجی ورودی ناموفق بود.')
    expect(apiError.fields).toEqual({
      username: 'این فیلد الزامی است.',
      password: 'طول رمز عبور کافی نیست.',
    })
    expect(apiError.requestId).toBe('req-123')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('falls back to the request id header and status message for non-JSON errors', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        status: 500,
        body: '<html>error</html>',
        headers: { 'X-Request-ID': 'header-req' },
      }),
    )

    await expect(apiFetch('/v1/me')).rejects.toMatchObject({
      status: 500,
      code: 500,
      requestId: 'header-req',
      message: 'خطای داخلی سرور رخ داد.',
    })
  })

  it('returns undefined for an empty successful response', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ status: 204 }))

    await expect(apiFetch('/v1/empty')).resolves.toBeUndefined()
  })

  it('throws a Persian ApiError on network failure', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))

    await expect(apiFetch('/v1/me')).rejects.toMatchObject({
      name: 'ApiError',
      status: 0,
      code: 0,
      message: 'ارتباط با سرور برقرار نشد.',
    })
  })

  it('refreshes once, stores new tokens, and retries the original request', async () => {
    setTokens('old-access', 'old-refresh')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
      .mockResolvedValueOnce(mockResponse({ body: refreshedTokens }))
      .mockResolvedValueOnce(
        mockResponse({
          body: { id: 'u1', username: 'admin', display_name: 'مدیر', role: 'admin', is_active: true },
        }),
      )

    const result = await apiFetch<{ username: string }>('/v1/me')

    expect(result.username).toBe('admin')
    expect(fetchMock).toHaveBeenCalledTimes(3)

    const [firstUrl, firstInit] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(firstUrl).toBe('/v1/me')
    expect(headersOf(firstInit).get('Authorization')).toBe('Bearer old-access')

    const [refreshUrl, refreshInit] = fetchMock.mock.calls[1] as [string, RequestInit]
    expect(refreshUrl).toBe('/v1/auth/refresh')
    expect(refreshInit.method).toBe('POST')
    expect(JSON.parse(String(refreshInit.body))).toEqual({ refresh_token: 'old-refresh' })

    const [retryUrl, retryInit] = fetchMock.mock.calls[2] as [string, RequestInit]
    expect(retryUrl).toBe('/v1/me')
    expect(headersOf(retryInit).get('Authorization')).toBe('Bearer new-access')

    expect(getAccessToken()).toBe('new-access')
    expect(getRefreshToken()).toBe('new-refresh')
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('new-access')
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('new-refresh')
  })

  it('uses a single refresh request for concurrent 401 responses', async () => {
    setTokens('old-access', 'old-refresh')
    let refreshCalls = 0
    let resolveRefresh: ((response: Response) => void) | undefined
    const pendingRefresh = new Promise<Response>((resolve) => {
      resolveRefresh = resolve
    })

    fetchMock.mockImplementation((input: string, init?: RequestInit) => {
      if (input === '/v1/auth/refresh') {
        refreshCalls += 1
        return pendingRefresh
      }

      const authorization = headersOf(init).get('Authorization')
      if (authorization === 'Bearer new-access') {
        return Promise.resolve(mockResponse({ body: { url: input } }))
      }
      return Promise.resolve(mockResponse({ status: 401, body: unauthorizedEnvelope }))
    })

    const accounts = apiFetch<{ url: string }>('/v1/accounts')
    const journals = apiFetch<{ url: string }>('/v1/journals')

    await vi.waitFor(() => expect(refreshCalls).toBe(1))
    resolveRefresh?.(mockResponse({ body: refreshedTokens }))

    await expect(accounts).resolves.toEqual({ url: '/v1/accounts' })
    await expect(journals).resolves.toEqual({ url: '/v1/journals' })
    expect(refreshCalls).toBe(1)
  })

  it('clears tokens and throws a 401 ApiError when refresh fails', async () => {
    setTokens('old-access', 'old-refresh')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))

    await expect(apiFetch('/v1/me')).rejects.toMatchObject({
      name: 'ApiError',
      status: 401,
      code: 401,
      message: unauthorizedEnvelope.message,
      requestId: 'req-401',
    })

    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
  })

  it('clears tokens when refresh fails on the network', async () => {
    setTokens('old-access', 'old-refresh')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
      .mockRejectedValueOnce(new TypeError('offline'))

    await expect(apiFetch('/v1/me')).rejects.toMatchObject({
      name: 'ApiError',
      status: 401,
      code: 401,
    })

    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
  })

  it('retries the original request only once', async () => {
    setTokens('old-access', 'old-refresh')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
      .mockResolvedValueOnce(mockResponse({ body: refreshedTokens }))
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))

    await expect(apiFetch('/v1/me')).rejects.toMatchObject({ status: 401 })
    expect(fetchMock).toHaveBeenCalledTimes(3)
  })

  it('does not try to refresh for login and refresh endpoints', async () => {
    fetchMock
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))

    await expect(apiFetch('/v1/auth/login', { method: 'POST', body: '{}' })).rejects.toBeInstanceOf(ApiError)
    await expect(apiFetch('/v1/auth/refresh', { method: 'POST', body: '{}' })).rejects.toBeInstanceOf(ApiError)

    expect(fetchMock).toHaveBeenCalledTimes(2)
    expect(fetchMock.mock.calls.some(([url]) => url === '/v1/auth/refresh')).toBe(true)
    expect(fetchMock.mock.calls.filter(([url]) => url === '/v1/auth/refresh')).toHaveLength(1)
  })
})
