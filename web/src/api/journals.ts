import { apiFetch } from '@/lib/api'

export type JournalSide = 'debit' | 'credit'

export interface JournalLine {
  id: string
  account_id: string
  side: JournalSide
  amount_minor: number
  description: string
  line_no: number
}

export interface Journal {
  id: string
  number: number
  posting_date: string
  description: string
  currency: string
  total_debit_minor: number
  total_credit_minor: number
  idempotency_key: string
  reversal_of_id: string
  created_at: string
  lines: JournalLine[]
}

export interface ListJournalsParams {
  limit?: number
  offset?: number
  fromDate?: string
  toDate?: string
}

export interface ListJournalsResponse {
  items: Journal[]
}

export interface PostJournalLineInput {
  account_id: string
  side: JournalSide
  amount_minor: number
  description?: string
}

export interface PostJournalInput {
  posting_date: string
  description?: string
  currency: string
  lines: PostJournalLineInput[]
}

export interface ReverseJournalInput {
  posting_date: string
  description?: string
}

export interface JournalMutationResponse {
  journal: Journal
  idempotent_replay: boolean
}

export function listJournals(params: ListJournalsParams = {}): Promise<ListJournalsResponse> {
  const query = new URLSearchParams()
  if (params.limit !== undefined) {
    query.set('limit', String(params.limit))
  }
  if (params.offset !== undefined) {
    query.set('offset', String(params.offset))
  }
  if (params.fromDate) {
    query.set('from_date', params.fromDate)
  }
  if (params.toDate) {
    query.set('to_date', params.toDate)
  }
  const queryString = query.toString()
  return apiFetch<ListJournalsResponse>(`/v1/journals${queryString ? `?${queryString}` : ''}`)
}

export function getJournal(id: string): Promise<Journal> {
  return apiFetch<Journal>(`/v1/journals/${encodeURIComponent(id)}`)
}

export function postJournal(
  input: PostJournalInput,
  idempotencyKey: string,
): Promise<JournalMutationResponse> {
  return apiFetch<JournalMutationResponse>('/v1/journals', {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(input),
  })
}

export function reverseJournal(
  id: string,
  input: ReverseJournalInput,
  idempotencyKey: string,
): Promise<JournalMutationResponse> {
  return apiFetch<JournalMutationResponse>(`/v1/journals/${encodeURIComponent(id)}/reverse`, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: JSON.stringify(input),
  })
}
