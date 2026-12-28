import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/api/accounts'
import { AuthContext, type AuthContextValue } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import AccountsPage from '@/pages/AccountsPage'

const apiMocks = vi.hoisted(() => ({
  listAccounts: vi.fn(),
  getAccount: vi.fn(),
  createAccount: vi.fn(),
  deactivateAccount: vi.fn(),
}))

vi.mock('@/api/accounts', () => ({
  listAccounts: apiMocks.listAccounts,
  getAccount: apiMocks.getAccount,
  createAccount: apiMocks.createAccount,
  deactivateAccount: apiMocks.deactivateAccount,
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
    <AuthContext.Provider value={makeAuthValue(role)}>
      <AccountsPage />
    </AuthContext.Provider>,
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

const assetAccount = makeAccount()
const inactiveExpense = makeAccount({
  id: 'acc-2',
  code: '5001',
  name: 'اجاره',
  type: 'expense',
  is_active: false,
})

describe('AccountsPage', () => {
  beforeEach(() => {
    apiMocks.listAccounts.mockReset()
    apiMocks.getAccount.mockReset()
    apiMocks.createAccount.mockReset()
    apiMocks.deactivateAccount.mockReset()
  })

  it('renders the accounts table with Persian digits, type labels and status badges', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount, inactiveExpense] })
    renderPage('admin')

    expect(screen.getByRole('heading', { name: 'حساب‌ها' })).toBeInTheDocument()

    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()
    expect(screen.getByText('صندوق')).toBeInTheDocument()
    expect(screen.getByText('دارایی')).toBeInTheDocument()
    expect(screen.getByText('۵۰۰۱')).toBeInTheDocument()
    expect(screen.getByText('اجاره')).toBeInTheDocument()
    expect(screen.getByText('هزینه')).toBeInTheDocument()
    expect(screen.getByText('فعال')).toBeInTheDocument()
    expect(screen.getByText('غیرفعال')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledWith({
      limit: 10,
      offset: 0,
      includeInactive: false,
    })
    expect(screen.getByRole('button', { name: 'حساب جدید' })).toBeInTheDocument()
    expect(screen.getByRole('columnheader', { name: 'عملیات' })).toBeInTheDocument()
    const deactivateButtons = screen.getAllByRole('button', { name: 'غیرفعال‌سازی' })
    expect(deactivateButtons).toHaveLength(2)
    expect(deactivateButtons[0]).toBeEnabled()
    expect(deactivateButtons[1]).toBeDisabled()
  })

  it('shows a loading spinner while fetching and an empty state when there are no accounts', async () => {
    let resolveList: ((value: { items: Account[] }) => void) | undefined
    apiMocks.listAccounts.mockReturnValueOnce(
      new Promise<{ items: Account[] }>((resolve) => {
        resolveList = resolve
      }),
    )
    renderPage('accountant')

    expect(screen.getByRole('status', { name: 'در حال بارگذاری حساب‌ها' })).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    await act(async () => {
      resolveList?.({ items: [] })
    })

    expect(await screen.findByText('حسابی یافت نشد')).toBeInTheDocument()
    expect(screen.getByText(/هنوز حساب فعالی ثبت نشده است/)).toBeInTheDocument()
  })

  it('shows the API error for a failed list request and retries on demand', async () => {
    apiMocks.listAccounts
      .mockRejectedValueOnce(new ApiError('خطای داخلی سرور رخ داد.', { status: 500, code: 500 }))
      .mockResolvedValueOnce({ items: [assetAccount] })
    renderPage('admin')

    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور رخ داد.')
    expect(screen.queryByRole('table')).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'تلاش دوباره' }))
    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(2)
  })

  it('hides all mutation controls for viewers', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount, inactiveExpense] })
    renderPage('viewer')

    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'حساب جدید' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'غیرفعال‌سازی' })).not.toBeInTheDocument()
    expect(screen.queryByRole('columnheader', { name: 'عملیات' })).not.toBeInTheDocument()
    expect(apiMocks.createAccount).not.toHaveBeenCalled()
    expect(apiMocks.deactivateAccount).not.toHaveBeenCalled()
  })

  it('paginates with limit/offset and resets to the first page when toggling include inactive', async () => {
    const firstPage = Array.from({ length: 10 }, (_, index) =>
      makeAccount({ id: `page1-${index + 1}`, code: `10${index}`, name: `حساب ${index + 1}` }),
    )
    const secondPage = [makeAccount({ id: 'page2-1', code: '2000', name: 'حساب یازدهم' })]
    apiMocks.listAccounts.mockImplementation(async ({ offset }: { offset?: number }) => ({
      items: offset === 10 ? secondPage : firstPage,
    }))
    renderPage('admin')

    expect(await screen.findByText('حساب 1')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenLastCalledWith({
      limit: 10,
      offset: 0,
      includeInactive: false,
    })
    expect(screen.getByRole('button', { name: 'صفحه قبل' })).toBeDisabled()
    expect(screen.getByText('صفحه ۱')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'صفحه بعد' }))
    expect(await screen.findByText('حساب یازدهم')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenLastCalledWith({
      limit: 10,
      offset: 10,
      includeInactive: false,
    })
    expect(screen.getByText('صفحه ۲')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'صفحه بعد' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'صفحه قبل' })).toBeEnabled()

    fireEvent.click(screen.getByRole('checkbox', { name: 'نمایش غیرفعال‌ها' }))
    expect(await screen.findByText('حساب 1')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenLastCalledWith({
      limit: 10,
      offset: 0,
      includeInactive: true,
    })
    expect(screen.getByText('صفحه ۱')).toBeInTheDocument()
  })

  it('validates the create account form before calling the API', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount] })
    renderPage('accountant')
    await screen.findByText('۱۰۰۱')

    fireEvent.click(screen.getByRole('button', { name: 'حساب جدید' }))
    const dialog = screen.getByRole('dialog', { name: 'حساب جدید' })
    expect(dialog).toBeInTheDocument()

    fireEvent.click(within(dialog).getByRole('button', { name: 'ایجاد حساب' }))
    expect(screen.getByText('کد حساب الزامی است.')).toBeInTheDocument()
    expect(screen.getByText('نام حساب الزامی است.')).toBeInTheDocument()
    expect(screen.getByText('نوع حساب الزامی است.')).toBeInTheDocument()
    expect(apiMocks.createAccount).not.toHaveBeenCalled()

    fireEvent.change(screen.getByLabelText('کد حساب'), { target: { value: '1'.repeat(33) } })
    fireEvent.change(screen.getByLabelText('نام حساب'), { target: { value: 'ن'.repeat(129) } })
    fireEvent.change(screen.getByLabelText('نوع حساب'), { target: { value: 'asset' } })
    fireEvent.click(within(dialog).getByRole('button', { name: 'ایجاد حساب' }))

    expect(screen.getByText('کد حساب نباید بیشتر از ۳۲ کاراکتر باشد.')).toBeInTheDocument()
    expect(screen.getByText('نام حساب نباید بیشتر از ۱۲۸ کاراکتر باشد.')).toBeInTheDocument()
    expect(screen.queryByText('نوع حساب الزامی است.')).not.toBeInTheDocument()
    expect(apiMocks.createAccount).not.toHaveBeenCalled()
  })

  it('creates an account, closes the dialog, shows success and refreshes the list', async () => {
    const created = makeAccount({ id: 'acc-new', code: '1002', name: 'بانک' })
    apiMocks.listAccounts
      .mockResolvedValueOnce({ items: [assetAccount] })
      .mockResolvedValueOnce({ items: [created, assetAccount] })
    apiMocks.createAccount.mockResolvedValueOnce(created)
    renderPage('accountant')
    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'حساب جدید' }))
    fireEvent.change(screen.getByLabelText('کد حساب'), { target: { value: ' 1002 ' } })
    fireEvent.change(screen.getByLabelText('نام حساب'), { target: { value: ' بانک ' } })
    fireEvent.change(screen.getByLabelText('نوع حساب'), { target: { value: 'asset' } })
    fireEvent.click(screen.getByRole('button', { name: 'ایجاد حساب' }))

    expect(await screen.findByText('حساب «بانک» با موفقیت ساخته شد.')).toBeInTheDocument()
    expect(apiMocks.createAccount).toHaveBeenCalledWith({ code: '1002', name: 'بانک', type: 'asset' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(await screen.findByText('۱۰۰۲')).toBeInTheDocument()
    expect(screen.getByText('بانک')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(2)
    expect(apiMocks.listAccounts).toHaveBeenLastCalledWith({
      limit: 10,
      offset: 0,
      includeInactive: false,
    })
  })

  it('maps 400 field errors from the API onto the create form', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount] })
    apiMocks.createAccount.mockRejectedValueOnce(
      new ApiError('اطلاعات ورودی نامعتبر است.', {
        status: 400,
        code: 400,
        fields: {
          code: 'طول این فیلد نباید بیشتر از 32 کاراکتر باشد.',
          name: 'این فیلد الزامی است.',
          type: 'مقدار این فیلد نامعتبر است.',
        },
      }),
    )
    renderPage('admin')
    await screen.findByText('۱۰۰۱')

    fireEvent.click(screen.getByRole('button', { name: 'حساب جدید' }))
    fireEvent.change(screen.getByLabelText('کد حساب'), { target: { value: '1002' } })
    fireEvent.change(screen.getByLabelText('نام حساب'), { target: { value: 'بانک' } })
    fireEvent.change(screen.getByLabelText('نوع حساب'), { target: { value: 'asset' } })
    fireEvent.click(screen.getByRole('button', { name: 'ایجاد حساب' }))

    expect(await screen.findByText('اطلاعات ورودی نامعتبر است.')).toBeInTheDocument()
    expect(screen.getByText('طول این فیلد نباید بیشتر از 32 کاراکتر باشد.')).toBeInTheDocument()
    expect(screen.getByText('این فیلد الزامی است.')).toBeInTheDocument()
    expect(screen.getByText('مقدار این فیلد نامعتبر است.')).toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: 'حساب جدید' })).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(1)
  })

  it('shows the 409 duplicate code error without closing the create dialog', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount] })
    apiMocks.createAccount.mockRejectedValueOnce(
      new ApiError('حسابی با این کد از قبل وجود دارد.', { status: 409, code: 409 }),
    )
    renderPage('admin')
    await screen.findByText('۱۰۰۱')

    fireEvent.click(screen.getByRole('button', { name: 'حساب جدید' }))
    fireEvent.change(screen.getByLabelText('کد حساب'), { target: { value: '1001' } })
    fireEvent.change(screen.getByLabelText('نام حساب'), { target: { value: 'صندوق دوم' } })
    fireEvent.change(screen.getByLabelText('نوع حساب'), { target: { value: 'asset' } })
    fireEvent.click(screen.getByRole('button', { name: 'ایجاد حساب' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('حسابی با این کد از قبل وجود دارد.')
    expect(screen.getByRole('dialog', { name: 'حساب جدید' })).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(1)
  })

  it('asks for confirmation and deactivates an account, then refreshes the list', async () => {
    const deactivated = { ...assetAccount, is_active: false }
    apiMocks.listAccounts
      .mockResolvedValueOnce({ items: [assetAccount] })
      .mockResolvedValueOnce({ items: [deactivated] })
    apiMocks.deactivateAccount.mockResolvedValueOnce(deactivated)
    renderPage('admin')
    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'غیرفعال‌سازی' }))
    const dialog = screen.getByRole('dialog', { name: 'غیرفعال‌سازی حساب' })
    expect(dialog).toHaveTextContent('۱۰۰۱')
    expect(dialog).toHaveTextContent('صندوق')
    fireEvent.click(within(dialog).getByRole('button', { name: 'انصراف' }))
    expect(screen.queryByRole('dialog', { name: 'غیرفعال‌سازی حساب' })).not.toBeInTheDocument()
    expect(apiMocks.deactivateAccount).not.toHaveBeenCalled()

    fireEvent.click(screen.getByRole('button', { name: 'غیرفعال‌سازی' }))
    fireEvent.click(screen.getByRole('button', { name: 'تأیید غیرفعال‌سازی' }))

    expect(await screen.findByText('حساب «صندوق» غیرفعال شد.')).toBeInTheDocument()
    expect(apiMocks.deactivateAccount).toHaveBeenCalledWith('acc-1')
    expect(await screen.findByText('غیرفعال')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'غیرفعال‌سازی' })).toBeDisabled()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(2)
  })

  it('shows an error and keeps the list when deactivation fails', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount] })
    apiMocks.deactivateAccount.mockRejectedValueOnce(
      new ApiError('حساب مورد نظر یافت نشد.', { status: 404, code: 404 }),
    )
    renderPage('admin')
    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'غیرفعال‌سازی' }))
    fireEvent.click(screen.getByRole('button', { name: 'تأیید غیرفعال‌سازی' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('حساب مورد نظر یافت نشد.')
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(screen.getByText('فعال')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(1)
  })

  it('filters the loaded accounts locally by code (normalizing Persian digits) or name', async () => {
    apiMocks.listAccounts.mockResolvedValueOnce({ items: [assetAccount, inactiveExpense] })
    renderPage('viewer')
    expect(await screen.findByText('۱۰۰۱')).toBeInTheDocument()

    const searchInput = screen.getByLabelText('جست‌وجو')
    fireEvent.change(searchInput, { target: { value: '۵۰۰۱' } })
    expect(screen.queryByText('صندوق')).not.toBeInTheDocument()
    expect(screen.getByText('اجاره')).toBeInTheDocument()
    expect(apiMocks.listAccounts).toHaveBeenCalledTimes(1)

    fireEvent.change(searchInput, { target: { value: 'صندوق' } })
    expect(screen.getByText('صندوق')).toBeInTheDocument()
    expect(screen.queryByText('اجاره')).not.toBeInTheDocument()

    fireEvent.change(searchInput, { target: { value: 'ناموجود' } })
    expect(screen.getByText('نتیجه‌ای یافت نشد')).toBeInTheDocument()
  })
})
