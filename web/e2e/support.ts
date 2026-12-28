import { expect, type APIRequestContext, type Page } from '@playwright/test'
import { toJalaali } from 'jalaali-js'

export const ADMIN_USERNAME = process.env.E2E_ADMIN_USERNAME ?? 'admin'
export const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? 'admin123'
export const ACCOUNTANT_PASSWORD = 'AccountantPass123!'
export const VIEWER_PASSWORD = 'ViewerPass123!'

export type AccountType = 'asset' | 'liability' | 'equity' | 'income' | 'expense'
export type JournalSide = 'debit' | 'credit'
export type UserRole = 'admin' | 'accountant' | 'viewer'

export interface AccountItem {
  id: string
  code: string
  name: string
  type: AccountType
  is_active: boolean
}

export interface JournalLineItem {
  id: string
  account_id: string
  side: JournalSide
  amount_minor: number
  description: string
  line_no: number
}

export interface JournalItem {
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
  lines: JournalLineItem[]
}

export interface JournalMutationResponse {
  journal: JournalItem
  idempotent_replay: boolean
}

export interface CreatedUser {
  id: string
  username: string
}

export interface ApiJournalLineInput {
  account_id: string
  side: JournalSide
  amount_minor: number
  description?: string
}

export function uniqueSuffix(): string {
  return `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

export function toPersianDigits(value: string | number): string {
  return String(value).replace(/[0-9]/g, (digit) =>
    String.fromCharCode(digit.charCodeAt(0) + (0x06f0 - 0x30)),
  )
}

export function formatNumber(value: number): string {
  const normalized = Object.is(value, -0) ? 0 : value
  const sign = normalized < 0 ? '-' : ''
  const absolute = Math.abs(normalized)
  const grouped = String(absolute).replace(/\B(?=(\d{3})+(?!\d))/g, '٬')
  return toPersianDigits(`${sign}${grouped}`)
}

export function formatAmount(amountMinor: number, currency = 'IRR'): string {
  const code = currency.trim().toUpperCase()
  const label = code === 'IRR' ? 'ریال' : code
  return [formatNumber(amountMinor), label].filter(Boolean).join(' ')
}

/** Returns the Jalali display value (Persian digits, YYYY/MM/DD) for an ISO date. */
export function jalaliForIso(isoDate: string): string {
  const [gy, gm, gd] = isoDate.split('-').map(Number)
  const { jy, jm, jd } = toJalaali(gy, gm, gd)
  return toPersianDigits(`${jy}/${String(jm).padStart(2, '0')}/${String(jd).padStart(2, '0')}`)
}

export function authHeaders(token: string): Record<string, string> {
  return { Authorization: `Bearer ${token}` }
}

export async function loginViaUi(page: Page, username: string, password: string): Promise<void> {
  await page.goto('/login')
  await page.getByLabel('نام کاربری').fill(username)
  await page.getByLabel('رمز عبور').fill(password)
  await page.getByRole('button', { name: 'ورود' }).click()
}

export async function logoutViaUi(page: Page): Promise<void> {
  await page.getByRole('button', { name: 'خروج' }).click()
  await expect(page).toHaveURL(/\/login$/)
}

export async function apiLogin(
  request: APIRequestContext,
  username: string,
  password: string,
): Promise<string> {
  const response = await request.post('/v1/auth/login', {
    data: { username, password },
  })
  if (!response.ok()) {
    throw new Error(`API login failed (${response.status()}): ${await response.text()}`)
  }
  const body = (await response.json()) as { access_token?: unknown }
  if (typeof body.access_token !== 'string') {
    throw new Error('API login response did not include access_token')
  }
  return body.access_token
}

export async function apiCreateAccount(
  request: APIRequestContext,
  token: string,
  input: { code: string; name: string; type: AccountType },
): Promise<AccountItem> {
  const response = await request.post('/v1/accounts', {
    headers: authHeaders(token),
    data: input,
  })
  if (response.status() !== 201) {
    throw new Error(
      `creating account "${input.code}" failed (${response.status()}): ${await response.text()}`,
    )
  }
  return (await response.json()) as AccountItem
}

export async function deactivateAccounts(
  request: APIRequestContext,
  token: string,
  ids: string[],
): Promise<void> {
  for (const id of ids) {
    try {
      await request.post(`/v1/accounts/${id}/deactivate`, {
        headers: authHeaders(token),
      })
    } catch {
      // Best-effort cleanup; never hide the actual test result.
    }
  }
}

export async function apiCreateUser(
  request: APIRequestContext,
  token: string,
  input: { username: string; password: string; display_name: string; role: UserRole },
): Promise<CreatedUser> {
  const response = await request.post('/v1/users', {
    headers: authHeaders(token),
    data: input,
  })
  if (response.status() !== 201) {
    throw new Error(
      `creating user "${input.username}" failed (${response.status()}): ${await response.text()}`,
    )
  }
  return (await response.json()) as CreatedUser
}

export async function deactivateUser(
  request: APIRequestContext,
  token: string,
  id: string,
): Promise<void> {
  try {
    await request.patch(`/v1/users/${id}`, {
      headers: authHeaders(token),
      data: { is_active: false },
    })
  } catch {
    // Best-effort cleanup; never hide the actual test result.
  }
}

export async function apiPostJournal(
  request: APIRequestContext,
  token: string,
  input: {
    posting_date: string
    description: string
    currency?: string
    lines: ApiJournalLineInput[]
  },
): Promise<JournalMutationResponse> {
  const response = await request.post('/v1/journals', {
    headers: {
      ...authHeaders(token),
      'Idempotency-Key': `e2e-${uniqueSuffix()}`,
    },
    data: { currency: 'IRR', ...input },
  })
  if (response.status() !== 201) {
    throw new Error(`posting journal failed (${response.status()}): ${await response.text()}`)
  }
  return (await response.json()) as JournalMutationResponse
}

export async function apiLockPeriod(
  request: APIRequestContext,
  token: string,
  period: string,
): Promise<void> {
  const response = await request.post('/v1/period-locks', {
    headers: authHeaders(token),
    data: { period },
  })
  if (!response.ok()) {
    throw new Error(`locking period ${period} failed (${response.status()}): ${await response.text()}`)
  }
}

export async function fillJalaliDate(page: Page, label: string, isoDate: string): Promise<void> {
  const input = page.getByLabel(label)
  await input.fill(jalaliForIso(isoDate))
  await input.blur()
}

export interface JournalLineFormValues {
  accountId: string
  side: JournalSide
  amount: string
  description?: string
}

export async function fillJournalLine(
  page: Page,
  lineNumber: number,
  values: JournalLineFormValues,
): Promise<void> {
  const group = page.getByRole('group', { name: `سطر ${toPersianDigits(lineNumber)}` })
  await group.getByLabel('حساب').selectOption(values.accountId)
  await group.getByLabel('نوع').selectOption(values.side)
  await group.getByLabel('مبلغ').fill(values.amount)
  if (values.description !== undefined) {
    await group.getByLabel('توضیح').fill(values.description)
  }
}
