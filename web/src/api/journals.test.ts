import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  getJournal,
  listJournals,
  postJournal,
  reverseJournal,
  type Journal,
} from '@/api/journals'
import { mockResponse } from '@/test/mockResponse'

const journal: Journal = {
  id: 'j1',
  number: 1,
  posting_date: '2026-12-15',
  description: 'فروش نقدی',
  currency: 'IRR',
  total_debit_minor: 100000,
  total_credit_minor: 100000,
  idempotency_key: 'key-1',
  reversal_of_id: '',
  created_at: '2026-12-27T12:53:35.072918Z',
  lines: [
    {
      id: 'l1',
      account_id: 'acc-1',
      side: 'debit',
      amount_minor: 100000,
      description: 'دریافت نقد',
      line_no: 1,
    },
    {
      id: 'l2',
      account_id: 'acc-2',
      side: 'credit',
      amount_minor: 100000,
      description: 'فروش',
      line_no: 2,
    },
  ],
}

describe('journals api', () => {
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

  it('lists journals without query params by default', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { items: [journal] } }))

    const result = await listJournals()

    expect(result).toEqual({ items: [journal] })
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/journals')
    expect(new Headers(init.headers).get('Accept')).toBe('application/json')
  })

  it('serializes limit, offset and Gregorian date filters as gateway query params', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: { items: [] } }))

    await listJournals({
      limit: 10,
      offset: 20,
      fromDate: '2024-03-20',
      toDate: '2024-03-29',
    })

    expect(fetchMock.mock.calls[0]?.[0]).toBe(
      '/v1/journals?limit=10&offset=20&from_date=2024-03-20&to_date=2024-03-29',
    )

    fetchMock.mockResolvedValueOnce(mockResponse({ body: { items: [] } }))
    await listJournals({ fromDate: '', toDate: '' })
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/v1/journals')
  })

  it('gets a single journal by id', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: journal }))

    const result = await getJournal('j1')

    expect(result).toEqual(journal)
    expect(fetchMock.mock.calls[0]?.[0]).toBe('/v1/journals/j1')
  })

  it('posts a journal with a JSON body and Idempotency-Key header', async () => {
    const response = { journal, idempotent_replay: false }
    const input = {
      posting_date: '2026-12-15',
      description: 'فروش نقدی',
      currency: 'IRR',
      lines: [
        { account_id: 'acc-1', side: 'debit' as const, amount_minor: 100000, description: 'نقد' },
        { account_id: 'acc-2', side: 'credit' as const, amount_minor: 100000, description: 'فروش' },
      ],
    }
    fetchMock.mockResolvedValueOnce(mockResponse({ status: 201, body: response }))

    const result = await postJournal(input, 'post-key-1')

    expect(result).toEqual(response)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/journals')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Idempotency-Key')).toBe('post-key-1')
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
    expect(JSON.parse(String(init.body))).toEqual(input)
  })

  it('reverses a journal with a JSON body and Idempotency-Key header', async () => {
    const reversal = {
      ...journal,
      id: 'j2',
      number: 2,
      posting_date: '2026-12-16',
      description: 'برگشت فروش',
      reversal_of_id: 'j1',
      idempotency_key: 'reverse-key-1',
    }
    const response = { journal: reversal, idempotent_replay: false }
    fetchMock.mockResolvedValueOnce(mockResponse({ status: 201, body: response }))

    const input = { posting_date: '2026-12-16', description: 'برگشت فروش' }
    const result = await reverseJournal('j1', input, 'reverse-key-1')

    expect(result).toEqual(response)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/journals/j1/reverse')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Idempotency-Key')).toBe('reverse-key-1')
    expect(new Headers(init.headers).get('Content-Type')).toBe('application/json')
    expect(JSON.parse(String(init.body))).toEqual(input)
  })
})
