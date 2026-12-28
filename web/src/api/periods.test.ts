import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { listPeriodLocks, lockPeriod, type ListPeriodLocksResponse, type PeriodLock } from '@/api/periods'
import { mockResponse } from '@/test/mockResponse'

const lock: PeriodLock = {
  period: '2026-03',
  locked_at: '2026-03-15T09:45:00Z',
}

describe('periods api', () => {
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

  it('lists period locks from the gateway', async () => {
    const response: ListPeriodLocksResponse = { items: [lock] }
    fetchMock.mockResolvedValueOnce(mockResponse({ body: response }))

    const result = await listPeriodLocks()

    expect(result).toEqual(response)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/period-locks')
    expect(new Headers(init.headers).get('Accept')).toBe('application/json')
  })

  it('locks a period with a JSON body', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: lock }))

    const result = await lockPeriod('2026-03')

    expect(result).toEqual(lock)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/period-locks')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
    expect(init.body).toBe(JSON.stringify({ period: '2026-03' }))
  })
})
