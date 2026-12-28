import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/api/accounts'
import type { Journal } from '@/api/journals'
import { AuthContext, type AuthContextValue } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import { toPersianDigits } from '@/lib/format'
import { isoToJalali } from '@/lib/jalali'
import JournalDetailPage from '@/pages/JournalDetailPage'

const journalMocks = vi.hoisted(() => ({
  listJournals: vi.fn(),
  getJournal: vi.fn(),
  postJournal: vi.fn(),
  reverseJournal: vi.fn(),
}))

const accountMocks = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  getAccount: vi.fn(),
  createAccount: vi.fn(),
  deactivateAccount: vi.fn(),
}))

vi.mock('@/api/journals', () => ({
  listJournals: journalMocks.listJournals,
  getJournal: journalMocks.getJournal,
  postJournal: journalMocks.postJournal,
  reverseJournal: journalMocks.reverseJournal,
}))

vi.mock('@/api/accounts', () => ({
  listAccounts: accountMocks.listAccounts,
  getAccount: accountMocks.getAccount,
  createAccount: accountMocks.createAccount,
  deactivateAccount: accountMocks.deactivateAccount,
}))

type Role = 'admin' | 'accountant' | 'viewer'

const JOURNAL_ID = '11111111-1111-4111-8111-111111111111'
const REVERSAL_ID = '22222222-2222-4222-8222-222222222222'
const ORIGINAL_ID = '33333333-3333-4333-8333-333333333333'
const IDEMPOTENCY_KEY = '44444444-4444-4444-8444-444444444444'

function makeAuthValue(role: Role): AuthContextValue {
  return {
    status: 'authenticated',
    user: {
      id: `u-${role}`,
      username: role,
      display_name: role === 'admin' ? 'مدیر' : role === 'accountant' ? 'حسابدار' : 'بیننده',
      role,
    },
    login: vi.fn(async () => {}),
    logout: vi.fn(async () => {}),
    hasRole: (...roles) => roles.includes(role),
    canManageAccounting: role === 'admin' || role === 'accountant',
    isAdmin: role === 'admin',
  }
}

function renderPage(role: Role = 'admin', id: string = JOURNAL_ID, state?: unknown) {
  const entry = state === undefined ? `/journals/${id}` : { pathname: `/journals/${id}`, state }
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <AuthContext.Provider value={makeAuthValue(role)}>
        <Routes>
          <Route path="/journals/:id" element={<JournalDetailPage />} />
        </Routes>
      </AuthContext.Provider>
    </MemoryRouter>,
  )
}

function todayIsoDate(): string {
  const now = new Date()
  const year = now.getFullYear()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const cashAccount: Account = {
  id: 'acc-cash',
  code: '1001',
  name: 'صندوق',
  type: 'asset',
  is_active: true,
  created_at: '2024-03-01T08:00:00Z',
  updated_at: '2024-03-01T08:00:00Z',
}

const salesAccount: Account = {
  id: 'acc-sales',
  code: '4001',
  name: 'فروش',
  type: 'income',
  is_active: true,
  created_at: '2024-03-01T08:00:00Z',
  updated_at: '2024-03-01T08:00:00Z',
}

const journal: Journal = {
  id: JOURNAL_ID,
  number: 12,
  posting_date: '2024-03-20',
  description: 'فروش نقدی',
  currency: 'IRR',
  total_debit_minor: 150000,
  total_credit_minor: 150000,
  idempotency_key: 'journal-key-12',
  reversal_of_id: '',
  created_at: '2024-03-20T08:05:00Z',
  lines: [
    {
      id: 'line-1',
      account_id: 'acc-cash',
      side: 'debit',
      amount_minor: 150000,
      description: 'دریافت نقد',
      line_no: 1,
    },
    {
      id: 'line-2',
      account_id: 'acc-sales',
      side: 'credit',
      amount_minor: 150000,
      description: 'فروش',
      line_no: 2,
    },
  ],
}

function makeReversalJournal(overrides: Partial<Journal> = {}): Journal {
  return {
    id: REVERSAL_ID,
    number: 13,
    posting_date: todayIsoDate(),
    description: 'برگشت فروش',
    currency: 'IRR',
    total_debit_minor: 150000,
    total_credit_minor: 150000,
    idempotency_key: IDEMPOTENCY_KEY,
    reversal_of_id: JOURNAL_ID,
    created_at: '2024-03-20T09:00:00Z',
    lines: [
      {
        id: 'rev-line-1',
        account_id: 'acc-cash',
        side: 'credit',
        amount_minor: 150000,
        description: 'دریافت نقد',
        line_no: 1,
      },
      {
        id: 'rev-line-2',
        account_id: 'acc-sales',
        side: 'debit',
        amount_minor: 150000,
        description: 'فروش',
        line_no: 2,
      },
    ],
    ...overrides,
  }
}

describe('JournalDetailPage', () => {
  beforeEach(() => {
    journalMocks.listJournals.mockReset()
    journalMocks.getJournal.mockReset()
    journalMocks.postJournal.mockReset()
    journalMocks.reverseJournal.mockReset()
    accountMocks.listAccounts.mockReset()
    accountMocks.getAccount.mockReset()
    accountMocks.createAccount.mockReset()
    accountMocks.deactivateAccount.mockReset()

    journalMocks.getJournal.mockResolvedValue(journal)
    accountMocks.listAccounts.mockResolvedValue({ items: [cashAccount, salesAccount] })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders the journal header, Jalali dates and lines with account code and name', async () => {
    renderPage('admin')

    expect(screen.getByRole('heading', { name: 'جزئیات سند' })).toBeInTheDocument()
    expect(await screen.findByText('۱۰۰۱ - صندوق')).toBeInTheDocument()
    expect(screen.getByText('۴۰۰۱ - فروش')).toBeInTheDocument()
    expect(screen.getByText('۱۲')).toBeInTheDocument()
    expect(screen.getByText('۱۴۰۳/۰۱/۰۱')).toBeInTheDocument()
    expect(screen.getByText('فروش نقدی')).toBeInTheDocument()
    expect(screen.getByText('۱۴۰۳/۰۱/۰۱ ۰۸:۰۵')).toBeInTheDocument()
    expect(screen.getByText('ریال')).toBeInTheDocument()
    expect(screen.getAllByText('۱۵۰٬۰۰۰ ریال').length).toBeGreaterThanOrEqual(2)
    expect(screen.getByText('بدهکار')).toBeInTheDocument()
    expect(screen.getByText('بستانکار')).toBeInTheDocument()
    expect(screen.getByText('دریافت نقد')).toBeInTheDocument()
    expect(screen.getByText('فروش')).toBeInTheDocument()
    expect(journalMocks.getJournal).toHaveBeenCalledWith(JOURNAL_ID)
    expect(accountMocks.listAccounts).toHaveBeenCalledWith({ limit: 100, includeInactive: true })
    expect(screen.queryByRole('link', { name: 'مشاهده سند اصلی' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /ویرایش/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /حذف/ })).not.toBeInTheDocument()

    const postingDateInput = screen.getByLabelText('تاریخ برگشت')
    expect(postingDateInput).toHaveValue(toPersianDigits(isoToJalali(todayIsoDate()) ?? ''))
    expect(screen.getByRole('heading', { name: 'برگشت سند' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'ثبت برگشت سند' })).toBeInTheDocument()
  })

  it('shows the original journal link and reversal badge for reversal journals', async () => {
    journalMocks.getJournal.mockResolvedValueOnce({ ...journal, reversal_of_id: ORIGINAL_ID })
    renderPage('admin')

    const originalLink = await screen.findByRole('link', { name: 'مشاهده سند اصلی' })
    expect(originalLink).toHaveAttribute('href', `/journals/${ORIGINAL_ID}`)
    expect(screen.getByText('برگشتی')).toBeInTheDocument()
    expect(screen.getByText(ORIGINAL_ID)).toBeInTheDocument()
  })

  it('shows an idempotent replay notice when navigated with idempotent_replay state', async () => {
    renderPage('admin', JOURNAL_ID, { idempotent_replay: true })

    expect(
      await screen.findByText(
        'این سند قبلاً با همین درخواست ثبت شده بود؛ سند موجود نمایش داده می‌شود.',
      ),
    ).toBeInTheDocument()
    expect(await screen.findByText('فروش نقدی')).toBeInTheDocument()
  })

  it('hides the reversal form for viewers', async () => {
    renderPage('viewer')

    expect(await screen.findByText('۱۰۰۱ - صندوق')).toBeInTheDocument()
    expect(screen.getByText('بدهکار')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'برگشت سند' })).not.toBeInTheDocument()
    expect(screen.queryByLabelText('تاریخ برگشت')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'ثبت برگشت سند' })).not.toBeInTheDocument()
    expect(journalMocks.reverseJournal).not.toHaveBeenCalled()
  })

  it('submits a reversal with a stable generated Idempotency-Key and correct body, then shows the reversal', async () => {
    const uuidSpy = vi.spyOn(crypto, 'randomUUID').mockReturnValue(IDEMPOTENCY_KEY)
    const today = todayIsoDate()
    const reversalJournal = makeReversalJournal({ posting_date: today })
    journalMocks.reverseJournal.mockResolvedValueOnce({
      journal: reversalJournal,
      idempotent_replay: false,
    })
    renderPage('accountant')

    expect(await screen.findByText('۱۰۰۱ - صندوق')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('شرح (اختیاری)'), {
      target: { value: '  برگشت فروش  ' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'ثبت برگشت سند' }))

    expect(
      await screen.findByText('سند برگشتی شماره ۱۳ با موفقیت ثبت شد.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'مشاهده سند برگشتی' })).toHaveAttribute(
      'href',
      `/journals/${REVERSAL_ID}`,
    )
    expect(journalMocks.reverseJournal).toHaveBeenCalledWith(
      JOURNAL_ID,
      { posting_date: today, description: 'برگشت فروش' },
      IDEMPOTENCY_KEY,
    )
    expect(uuidSpy).toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: 'ثبت برگشت سند' })).not.toBeInTheDocument()
    await waitFor(() => expect(journalMocks.getJournal).toHaveBeenCalledTimes(2))
  })

  it('keeps the same Idempotency-Key on retries and displays server errors without a description', async () => {
    const uuidSpy = vi.spyOn(crypto, 'randomUUID').mockReturnValue(IDEMPOTENCY_KEY)
    journalMocks.reverseJournal
      .mockRejectedValueOnce(
        new ApiError('دوره مالی قفل شده است.', { status: 409, code: 409 }),
      )
      .mockRejectedValueOnce(
        new ApiError('این سند قبلاً برگشت خورده است.', { status: 409, code: 409 }),
      )
      .mockRejectedValueOnce(
        new ApiError('امکان برگشت سند برگشتی وجود ندارد.', { status: 409, code: 409 }),
      )
    renderPage('admin')

    expect(await screen.findByText('۱۰۰۱ - صندوق')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('تاریخ برگشت'), {
      target: { value: '۱۴۰۳/۰۱/۰۵' },
    })

    const submitButton = screen.getByRole('button', { name: 'ثبت برگشت سند' })
    fireEvent.click(submitButton)
    expect(await screen.findByText('دوره مالی قفل شده است.')).toBeInTheDocument()

    fireEvent.click(submitButton)
    expect(await screen.findByText('این سند قبلاً برگشت خورده است.')).toBeInTheDocument()

    fireEvent.click(submitButton)
    expect(await screen.findByText('امکان برگشت سند برگشتی وجود ندارد.')).toBeInTheDocument()

    expect(journalMocks.reverseJournal).toHaveBeenCalledTimes(3)
    for (const call of journalMocks.reverseJournal.mock.calls) {
      expect(call).toEqual([
        JOURNAL_ID,
        { posting_date: '2024-03-24' },
        IDEMPOTENCY_KEY,
      ])
    }
    expect(uuidSpy).toHaveBeenCalledTimes(1)
  })

  it('shows a load error and retries on demand', async () => {
    journalMocks.getJournal.mockRejectedValueOnce(
      new ApiError('مورد درخواستی یافت نشد.', { status: 404, code: 404 }),
    )
    renderPage('admin')

    expect(await screen.findByRole('alert')).toHaveTextContent('مورد درخواستی یافت نشد.')
    expect(screen.queryByText('برگشت سند')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'تلاش دوباره' }))

    expect(await screen.findByText('۱۰۰۱ - صندوق')).toBeInTheDocument()
    expect(journalMocks.getJournal).toHaveBeenCalledTimes(2)
  })

  it('shows a not-found message without calling the API for an invalid journal id', async () => {
    renderPage('admin', 'new')

    expect(await screen.findByText('سند مورد نظر یافت نشد.')).toBeInTheDocument()
    expect(journalMocks.getJournal).not.toHaveBeenCalled()
    expect(screen.queryByRole('button', { name: 'تلاش دوباره' })).not.toBeInTheDocument()
  })
})
