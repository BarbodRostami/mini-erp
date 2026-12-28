import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Journal } from '@/api/journals'
import { AuthContext, type AuthContextValue } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import JournalsPage from '@/pages/JournalsPage'

const apiMocks = vi.hoisted(() => ({
  listJournals: vi.fn(),
  getJournal: vi.fn(),
  postJournal: vi.fn(),
  reverseJournal: vi.fn(),
}))

vi.mock('@/api/journals', () => ({
  listJournals: apiMocks.listJournals,
  getJournal: apiMocks.getJournal,
  postJournal: apiMocks.postJournal,
  reverseJournal: apiMocks.reverseJournal,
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
        <JournalsPage />
      </AuthContext.Provider>
    </MemoryRouter>,
  )
}

function makeJournal(overrides: Partial<Journal> = {}): Journal {
  return {
    id: 'j-12',
    number: 12,
    posting_date: '2024-03-20',
    description: 'فروش نقدی',
    currency: 'IRR',
    total_debit_minor: 120000,
    total_credit_minor: 120000,
    idempotency_key: 'key-12',
    reversal_of_id: '',
    created_at: '2024-03-20T08:05:00Z',
    lines: [
      {
        id: 'line-1',
        account_id: 'acc-cash',
        side: 'debit',
        amount_minor: 120000,
        description: 'نقد',
        line_no: 1,
      },
      {
        id: 'line-2',
        account_id: 'acc-sales',
        side: 'credit',
        amount_minor: 120000,
        description: 'فروش',
        line_no: 2,
      },
    ],
    ...overrides,
  }
}

const saleJournal = makeJournal()
const reversalJournal = makeJournal({
  id: 'j-13',
  number: 13,
  posting_date: '2024-03-21',
  description: 'برگشت فروش نقدی',
  total_debit_minor: 50000,
  total_credit_minor: 50000,
  reversal_of_id: 'j-original',
})

describe('JournalsPage', () => {
  beforeEach(() => {
    apiMocks.listJournals.mockReset()
    apiMocks.getJournal.mockReset()
    apiMocks.postJournal.mockReset()
    apiMocks.reverseJournal.mockReset()
  })

  it('renders the journals table with Jalali dates, Persian amounts, reversal status and links', async () => {
    apiMocks.listJournals.mockResolvedValueOnce({ items: [saleJournal, reversalJournal] })
    renderPage('admin')

    expect(screen.getByRole('heading', { name: 'اسناد حسابداری' })).toBeInTheDocument()
    expect(await screen.findByText('فروش نقدی')).toBeInTheDocument()

    expect(screen.getByRole('columnheader', { name: 'شماره' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'تاریخ' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'ارز' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'جمع بدهکار' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'جمع بستانکار' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'وضعیت' })).toBeInTheDocument()

    expect(screen.getByRole('link', { name: '۱۲' })).toHaveAttribute('href', '/journals/j-12')
    expect(screen.getByRole('link', { name: '۱۳' })).toHaveAttribute('href', '/journals/j-13')
    expect(screen.getByText('۱۴۰۳/۰۱/۰۱')).toBeInTheDocument()
    expect(screen.getByText('۱۴۰۳/۰۱/۰۲')).toBeInTheDocument()
    expect(screen.getByText('برگشت فروش نقدی')).toBeInTheDocument()
    expect(screen.getAllByText('ریال')).toHaveLength(2)
    expect(screen.getAllByText('۱۲۰٬۰۰۰ ریال')).toHaveLength(2)
    expect(screen.getAllByText('۵۰٬۰۰۰ ریال')).toHaveLength(2)
    expect(screen.getByText('ثبت‌شده')).toBeInTheDocument()
    expect(screen.getByText('برگشتی')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'سند اصلی' })).toHaveAttribute(
      'href',
      '/journals/j-original',
    )
    expect(screen.getByRole('link', { name: 'ثبت سند جدید' })).toHaveAttribute(
      'href',
      '/journals/new',
    )
    expect(apiMocks.listJournals).toHaveBeenCalledWith({ limit: 10, offset: 0 })
  })

  it('shows a loading spinner and an empty state when there are no journals', async () => {
    let resolveList: ((value: { items: Journal[] }) => void) | undefined
    apiMocks.listJournals.mockReturnValueOnce(
      new Promise<{ items: Journal[] }>((resolve) => {
        resolveList = resolve
      }),
    )
    renderPage('accountant')

    expect(screen.getByRole('status', { name: 'در حال بارگذاری اسناد' })).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    await act(async () => {
      resolveList?.({ items: [] })
    })

    expect(await screen.findByText('سندی یافت نشد')).toBeInTheDocument()
    expect(screen.getByText('هنوز سندی ثبت نشده است.')).toBeInTheDocument()
  })

  it('applies Gregorian ISO date filters from Jalali inputs, validates the range and resets filters', async () => {
    apiMocks.listJournals.mockResolvedValue({ items: [saleJournal] })
    renderPage('admin')
    expect(await screen.findByText('فروش نقدی')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('از تاریخ'), { target: { value: '۱۴۰۳/۰۱/۱۰' } })
    fireEvent.change(screen.getByLabelText('تا تاریخ'), { target: { value: '۱۴۰۳/۰۱/۰۱' } })
    fireEvent.click(screen.getByRole('button', { name: 'اعمال فیلتر' }))

    expect(
      await screen.findByText('تاریخ شروع نباید بعد از تاریخ پایان باشد.'),
    ).toBeInTheDocument()
    expect(apiMocks.listJournals).toHaveBeenCalledTimes(1)

    fireEvent.change(screen.getByLabelText('از تاریخ'), { target: { value: '۱۴۰۳/۰۱/۰۱' } })
    fireEvent.change(screen.getByLabelText('تا تاریخ'), { target: { value: '۱۴۰۳/۰۱/۱۰' } })
    fireEvent.click(screen.getByRole('button', { name: 'اعمال فیلتر' }))

    await waitFor(() =>
      expect(apiMocks.listJournals).toHaveBeenLastCalledWith({
        limit: 10,
        offset: 0,
        fromDate: '2024-03-20',
        toDate: '2024-03-29',
      }),
    )
    expect(screen.queryByText('تاریخ شروع نباید بعد از تاریخ پایان باشد.')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'حذف فیلتر' }))

    await waitFor(() =>
      expect(apiMocks.listJournals).toHaveBeenLastCalledWith({ limit: 10, offset: 0 }),
    )
    expect(screen.getByLabelText('از تاریخ')).toHaveValue('')
    expect(screen.getByLabelText('تا تاریخ')).toHaveValue('')
  })

  it('paginates with limit/offset and resets to the first page when filters are applied', async () => {
    const firstPage = Array.from({ length: 10 }, (_, index) =>
      makeJournal({
        id: `page1-${index + 1}`,
        number: index + 1,
        description: `سند ${index + 1}`,
      }),
    )
    const secondPage = [
      makeJournal({ id: 'page2-1', number: 11, description: 'سند یازدهم' }),
    ]
    apiMocks.listJournals.mockImplementation(async (params: { offset?: number }) => ({
      items: params.offset === 10 ? secondPage : firstPage,
    }))
    renderPage('admin')

    expect(await screen.findByText('سند 1')).toBeInTheDocument()
    expect(screen.getByText('صفحه ۱')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'صفحه قبل' })).toBeDisabled()

    fireEvent.click(screen.getByRole('button', { name: 'صفحه بعد' }))

    expect(await screen.findByText('سند یازدهم')).toBeInTheDocument()
    expect(apiMocks.listJournals).toHaveBeenLastCalledWith({ limit: 10, offset: 10 })
    expect(screen.getByText('صفحه ۲')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'صفحه بعد' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'صفحه قبل' })).toBeEnabled()

    fireEvent.change(screen.getByLabelText('از تاریخ'), { target: { value: '۱۴۰۳/۰۱/۱۱' } })
    fireEvent.click(screen.getByRole('button', { name: 'اعمال فیلتر' }))

    expect(await screen.findByText('سند 1')).toBeInTheDocument()
    await waitFor(() =>
      expect(apiMocks.listJournals).toHaveBeenLastCalledWith({
        limit: 10,
        offset: 0,
        fromDate: '2024-03-30',
      }),
    )
    expect(screen.getByText('صفحه ۱')).toBeInTheDocument()
  })

  it('shows the API error for a failed list request and retries on demand', async () => {
    apiMocks.listJournals
      .mockRejectedValueOnce(new ApiError('خطای داخلی سرور رخ داد.', { status: 500, code: 500 }))
      .mockResolvedValueOnce({ items: [saleJournal] })
    renderPage('admin')

    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور رخ داد.')
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'تلاش دوباره' }))
    expect(await screen.findByText('فروش نقدی')).toBeInTheDocument()
    expect(apiMocks.listJournals).toHaveBeenCalledTimes(2)
  })

  it('hides the new journal link for viewers', async () => {
    apiMocks.listJournals.mockResolvedValueOnce({ items: [saleJournal] })
    renderPage('viewer')

    expect(await screen.findByText('فروش نقدی')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'ثبت سند جدید' })).not.toBeInTheDocument()
  })
})
