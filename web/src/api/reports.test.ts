import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  getAccountLedger,
  getTrialBalance,
  type AccountLedgerResponse,
  type TrialBalanceResponse,
} from '@/api/reports'
import { mockResponse } from '@/test/mockResponse'

const trialBalance: TrialBalanceResponse = {
  rows: [
    {
      account_id: 'acc-cash',
      account_code: '1001',
      account_name: 'صندوق',
      account_type: 'asset',
      debit_minor: 150000,
      credit_minor: 0,
      balance_minor: 150000,
    },
  ],
  total_debit_minor: 150000,
  total_credit_minor: 150000,
  currency: 'IRR',
}

const ledger: AccountLedgerResponse = {
  entries: [
    {
      journal_id: 'j-1',
      journal_number: 12,
      posting_date: '2024-03-20',
      journal_description: 'فروش نقدی',
      line_description: 'دریافت نقد',
      side: 'debit',
      amount_minor: 100000,
      running_balance_minor: 150000,
    },
  ],
  opening_balance_minor: 50000,
  closing_balance_minor: 150000,
  currency: 'IRR',
}

describe('reports api', () => {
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

  it('gets the trial balance without a date filter by default', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: trialBalance }))

    const result = await getTrialBalance()

    expect(result).toEqual(trialBalance)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/reports/trial-balance')
    expect(new Headers(init.headers).get('Accept')).toBe('application/json')
  })

  it('serializes as_of_date as a gateway query param and ignores blank values', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: trialBalance }))

    await getTrialBalance('2024-03-20')

    expect(fetchMock.mock.calls[0]?.[0]).toBe(
      '/v1/reports/trial-balance?as_of_date=2024-03-20',
    )

    fetchMock.mockResolvedValueOnce(mockResponse({ body: trialBalance }))
    await getTrialBalance('  ')
    expect(fetchMock.mock.calls[1]?.[0]).toBe('/v1/reports/trial-balance')
  })

  it('gets an account ledger without query params by default', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: ledger }))

    const result = await getAccountLedger('acc-1')

    expect(result).toEqual(ledger)
    expect(fetchMock.mock.calls[0]?.[0]).toBe('/v1/accounts/acc-1/ledger')
  })

  it('serializes from_date/to_date and encodes the account id', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: ledger }))

    await getAccountLedger('acc/1', { fromDate: '2024-03-20', toDate: '2024-03-29' })

    expect(fetchMock.mock.calls[0]?.[0]).toBe(
      '/v1/accounts/acc%2F1/ledger?from_date=2024-03-20&to_date=2024-03-29',
    )

    fetchMock.mockResolvedValueOnce(mockResponse({ body: ledger }))
    await getAccountLedger('acc-1', { fromDate: '', toDate: '2024-03-29' })
    expect(fetchMock.mock.calls[1]?.[0]).toBe(
      '/v1/accounts/acc-1/ledger?to_date=2024-03-29',
    )
  })
})
