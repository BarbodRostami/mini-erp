import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createAccount, deactivateAccount, getAccount, listAccounts } from '@/api/accounts'
import { mockResponse } from '@/test/mockResponse'

const account = {
  id: 'acc-1',
  code: '1001',
  name: 'صندوق',
  type: 'asset' as const,
  is_active: true,
  created_at: '2026-12-27T12:53:34.94363Z',
  updated_at: '2026-12-27T12:53:34.94363Z',
}

describe('accounts api', () => {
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

  it('lists accounts without query params by default', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { items: [account] } }))

    const result = await listAccounts()

    expect(result).toEqual({ items: [account] })
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/accounts')
    expect(new Headers(init.headers).get('Accept')).toBe('application/json')
  })

  it('serializes limit, offset and includeInactive as gateway query params', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { items: [] } }))

    await listAccounts({ limit: 10, offset: 20, includeInactive: true })

    expect(fetchMock.mock.calls[0]?.[0]).toBe(
      '/v1/accounts?limit=10&offset=20&include_inactive=true',
    )

    fetchMock.mockResolvedValueOnce(mockResponse({ body: { items: [] } }))
    await listAccounts({ includeInactive: false })
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/v1/accounts?include_inactive=false')
  })

  it('gets a single account by id', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: account }))

    const result = await getAccount('acc-1')

    expect(result).toEqual(account)
    expect(fetchMock.mock.calls[0]?.[0]).toBe('/v1/accounts/acc-1')
  })

  it('creates an account with a JSON POST body', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ status: 201, body: account }))

    const result = await createAccount({ code: '1001', name: 'صندوق', type: 'asset' })

    expect(result).toEqual(account)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/accounts')
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({ code: '1001', name: 'صندوق', type: 'asset' })
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
  })

  it('deactivates an account with a POST request', async () => {
    const inactive = { ...account, is_active: false }
    fetchMock.mockResolvedValueOnce(mockResponse({ body: inactive }))

    const result = await deactivateAccount('acc-1')

    expect(result).toEqual(inactive)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/accounts/acc-1/deactivate')
    expect(init.method).toBe('POST')
  })
})
