import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/api/accounts'
import type { Journal } from '@/api/journals'
import type { PeriodLock } from '@/api/periods'
import type { TrialBalanceResponse } from '@/api/reports'
import { AuthContext, type AuthContextValue } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import { formatDate, formatDateTime } from '@/lib/format'
import DashboardPage from '@/pages/DashboardPage'

const dashboardMocks = vi.hoisted(() => ({
  getTrialBalance: vi.fn(),
  getAccountLedger: vi.fn(),
  listAccounts: vi.fn(),
  getAccount: vi.fn(),
  createAccount: vi.fn(),
  deactivateAccount: vi.fn(),
  listJournals: vi.fn(),
  getJournal: vi.fn(),
  postJournal: vi.fn(),
  reverseJournal: vi.fn(),
  listPeriodLocks: vi.fn(),
  lockPeriod: vi.fn(),
}))

vi.mock('@/api/reports', () => ({
  getTrialBalance: dashboardMocks.getTrialBalance,
  getAccountLedger: dashboardMocks.getAccountLedger,
}))

vi.mock('@/api/accounts', () => ({
  listAccounts: dashboardMocks.listAccounts,
  getAccount: dashboardMocks.getAccount,
  createAccount: dashboardMocks.createAccount,
  deactivateAccount: dashboardMocks.deactivateAccount,
}))

vi.mock('@/api/journals', () => ({
  listJournals: dashboardMocks.listJournals,
  getJournal: dashboardMocks.getJournal,
  postJournal: dashboardMocks.postJournal,
  reverseJournal: dashboardMocks.reverseJournal,
}))

vi.mock('@/api/periods', () => ({
  listPeriodLocks: dashboardMocks.listPeriodLocks,
  lockPeriod: dashboardMocks.lockPeriod,
}))

type Role = 'admin' | 'accountant' | 'viewer'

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

function renderPage(role: Role = 'admin') {
  return render(
    <MemoryRouter>
      <AuthContext.Provider value={makeAuthValue(role)}>
        <DashboardPage />
      </AuthContext.Provider>
    </MemoryRouter>,
  )
}

function makeAccount(overrides: Partial<Account> = {}): Account {
  return {
    id: 'acc-1',
    code: '1001',
    name: 'صندوق',
    type: 'asset',
    is_active: true,
    created_at: '2026-12-27T12:53:34.94363Z',
    updated_at: '2026-12-27T12:53:34.94363Z',
    ...overrides,
  }
}

function makeJournal(overrides: Partial<Journal> = {}): Journal {
  return {
    id: 'journal-1',
    number: 12,
    posting_date: '2024-03-20',
    description: 'فروش نقدی',
    currency: 'IRR',
    total_debit_minor: 150000,
    total_credit_minor: 150000,
    idempotency_key: 'key-1',
    reversal_of_id: '',
    created_at: '2024-03-20T08:05:00Z',
    lines: [],
    ...overrides,
  }
}

const balancedTrialBalance: TrialBalanceResponse = {
  rows: [],
  total_debit_minor: 150000,
  total_credit_minor: 150000,
  currency: 'IRR',
}

const activeAccounts: Account[] = [
  makeAccount({ id: 'acc-1', code: '1001', name: 'صندوق' }),
  makeAccount({ id: 'acc-2', code: '1002', name: 'بانک' }),
  makeAccount({ id: 'acc-3', code: '1003', name: 'حساب‌های دریافتنی' }),
]

const recentJournals: Journal[] = [
  makeJournal({ id: 'journal-1', number: 12, description: 'فروش نقدی', total_debit_minor: 150000 }),
  makeJournal({ id: 'journal-2', number: 11, description: 'خرید دارایی', total_debit_minor: 200000 }),
  makeJournal({ id: 'journal-3', number: 10, description: 'هزینه اجاره', total_debit_minor: 300000 }),
  makeJournal({ id: 'journal-4', number: 9, description: 'آب و برق', total_debit_minor: 400000 }),
  makeJournal({ id: 'journal-5', number: 8, description: 'حقوق کارکنان', total_debit_minor: 500000 }),
  makeJournal({ id: 'journal-6', number: 7, description: 'سند ششم مخفی', total_debit_minor: 600000 }),
]

const existingLocks: PeriodLock[] = [
  { period: '2026-03', locked_at: '2026-03-15T09:45:00Z' },
  { period: '2026-02', locked_at: '2026-02-15T09:45:00Z' },
]

function mockDefaultData() {
  dashboardMocks.getTrialBalance.mockResolvedValueOnce(balancedTrialBalance)
  dashboardMocks.listAccounts.mockResolvedValueOnce({ items: activeAccounts })
  dashboardMocks.listJournals.mockResolvedValueOnce({ items: recentJournals })
  dashboardMocks.listPeriodLocks.mockResolvedValueOnce({ items: existingLocks })
}

describe('DashboardPage', () => {
  beforeEach(() => {
    Object.values(dashboardMocks).forEach((mock) => mock.mockReset())
  })

  it('renders KPI cards, quick access links, recent journals and period locks', async () => {
    mockDefaultData()
    renderPage('admin')

    expect(screen.getByRole('heading', { name: 'داشبورد' })).toBeInTheDocument()

    const quickAccess = screen.getByRole('region', { name: 'دسترسی سریع' })
    expect(within(quickAccess).getByRole('link', { name: 'ثبت سند جدید' })).toHaveAttribute(
      'href',
      '/journals/new',
    )
    expect(within(quickAccess).getByRole('link', { name: 'حساب‌ها' })).toHaveAttribute(
      'href',
      '/accounts',
    )
    expect(within(quickAccess).getByRole('link', { name: 'تراز آزمایشی' })).toHaveAttribute(
      'href',
      '/reports/trial-balance',
    )

    const trialBalanceRegion = screen.getByRole('region', { name: 'تراز آزمایشی' })
    expect(await within(trialBalanceRegion).findByText('متوازن')).toBeInTheDocument()
    expect(within(trialBalanceRegion).getByText('جمع بدهکار')).toBeInTheDocument()
    expect(within(trialBalanceRegion).getByText('جمع بستانکار')).toBeInTheDocument()
    expect(within(trialBalanceRegion).getAllByText('۱۵۰٬۰۰۰ ریال')).toHaveLength(2)

    const accountsRegion = screen.getByRole('region', { name: 'حساب‌های فعال' })
    expect(await within(accountsRegion).findByText('۳ حساب فعال')).toBeInTheDocument()

    const locksCountRegion = screen.getByRole('region', { name: 'دوره‌های قفل‌شده' })
    expect(await within(locksCountRegion).findByText('۲ دوره قفل‌شده')).toBeInTheDocument()

    const journalsRegion = screen.getByRole('region', { name: 'اسناد اخیر' })
    expect(await within(journalsRegion).findByText('فروش نقدی')).toBeInTheDocument()
    expect(within(journalsRegion).getByRole('columnheader', { name: 'شماره' })).toBeInTheDocument()
    expect(within(journalsRegion).getByRole('columnheader', { name: 'تاریخ' })).toBeInTheDocument()
    expect(within(journalsRegion).getByRole('columnheader', { name: 'شرح' })).toBeInTheDocument()
    expect(within(journalsRegion).getByRole('columnheader', { name: 'جمع' })).toBeInTheDocument()
    expect(within(journalsRegion).getByRole('columnheader', { name: 'جزئیات' })).toBeInTheDocument()
    expect(within(journalsRegion).getByText('۱۲')).toBeInTheDocument()
    expect(within(journalsRegion).getAllByText(formatDate('2024-03-20')).length).toBeGreaterThan(0)
    expect(within(journalsRegion).getByText('۱۵۰٬۰۰۰ ریال')).toBeInTheDocument()
    const detailLinks = within(journalsRegion).getAllByRole('link', { name: 'جزئیات' })
    expect(detailLinks).toHaveLength(5)
    expect(detailLinks[0]).toHaveAttribute('href', '/journals/journal-1')
    expect(within(journalsRegion).queryByText('سند ششم مخفی')).not.toBeInTheDocument()

    const periodLocksRegion = screen.getByRole('region', { name: 'قفل دوره‌ها' })
    expect(await within(periodLocksRegion).findByText('۲۰۲۶-۰۳')).toBeInTheDocument()
    expect(within(periodLocksRegion).getByText('۲۰۲۶-۰۲')).toBeInTheDocument()
    const firstLockedAt = within(periodLocksRegion).getByText(
      formatDateTime(existingLocks[0].locked_at),
    )
    expect(firstLockedAt.textContent).not.toMatch(/[0-9]/)
    expect(
      within(periodLocksRegion).getByText(formatDateTime(existingLocks[1].locked_at)),
    ).toBeInTheDocument()

    expect(within(periodLocksRegion).getByLabelText('دوره جدید')).toBeInTheDocument()
    expect(within(periodLocksRegion).getByRole('button', { name: 'قفل دوره' })).toBeInTheDocument()
    expect(within(periodLocksRegion).getByRole('button', { name: 'به‌روزرسانی' })).toBeInTheDocument()

    expect(dashboardMocks.getTrialBalance).toHaveBeenCalledWith()
    expect(dashboardMocks.listAccounts).toHaveBeenCalledWith({
      limit: 100,
      includeInactive: false,
    })
    expect(dashboardMocks.listJournals).toHaveBeenCalledWith({ limit: 5 })
    expect(dashboardMocks.listPeriodLocks).toHaveBeenCalledTimes(1)
  })

  it('shows an unbalanced status when trial balance totals differ', async () => {
    dashboardMocks.getTrialBalance.mockResolvedValueOnce({
      ...balancedTrialBalance,
      total_debit_minor: 150000,
      total_credit_minor: 140000,
    })
    dashboardMocks.listAccounts.mockResolvedValueOnce({ items: activeAccounts })
    dashboardMocks.listJournals.mockResolvedValueOnce({ items: recentJournals })
    dashboardMocks.listPeriodLocks.mockResolvedValueOnce({ items: existingLocks })
    renderPage('admin')

    const trialBalanceRegion = screen.getByRole('region', { name: 'تراز آزمایشی' })
    expect(await within(trialBalanceRegion).findByText('نامتوازن')).toBeInTheDocument()
    expect(within(trialBalanceRegion).getByText('۱۵۰٬۰۰۰ ریال')).toBeInTheDocument()
    expect(within(trialBalanceRegion).getByText('۱۴۰٬۰۰۰ ریال')).toBeInTheDocument()
  })

  it('shows independent loading indicators before each section resolves', () => {
    dashboardMocks.getTrialBalance.mockReturnValue(new Promise(() => {}))
    dashboardMocks.listAccounts.mockReturnValue(new Promise(() => {}))
    dashboardMocks.listJournals.mockReturnValue(new Promise(() => {}))
    dashboardMocks.listPeriodLocks.mockReturnValue(new Promise(() => {}))
    renderPage('admin')

    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری تراز آزمایشی' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری حساب‌های فعال' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری اسناد اخیر' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری دوره‌های قفل‌شده' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری تعداد دوره‌های قفل‌شده' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'دسترسی سریع' })).toBeInTheDocument()
  })

  it('keeps other sections working when trial balance fails and retries only that section', async () => {
    dashboardMocks.getTrialBalance
      .mockRejectedValueOnce(
        new ApiError('خطای تراز آزمایشی', { status: 500, code: 500 }),
      )
      .mockResolvedValueOnce(balancedTrialBalance)
    dashboardMocks.listAccounts.mockResolvedValueOnce({ items: [] })
    dashboardMocks.listJournals.mockResolvedValueOnce({ items: [] })
    dashboardMocks.listPeriodLocks.mockResolvedValueOnce({ items: [] })
    renderPage('admin')

    const trialBalanceRegion = screen.getByRole('region', { name: 'تراز آزمایشی' })
    expect(await within(trialBalanceRegion).findByText('خطای تراز آزمایشی')).toBeInTheDocument()
    expect(
      await screen.findByRole('region', { name: 'حساب‌های فعال' }),
    ).toHaveTextContent('۰ حساب فعال')
    expect(await screen.findByText('۰ دوره قفل‌شده')).toBeInTheDocument()
    expect(await screen.findByText('سندی ثبت نشده است')).toBeInTheDocument()
    expect(screen.getByText('هنوز هیچ سندی ثبت نشده است.')).toBeInTheDocument()
    expect(screen.getByText('دوره‌ای قفل نشده است')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'ثبت سند جدید' })).toBeInTheDocument()

    fireEvent.click(within(trialBalanceRegion).getByRole('button', { name: 'تلاش دوباره' }))

    expect(await within(trialBalanceRegion).findByText('متوازن')).toBeInTheDocument()
    expect(dashboardMocks.getTrialBalance).toHaveBeenCalledTimes(2)
  })

  it('keeps KPIs and quick access visible when journals and period locks fail', async () => {
    dashboardMocks.getTrialBalance.mockResolvedValueOnce(balancedTrialBalance)
    dashboardMocks.listAccounts.mockResolvedValueOnce({ items: activeAccounts })
    dashboardMocks.listJournals.mockRejectedValueOnce(
      new ApiError('خطای اسناد اخیر', { status: 500, code: 500 }),
    )
    dashboardMocks.listPeriodLocks.mockRejectedValueOnce(
      new ApiError('خطای دوره‌ها', { status: 500, code: 500 }),
    )
    renderPage('admin')

    const journalsRegion = screen.getByRole('region', { name: 'اسناد اخیر' })
    expect(await within(journalsRegion).findByText('خطای اسناد اخیر')).toBeInTheDocument()

    const periodLocksRegion = screen.getByRole('region', { name: 'قفل دوره‌ها' })
    expect(await within(periodLocksRegion).findByText('خطای دوره‌ها')).toBeInTheDocument()
    expect(
      within(screen.getByRole('region', { name: 'دوره‌های قفل‌شده' })).getByText('خطای دوره‌ها'),
    ).toBeInTheDocument()

    const trialBalanceRegion = screen.getByRole('region', { name: 'تراز آزمایشی' })
    expect(await within(trialBalanceRegion).findByText('متوازن')).toBeInTheDocument()
    expect(await screen.findByText('۳ حساب فعال')).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'دسترسی سریع' })).toBeInTheDocument()
  })

  it.each(['accountant', 'viewer'] as const)(
    'hides the lock period form for %s while showing locked periods',
    async (role) => {
      mockDefaultData()
      renderPage(role)

      const periodLocksRegion = screen.getByRole('region', { name: 'قفل دوره‌ها' })
      expect(await within(periodLocksRegion).findByText('۲۰۲۶-۰۳')).toBeInTheDocument()
      expect(within(periodLocksRegion).queryByLabelText('دوره جدید')).not.toBeInTheDocument()
      expect(
        within(periodLocksRegion).queryByRole('button', { name: 'قفل دوره' }),
      ).not.toBeInTheDocument()
      expect(
        within(periodLocksRegion).getByRole('button', { name: 'به‌روزرسانی' }),
      ).toBeInTheDocument()

      const newJournalLink = screen.queryByRole('link', { name: 'ثبت سند جدید' })
      if (role === 'accountant') {
        expect(newJournalLink).toBeInTheDocument()
      } else {
        expect(newJournalLink).not.toBeInTheDocument()
      }
      expect(screen.getByRole('link', { name: 'حساب‌ها' })).toBeInTheDocument()
      expect(screen.getByRole('link', { name: 'تراز آزمایشی' })).toBeInTheDocument()
    },
  )

  it('normalizes Persian digits, submits lockPeriod and refreshes the period locks list', async () => {
    dashboardMocks.getTrialBalance.mockResolvedValueOnce(balancedTrialBalance)
    dashboardMocks.listAccounts.mockResolvedValueOnce({ items: activeAccounts })
    dashboardMocks.listJournals.mockResolvedValueOnce({ items: recentJournals })
    const newLock: PeriodLock = { period: '1405-03', locked_at: '2026-04-10T10:00:00Z' }
    dashboardMocks.listPeriodLocks
      .mockResolvedValueOnce({ items: existingLocks })
      .mockResolvedValueOnce({ items: [newLock, ...existingLocks] })
    dashboardMocks.lockPeriod.mockResolvedValueOnce(newLock)
    renderPage('admin')

    const periodLocksRegion = screen.getByRole('region', { name: 'قفل دوره‌ها' })
    expect(await within(periodLocksRegion).findByText('۲۰۲۶-۰۳')).toBeInTheDocument()

    fireEvent.change(within(periodLocksRegion).getByLabelText('دوره جدید'), {
      target: { value: ' ۱۴۰۵-۰۳ ' },
    })
    fireEvent.click(within(periodLocksRegion).getByRole('button', { name: 'قفل دوره' }))

    await waitFor(() =>
      expect(dashboardMocks.lockPeriod).toHaveBeenCalledWith('1405-03'),
    )
    expect(
      await within(periodLocksRegion).findByText('دوره ۱۴۰۵-۰۳ با موفقیت قفل شد.'),
    ).toBeInTheDocument()
    expect(within(periodLocksRegion).getByLabelText('دوره جدید')).toHaveValue('')
    await waitFor(() => expect(dashboardMocks.listPeriodLocks).toHaveBeenCalledTimes(2))
    expect(await within(periodLocksRegion).findByText('۱۴۰۵-۰۳')).toBeInTheDocument()
    expect(await screen.findByText('۳ دوره قفل‌شده')).toBeInTheDocument()
  })

  it('does not call lockPeriod when the period format is invalid', async () => {
    mockDefaultData()
    renderPage('admin')

    await screen.findByText('۲۰۲۶-۰۳')
    fireEvent.change(screen.getByLabelText('دوره جدید'), { target: { value: '۱۴۰۵-۱۳' } })
    fireEvent.click(screen.getByRole('button', { name: 'قفل دوره' }))

    expect(screen.getByText(/فرمت دوره باید YYYY-MM باشد/)).toBeInTheDocument()
    expect(dashboardMocks.lockPeriod).not.toHaveBeenCalled()
    expect(dashboardMocks.listPeriodLocks).toHaveBeenCalledTimes(1)
  })

  it('shows the server error when locking a period fails', async () => {
    dashboardMocks.getTrialBalance.mockResolvedValueOnce(balancedTrialBalance)
    dashboardMocks.listAccounts.mockResolvedValueOnce({ items: activeAccounts })
    dashboardMocks.listJournals.mockResolvedValueOnce({ items: recentJournals })
    dashboardMocks.listPeriodLocks.mockResolvedValueOnce({ items: existingLocks })
    dashboardMocks.lockPeriod.mockRejectedValueOnce(
      new ApiError('این دوره قبلاً قفل شده است.', { status: 409, code: 409 }),
    )
    renderPage('admin')

    await screen.findByText('۲۰۲۶-۰۳')
    fireEvent.change(screen.getByLabelText('دوره جدید'), { target: { value: '2026-03' } })
    fireEvent.click(screen.getByRole('button', { name: 'قفل دوره' }))

    expect(await screen.findByText('این دوره قبلاً قفل شده است.')).toBeInTheDocument()
    expect(dashboardMocks.lockPeriod).toHaveBeenCalledWith('2026-03')
    expect(dashboardMocks.listPeriodLocks).toHaveBeenCalledTimes(1)
    expect(screen.queryByText(/با موفقیت قفل شد/)).not.toBeInTheDocument()
  })
})
