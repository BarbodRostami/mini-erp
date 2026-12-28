import { act, renderHook, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider, useAuth } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import { ACCESS_TOKEN_KEY, REFRESH_TOKEN_KEY, getAccessToken, getRefreshToken, setTokens } from '@/lib/tokenStorage'
import { mockResponse } from '@/test/mockResponse'

const adminUser = {
  id: 'u1',
  username: 'admin',
  display_name: 'مدیر',
  role: 'admin' as const,
  is_active: true,
}

const accountantUser = {
  id: 'u2',
  username: 'accountant1',
  display_name: 'حسابدار',
  role: 'accountant' as const,
  is_active: true,
}

const viewerUser = {
  id: 'u3',
  username: 'viewer1',
  display_name: 'بیننده',
  role: 'viewer' as const,
  is_active: true,
}

const unauthorizedEnvelope = {
  success: false,
  message: 'احراز هویت نامعتبر یا منقضی است.',
  code: 401,
  request_id: 'req-401',
}

const authResult = {
  access_token: 'access-1',
  refresh_token: 'refresh-1',
  token_type: 'Bearer',
  expires_in: 900,
  user: {
    id: 'u2',
    username: 'accountant1',
    display_name: 'حسابدار',
    role: 'accountant' as const,
  },
}

describe('AuthContext', () => {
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

  it('becomes anonymous without stored tokens', async () => {
    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })

    await waitFor(() => expect(result.current.status).toBe('anonymous'))
    expect(result.current.user).toBeNull()
    expect(result.current.isAdmin).toBe(false)
    expect(result.current.canManageAccounting).toBe(false)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('bootstraps the user from /v1/me when a token is stored', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: adminUser }))

    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })

    await waitFor(() => expect(result.current.status).toBe('authenticated'))
    expect(result.current.user).toEqual(adminUser)
    expect(result.current.isAdmin).toBe(true)
    expect(result.current.canManageAccounting).toBe(true)
    expect(result.current.hasRole('admin')).toBe(true)
    expect(result.current.hasRole('viewer')).toBe(false)
    expect(result.current.hasRole('admin', 'accountant')).toBe(true)

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/me')
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer access-1')
  })

  it('sets role capabilities for viewer and accountant', async () => {
    setTokens('access-3', 'refresh-3')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: viewerUser }))

    const { result, unmount } = renderHook(() => useAuth(), { wrapper: AuthProvider })
    await waitFor(() => expect(result.current.status).toBe('authenticated'))
    expect(result.current.canManageAccounting).toBe(false)
    expect(result.current.isAdmin).toBe(false)
    expect(result.current.hasRole('viewer')).toBe(true)
    unmount()

    localStorage.clear()
    fetchMock.mockReset()
    setTokens('access-2', 'refresh-2')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: accountantUser }))
    const second = renderHook(() => useAuth(), { wrapper: AuthProvider })
    await waitFor(() => expect(second.result.current.status).toBe('authenticated'))
    expect(second.result.current.canManageAccounting).toBe(true)
    expect(second.result.current.isAdmin).toBe(false)
    expect(second.result.current.hasRole('accountant')).toBe(true)
  })

  it('bootstraps with an expired access token by refreshing automatically', async () => {
    setTokens('old-access', 'old-refresh')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
      .mockResolvedValueOnce(
        mockResponse({
          body: {
            access_token: 'new-access',
            refresh_token: 'new-refresh',
            token_type: 'Bearer',
            expires_in: 900,
            user: adminUser,
          },
        }),
      )
      .mockResolvedValueOnce(mockResponse({ body: adminUser }))

    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })

    await waitFor(() => expect(result.current.status).toBe('authenticated'))
    expect(result.current.user).toEqual(adminUser)
    expect(getAccessToken()).toBe('new-access')
    expect(getRefreshToken()).toBe('new-refresh')
    expect(fetchMock).toHaveBeenCalledTimes(3)
  })

  it('becomes anonymous and clears tokens when bootstrap fails', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))
    fetchMock.mockResolvedValueOnce(mockResponse({ status: 401, body: unauthorizedEnvelope }))

    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })

    await waitFor(() => expect(result.current.status).toBe('anonymous'))
    expect(result.current.user).toBeNull()
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
  })

  it('logs in, stores tokens, and exposes accounting permissions', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: authResult }))
    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })
    await waitFor(() => expect(result.current.status).toBe('anonymous'))

    await act(async () => {
      await result.current.login('accountant1', 'secret123')
    })

    expect(result.current.status).toBe('authenticated')
    expect(result.current.user).toEqual(authResult.user)
    expect(result.current.canManageAccounting).toBe(true)
    expect(result.current.isAdmin).toBe(false)
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('access-1')
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('refresh-1')

    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/auth/login')
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({
      username: 'accountant1',
      password: 'secret123',
    })
  })

  it('keeps the user anonymous and throws ApiError when login fails', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        status: 401,
        body: {
          success: false,
          message: 'نام کاربری یا رمز عبور نادرست است.',
          code: 401,
          request_id: 'req-login',
        },
      }),
    )
    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })
    await waitFor(() => expect(result.current.status).toBe('anonymous'))

    let caught: unknown
    await act(async () => {
      try {
        await result.current.login('admin', 'wrong')
      } catch (error) {
        caught = error
      }
    })

    expect(caught).toBeInstanceOf(ApiError)
    expect((caught as ApiError).message).toBe('نام کاربری یا رمز عبور نادرست است.')
    expect((caught as ApiError).status).toBe(401)
    expect(result.current.status).toBe('anonymous')
    expect(result.current.user).toBeNull()
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
  })

  it('logs out through the API and clears the local session', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ body: adminUser }))
      .mockResolvedValueOnce(mockResponse({ body: { status: 'ok' } }))

    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })
    await waitFor(() => expect(result.current.status).toBe('authenticated'))

    await act(async () => {
      await result.current.logout()
    })

    expect(result.current.status).toBe('anonymous')
    expect(result.current.user).toBeNull()
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()

    const [url, init] = fetchMock.mock.calls[1] as [string, RequestInit]
    expect(url).toBe('/v1/auth/logout')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer access-1')
  })

  it('clears the local session even when the logout API fails', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ body: adminUser }))
      .mockRejectedValueOnce(new TypeError('offline'))

    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })
    await waitFor(() => expect(result.current.status).toBe('authenticated'))

    await act(async () => {
      await result.current.logout()
    })

    expect(result.current.status).toBe('anonymous')
    expect(result.current.user).toBeNull()
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('starts in loading state while bootstrap checks a stored token', async () => {
    setTokens('access-1', 'refresh-1')
    let resolveMe: ((response: Response) => void) | undefined
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        resolveMe = resolve
      }),
    )

    const { result } = renderHook(() => useAuth(), { wrapper: AuthProvider })
    expect(result.current.status).toBe('loading')
    expect(result.current.user).toBeNull()

    resolveMe?.(mockResponse({ body: adminUser }))
    await waitFor(() => expect(result.current.status).toBe('authenticated'))
  })
})
