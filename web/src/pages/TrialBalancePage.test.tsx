import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { TrialBalanceResponse } from '@/api/reports'
import { ApiError } from '@/lib/api'
import TrialBalancePage from '@/pages/TrialBalancePage'

const reportMocks = vi.hoisted(() => ({
  getTrialBalance: vi.fn(),
  getAccountLedger: vi.fn(),
}))

vi.mock('@/api/reports', () => ({
  getTrialBalance: reportMocks.getTrialBalance,
  getAccountLedger: reportMocks.getAccountLedger,
}))

function renderPage() {
  return render(
    <MemoryRouter>
      <TrialBalancePage />
    </MemoryRouter>,
  )
}

const balancedReport: TrialBalanceResponse = {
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
    {
      account_id: 'acc-payable',
      account_code: '2001',
      account_name: 'حساب‌های پرداختنی',
      account_type: 'liability',
      debit_minor: 0,
      credit_minor: 50000,
      balance_minor: -50000,
    },
    {
      account_id: 'acc-capital',
      account_code: '3001',
      account_name: 'سرمایه مالکان',
      account_type: 'equity',
      debit_minor: 0,
      credit_minor: 100000,
      balance_minor: -100000,
    },
  ],
  total_debit_minor: 150000,
  total_credit_minor: 150000,
  currency: 'IRR',
}

describe('TrialBalancePage', () => {
  beforeEach(() => {
    reportMocks.getTrialBalance.mockReset()
    reportMocks.getAccountLedger.mockReset()
  })

  it('renders rows, totals, balanced indicator, Persian amounts and ledger links', async () => {
    reportMocks.getTrialBalance.mockResolvedValueOnce(balancedReport)
    renderPage()

    expect(screen.getByRole('heading', { name: 'تراز آزمایشی' })).toBeInTheDocument()
    expect(await screen.findByText('صندوق')).toBeInTheDocument()

    expect(screen.getByRole('columnheader', { name: 'کد حساب' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'نام حساب' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'نوع' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'بدهکار' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'بستانکار' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'مانده' })).toBeInTheDocument()

    expect(screen.getByText('۱۰۰۱')).toBeInTheDocument()
    expect(screen.getByText('دارایی')).toBeInTheDocument()
    expect(screen.getByText('حساب‌های پرداختنی')).toBeInTheDocument()
    expect(screen.getByText('بدهی')).toBeInTheDocument()
    expect(screen.getByText('-۵۰٬۰۰۰ ریال')).toBeInTheDocument()
    expect(screen.getByText('متوازن')).toBeInTheDocument()
    expect(screen.getByText('جمع کل')).toBeInTheDocument()
    expect(screen.getAllByText('۱۵۰٬۰۰۰ ریال').length).toBeGreaterThanOrEqual(2)

    const ledgerLinks = screen.getAllByRole('link', { name: 'دفتر کل' })
    expect(ledgerLinks).toHaveLength(3)
    expect(ledgerLinks[0]).toHaveAttribute('href', '/accounts/acc-cash/ledger')
    expect(ledgerLinks[1]).toHaveAttribute('href', '/accounts/acc-payable/ledger')
    expect(reportMocks.getTrialBalance).toHaveBeenCalledWith(undefined)
  })

  it('shows an unbalanced indicator when total debits and credits differ', async () => {
    reportMocks.getTrialBalance.mockResolvedValueOnce({
      ...balancedReport,
      total_debit_minor: 150000,
      total_credit_minor: 140000,
    })
    renderPage()

    expect(await screen.findByText('نامتوازن')).toBeInTheDocument()
    expect(screen.getByText('۱۰٬۰۰۰ ریال')).toBeInTheDocument()
  })

  it('filters by as_of_date with the Jalali date input and clears the filter', async () => {
    reportMocks.getTrialBalance.mockResolvedValue(balancedReport)
    renderPage()
    expect(await screen.findByText('صندوق')).toBeInTheDocument()
    expect(reportMocks.getTrialBalance).toHaveBeenCalledTimes(1)

    fireEvent.change(screen.getByLabelText('تا تاریخ'), {
      target: { value: '۱۴۰۳/۰۱/۰۱' },
    })

    await waitFor(() =>
      expect(reportMocks.getTrialBalance).toHaveBeenLastCalledWith('2024-03-20'),
    )
    expect(screen.getByRole('button', { name: 'پاک کردن' })).toBeInTheDocument()
    expect(screen.getByLabelText('تا تاریخ')).toHaveValue('۱۴۰۳/۰۱/۰۱')

    fireEvent.click(screen.getByRole('button', { name: 'پاک کردن' }))

    await waitFor(() =>
      expect(reportMocks.getTrialBalance).toHaveBeenLastCalledWith(undefined),
    )
    expect(screen.getByLabelText('تا تاریخ')).toHaveValue('')
    expect(screen.queryByRole('button', { name: 'پاک کردن' })).not.toBeInTheDocument()
  })

  it('filters the rendered rows locally by code or name', async () => {
    reportMocks.getTrialBalance.mockResolvedValueOnce(balancedReport)
    renderPage()
    expect(await screen.findByText('صندوق')).toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('جست‌وجو'), { target: { value: 'سرمایه' } })

    expect(screen.queryByText('صندوق')).not.toBeInTheDocument()
    expect(screen.getByText('سرمایه مالکان')).toBeInTheDocument()
    expect(screen.queryByRole('link', { name: 'دفتر کل' })).toHaveAttribute(
      'href',
      '/accounts/acc-capital/ledger',
    )

    fireEvent.change(screen.getByLabelText('جست‌وجو'), { target: { value: 'ناموجود' } })
    expect(screen.getByText('نتیجه‌ای یافت نشد')).toBeInTheDocument()
  })

  it('shows loading and an empty state when there are no rows', async () => {
    let resolveReport: ((value: TrialBalanceResponse) => void) | undefined
    reportMocks.getTrialBalance.mockReturnValueOnce(
      new Promise<TrialBalanceResponse>((resolve) => {
        resolveReport = resolve
      }),
    )
    renderPage()

    expect(
      screen.getByRole('status', { name: 'در حال بارگذاری تراز آزمایشی' }),
    ).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    await act(async () => {
      resolveReport?.({
        rows: [],
        total_debit_minor: 0,
        total_credit_minor: 0,
        currency: 'IRR',
      })
    })

    expect(await screen.findByText('سندی یافت نشد')).toBeInTheDocument()
    expect(screen.getByText('هنوز سندی ثبت نشده است.')).toBeInTheDocument()
  })

  it('shows an API error and retries on demand', async () => {
    reportMocks.getTrialBalance
      .mockRejectedValueOnce(
        new ApiError('خطای داخلی سرور رخ داد.', { status: 500, code: 500 }),
      )
      .mockResolvedValueOnce(balancedReport)
    renderPage()

    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور رخ داد.')
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'تلاش دوباره' }))

    expect(await screen.findByText('صندوق')).toBeInTheDocument()
    expect(reportMocks.getTrialBalance).toHaveBeenCalledTimes(2)
  })
})
