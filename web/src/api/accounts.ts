import { apiFetch } from '@/lib/api'

export type AccountType = 'asset' | 'liability' | 'equity' | 'income' | 'expense'

export interface Account {
  id: string
  code: string
  name: string
  type: AccountType
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface ListAccountsParams {
  limit?: number
  offset?: number
  includeInactive?: boolean
}

export interface ListAccountsResponse {
  items: Account[]
}

export interface CreateAccountInput {
  code: string
  name: string
  type: AccountType
}

export function listAccounts(params: ListAccountsParams = {}): Promise<ListAccountsResponse> {
  const query = new URLSearchParams()
  if (params.limit !== undefined) {
    query.set('limit', String(params.limit))
  }
  if (params.offset !== undefined) {
    query.set('offset', String(params.offset))
  }
  if (params.includeInactive !== undefined) {
    query.set('include_inactive', String(params.includeInactive))
  }
  const queryString = query.toString()
  return apiFetch<ListAccountsResponse>(`/v1/accounts${queryString ? `?${queryString}` : ''}`)
}

export function getAccount(id: string): Promise<Account> {
  return apiFetch<Account>(`/v1/accounts/${encodeURIComponent(id)}`)
}

export function createAccount(input: CreateAccountInput): Promise<Account> {
  return apiFetch<Account>('/v1/accounts', {
    method: 'POST',
    body: JSON.stringify(input),
  })
}

export function deactivateAccount(id: string): Promise<Account> {
  return apiFetch<Account>(`/v1/accounts/${encodeURIComponent(id)}/deactivate`, {
    method: 'POST',
  })
}
