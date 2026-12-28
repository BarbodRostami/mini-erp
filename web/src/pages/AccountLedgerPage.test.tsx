import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/api/accounts'
import type { AccountLedgerResponse } from '@/api/reports'
import { ApiError } from '@/lib/api'
import AccountLedgerPage from '@/pages/AccountLedgerPage'

const accountMocks = vi.hoisted(() => ({
  getAccount: vi.fn(),
}))

const reportMocks = vi.hoisted(() => ({
  getTrialBalance: vi.fn(),
  getAccountLedger: vi.fn(),
}))

vi.mock('@/api/accounts', () => ({
  getAccount: accountMocks.getAccount,
}))

vi.mock('@/api/reports', () => ({
  getTrialBalance: reportMocks.getTrialBalance,
  getAccountLedger: reportMocks.getAccountLedger,
}))

function renderPage(id: string = 'acc-cash') {
  return render(
    <MemoryRouter initialEntries={[`/accounts/${id}/ledger`]}>
      <Routes>
        <Route path="/accounts/:id/ledger" element={<AccountLedgerPage />} />
      </Routes>
    </MemoryRouter>,
  )
}

const account: Account = {
  id: 'acc-cash',
  code: '1001',
  name: 'صندوق',
  type: 'asset',
  is_active: true,
  created_at: '2024-03-01T08:00:00Z',
  updated_at: '2024-03-01T08:00:00Z',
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
    {
      journal_id: 'j-2',
      journal_number: 13,
      posting_date: '2024-03-21',
      journal_description: 'پرداخت اجاره',
      line_description: 'اجاره ماهانه',
      side: 'credit',
      amount_minor: 30000,
      running_balance_minor: 120000,
    },
  ],
  opening_balance_minor: 50000,
  closing_balance_minor: 120000,
  currency: 'IRR',
}

describe('AccountLedgerPage', () => {
  beforeEach(() => {
    accountMocks.getAccount.mockReset()
    reportMocks.getTrialBalance.mockReset()
    reportMocks.getAccountLedger.mockReset()

    accountMocks.getAccount.mockResolvedValue(account)
    reportMocks.getAccountLedger.mockResolvedValue(ledger)
  })

  it('renders the account info, opening/entries/closing, Jalali dates, amounts and journal links', async () => {
    renderPage()

    expect(screen.getByRole('heading', { name: 'دفتر کل حساب' })).toBeInTheDocument()
    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()
    expect(screen.getByText('صندوق')).toBeInTheDocument()
    expect(screen.getByText('دارایی')).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'بازگشت به تراز آزمایشی' }),
    ).toHaveAttribute('href', '/reports/trial-balance')

    expect(screen.getByText('مانده ابتدایی')).toBeInTheDocument()
    expect(screen.getByText('مانده پایانی')).toBeInTheDocument()
    expect(screen.getByText('۵۰٬۰۰۰ ریال')).toBeInTheDocument()
    expect(screen.getAllByText('۱۲۰٬۰۰۰ ریال').length).toBeGreaterThanOrEqual(2)

    expect(screen.getByRole('columnheader', { name: 'تاریخ' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'شماره سند' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'شرح سند' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'شرح سطر' })).toBeInTheDocument()
    expect(
      screen.getByRole('columnheader', { name: 'بدهکار/بستانکار' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'مبلغ' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'مانده جاری' })).toBeInTheDocument()

    expect(screen.getByText('۱۴۰۳/۰۱/۰۱')).toBeInTheDocument()
    expect(screen.getByText('۱۴۰۳/۰۱/۰۲')).toBeInTheDocument()
    expect(screen.getByText('فروش نقدی')).toBeInTheDocument()
    expect(screen.getByText('دریافت نقد')).toBeInTheDocument()
    expect(screen.getByText('پرداخت اجاره')).toBeInTheDocument()
    expect(screen.getByText('اجاره ماهانه')).toBeInTheDocument()
    expect(screen.getByText('بدهکار')).toBeInTheDocument()
    expect(screen.getByText('بستانکار')).toBeInTheDocument()
    expect(screen.getByText('۱۰۰٬۰۰۰ ریال')).toBeInTheDocument()
    expect(screen.getByText('۳۰٬۰۰۰ ریال')).toBeInTheDocument()

    const firstJournalLink = screen.getByRole('link', { name: '۱۲' })
    expect(firstJournalLink).toHaveAttribute('href', '/journals/j-1')
    expect(screen.getByRole('link', { name: '۱۳' })).toHaveAttribute('href', '/journals/j-2')

    expect(accountMocks.getAccount).toHaveBeenCalledWith('acc-cash')
    expect(reportMocks.getAccountLedger).toHaveBeenCalledWith('acc-cash', {})
  })

  it('validates from_date <= to_date, sends applied filters and does not request on an invalid range', async () => {
    renderPage()
    expect(await screen.findByText('صندوق')).toBeInTheDocument()
    expect(screen.getByText('دریافت نقد')).toBeInTheDocument()
    expect(reportMocks.getAccountLedger).toHaveBeenCalledTimes(1)

    fireEvent.change(screen.getByLabelText('از تاریخ'), {
      target: { value: '۱۴۰۳/۰۱/۱۰' },
    })
    fireEvent.change(screen.getByLabelText('تا تاریخ'), {
      target: { value: '۱۴۰۳/۰۱/۰۱' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'اعمال فیلتر' }))

    expect(
      await screen.findByText('تاریخ شروع نباید بعد از تاریخ پایان باشد.'),
    ).toBeInTheDocument()
    expect(reportMocks.getAccountLedger).toHaveBeenCalledTimes(1)

    fireEvent.change(screen.getByLabelText('از تاریخ'), {
      target: { value: '۱۴۰۳/۰۱/۰۱' },
    })
    fireEvent.change(screen.getByLabelText('تا تاریخ'), {
      target: { value: '۱۴۰۳/۰۱/۱۰' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'اعمال فیلتر' }))

    await waitFor(() =>
      expect(reportMocks.getAccountLedger).toHaveBeenLastCalledWith('acc-cash', {
        fromDate: '2024-03-20',
        toDate: '2024-03-29',
      }),
    )
    expect(
      screen.queryByText('تاریخ شروع نباید بعد از تاریخ پایان باشد.'),
    ).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'حذف فیلتر' }))

    await waitFor(() =>
      expect(reportMocks.getAccountLedger).toHaveBeenLastCalledWith('acc-cash', {}),
    )
    expect(screen.getByLabelText('از تاریخ')).toHaveValue('')
    expect(screen.getByLabelText('تا تاریخ')).toHaveValue('')
  })

  it('shows ACCOUNT_NOT_FOUND errors and retries on demand', async () => {
    accountMocks.getAccount.mockRejectedValueOnce(
      new ApiError('حساب مورد نظر یافت نشد.', { status: 404, code: 404 }),
    )
    renderPage()

    expect(await screen.findByRole('alert')).toHaveTextContent('حساب مورد نظر یافت نشد.')
    expect(screen.queryByText('اطلاعات حساب')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'تلاش دوباره' }))

    expect(await screen.findByText('صندوق')).toBeInTheDocument()
    expect(accountMocks.getAccount).toHaveBeenCalledTimes(2)
  })

  it('shows a ledger request error and retries on demand', async () => {
    reportMocks.getAccountLedger.mockRejectedValueOnce(
      new ApiError('خطای داخلی سرور رخ داد.', { status: 500, code: 500 }),
    )
    renderPage()

    expect(await screen.findByText('اطلاعات حساب')).toBeInTheDocument()
    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('خطای داخلی سرور رخ داد.')
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    fireEvent.click(within(alert).getByRole('button', { name: 'تلاش دوباره' }))

    expect(await screen.findByText('دریافت نقد')).toBeInTheDocument()
    expect(reportMocks.getAccountLedger).toHaveBeenCalledTimes(2)
    expect(accountMocks.getAccount).toHaveBeenCalledTimes(1)
  })

  it('shows a loading state and an empty state for a ledger with no entries', async () => {
    let resolveLedger: ((value: AccountLedgerResponse) => void) | undefined
    reportMocks.getAccountLedger.mockReturnValueOnce(
      new Promise<AccountLedgerResponse>((resolve) => {
        resolveLedger = resolve
      }),
    )
    renderPage()

    expect(await screen.findByText('اطلاعات حساب')).toBeInTheDocument()
    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری دفتر کل' }),
    ).toBeInTheDocument()

    await act(async () => {
      resolveLedger?.({
        entries: [],
        opening_balance_minor: 0,
        closing_balance_minor: 0,
        currency: 'IRR',
      })
    })

    expect(await screen.findByText('سندی یافت نشد')).toBeInTheDocument()
    expect(screen.getByText('برای این حساب هنوز گردشی ثبت نشده است.')).toBeInTheDocument()
    expect(screen.getAllByText('۰ ریال').length).toBeGreaterThanOrEqual(2)
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })
})
