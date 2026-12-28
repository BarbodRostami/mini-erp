import type { AccountType } from '@/api/accounts'
import type { JournalSide } from '@/api/journals'
import { apiFetch } from '@/lib/api'

export interface TrialBalanceRow {
  account_id: string
  account_code: string
  account_name: string
  account_type: AccountType
  debit_minor: number
  credit_minor: number
  balance_minor: number
}

export interface TrialBalanceResponse {
  rows: TrialBalanceRow[]
  total_debit_minor: number
  total_credit_minor: number
  currency: string
}

export interface AccountLedgerEntry {
  journal_id: string
  journal_number: number
  posting_date: string
  journal_description: string
  line_description: string
  side: JournalSide
  amount_minor: number
  running_balance_minor: number
}

export interface AccountLedgerResponse {
  entries: AccountLedgerEntry[]
  opening_balance_minor: number
  closing_balance_minor: number
  currency: string
}

export interface AccountLedgerParams {
  fromDate?: string
  toDate?: string
}

export function getTrialBalance(asOfDate?: string): Promise<TrialBalanceResponse> {
  const query = new URLSearchParams()
  const date = asOfDate?.trim()
  if (date) {
    query.set('as_of_date', date)
  }
  const queryString = query.toString()
  return apiFetch<TrialBalanceResponse>(
    `/v1/reports/trial-balance${queryString ? `?${queryString}` : ''}`,
  )
}

export function getAccountLedger(
  accountId: string,
  params: AccountLedgerParams = {},
): Promise<AccountLedgerResponse> {
  const query = new URLSearchParams()
  const fromDate = params.fromDate?.trim()
  const toDate = params.toDate?.trim()
  if (fromDate) {
    query.set('from_date', fromDate)
  }
  if (toDate) {
    query.set('to_date', toDate)
  }
  const queryString = query.toString()
  return apiFetch<AccountLedgerResponse>(
    `/v1/accounts/${encodeURIComponent(accountId)}/ledger${queryString ? `?${queryString}` : ''}`,
  )
}
