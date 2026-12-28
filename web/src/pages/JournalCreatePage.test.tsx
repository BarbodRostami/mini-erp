import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation, useParams } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Account } from '@/api/accounts'
import type { Journal, JournalMutationResponse } from '@/api/journals'
import { AuthContext, type AuthContextValue } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import { toPersianDigits } from '@/lib/format'
import { isoToJalali } from '@/lib/jalali'
import JournalCreatePage from '@/pages/JournalCreatePage'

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

const IDEMPOTENCY_KEY = '44444444-4444-4444-8444-444444444444'
const CREATED_JOURNAL_ID = '55555555-5555-4555-8555-555555555555'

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

function LocationProbe() {
  const params = useParams()
  const location = useLocation()
  const state = location.state as { idempotent_replay?: boolean } | null
  return (
    <div>
      <h1>مقصد سند</h1>
      <p data-testid="created-journal-id">{params.id}</p>
      <p data-testid="idempotent-replay">{String(state?.idempotent_replay)}</p>
    </div>
  )
}

function renderPage(role: Role = 'admin') {
  return render(
    <MemoryRouter initialEntries={['/journals/new']}>
      <AuthContext.Provider value={makeAuthValue(role)}>
        <Routes>
          <Route path="/journals/new" element={<JournalCreatePage />} />
          <Route path="/journals/:id" element={<LocationProbe />} />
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

const cashAccount = makeAccount()
const salesAccount = makeAccount({
  id: 'acc-sales',
  code: '4001',
  name: 'فروش',
  type: 'income',
})
const inactiveAccount = makeAccount({
  id: 'acc-inactive',
  code: '9999',
  name: 'حساب غیرفعال',
  is_active: false,
})

const createdJournal: Journal = {
  id: CREATED_JOURNAL_ID,
  number: 21,
  posting_date: todayIsoDate(),
  description: 'فروش نقدی',
  currency: 'IRR',
  total_debit_minor: 150000,
  total_credit_minor: 150000,
  idempotency_key: IDEMPOTENCY_KEY,
  reversal_of_id: '',
  created_at: '2026-12-28T10:00:00Z',
  lines: [],
}

function getLineGroup(index: number): HTMLElement {
  return screen.getByRole('group', { name: `سطر ${toPersianDigits(index + 1)}` })
}

function fillLine(
  index: number,
  values: { accountId: string; amount: string; side?: 'debit' | 'credit'; description?: string },
) {
  const group = getLineGroup(index)
  fireEvent.change(within(group).getByLabelText('حساب'), {
    target: { value: values.accountId },
  })
  if (values.side) {
    fireEvent.change(within(group).getByLabelText('نوع'), {
      target: { value: values.side },
    })
  }
  fireEvent.change(within(group).getByLabelText('مبلغ'), {
    target: { value: values.amount },
  })
  if (values.description !== undefined) {
    fireEvent.change(within(group).getByLabelText('توضیح'), {
      target: { value: values.description },
    })
  }
}

async function waitForAccountsLoaded() {
  await waitFor(() => {
    const accountSelect = within(getLineGroup(0)).getByLabelText('حساب')
    expect(within(accountSelect).getByRole('option', { name: '۱۰۰۱ - صندوق' })).toBeInTheDocument()
    expect(accountSelect).toBeEnabled()
  })
}

describe('JournalCreatePage', () => {
  beforeEach(() => {
    journalMocks.listJournals.mockReset()
    journalMocks.getJournal.mockReset()
    journalMocks.postJournal.mockReset()
    journalMocks.reverseJournal.mockReset()
    accountMocks.listAccounts.mockReset()
    accountMocks.getAccount.mockReset()
    accountMocks.createAccount.mockReset()
    accountMocks.deactivateAccount.mockReset()

    accountMocks.listAccounts.mockResolvedValue({ items: [cashAccount, salesAccount] })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders the form with defaults, two lines and only active accounts', async () => {
    accountMocks.listAccounts.mockResolvedValueOnce({
      items: [cashAccount, inactiveAccount, salesAccount],
    })
    renderPage('admin')

    expect(screen.getByRole('heading', { name: 'ثبت سند جدید' })).toBeInTheDocument()
    expect(screen.getByLabelText('تاریخ سند')).toHaveValue(
      toPersianDigits(isoToJalali(todayIsoDate()) ?? ''),
    )
    expect(screen.getByLabelText('ارز')).toHaveValue('IRR')
    expect(getLineGroup(0)).toBeInTheDocument()
    expect(getLineGroup(1)).toBeInTheDocument()
    expect(screen.getByText('نامتوازن')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'ثبت سند' })).toBeDisabled()

    await waitForAccountsLoaded()

    expect(within(getLineGroup(0)).getByLabelText('نوع')).toHaveValue('debit')
    expect(within(getLineGroup(1)).getByLabelText('نوع')).toHaveValue('credit')
    expect(screen.getAllByRole('option', { name: '۱۰۰۱ - صندوق' })).toHaveLength(2)
    expect(screen.getAllByRole('option', { name: '۴۰۰۱ - فروش' })).toHaveLength(2)
    expect(screen.queryAllByRole('option', { name: /حساب غیرفعال/ })).toHaveLength(0)
    expect(accountMocks.listAccounts).toHaveBeenCalledWith({
      limit: 100,
      offset: 0,
      includeInactive: false,
    })
  })

  it('loads all active accounts across pages and ignores inactive ones', async () => {
    const firstPage = Array.from({ length: 100 }, (_, index) =>
      makeAccount({
        id: `page1-${index}`,
        code: String(1000 + index),
        name: `حساب ${index + 1}`,
      }),
    )
    accountMocks.listAccounts
      .mockResolvedValueOnce({ items: firstPage })
      .mockResolvedValueOnce({
        items: [
          makeAccount({ id: 'page2-active', code: '9001', name: 'حساب صفحه دوم' }),
          makeAccount({
            id: 'page2-inactive',
            code: '9002',
            name: 'حساب غیرفعال صفحه دوم',
            is_active: false,
          }),
        ],
      })
    renderPage('admin')

    expect(
      (await screen.findAllByRole('option', { name: '۹۰۰۱ - حساب صفحه دوم' })).length,
    ).toBeGreaterThan(0)
    expect(screen.queryAllByRole('option', { name: /حساب غیرفعال صفحه دوم/ })).toHaveLength(0)
    expect(accountMocks.listAccounts).toHaveBeenNthCalledWith(1, {
      limit: 100,
      offset: 0,
      includeInactive: false,
    })
    expect(accountMocks.listAccounts).toHaveBeenNthCalledWith(2, {
      limit: 100,
      offset: 100,
      includeInactive: false,
    })
  })

  it('computes live totals and keeps submit disabled until the journal is balanced', async () => {
    renderPage('admin')
    await waitForAccountsLoaded()

    const submit = screen.getByRole('button', { name: 'ثبت سند' })
    expect(submit).toBeDisabled()

    fillLine(0, { accountId: cashAccount.id, amount: '۱۵۰٬۰۰۰' })
    fillLine(1, { accountId: salesAccount.id, amount: '۱۰۰۰۰۰' })

    expect(screen.getByText('نامتوازن')).toBeInTheDocument()
    expect(screen.getByText('۵۰٬۰۰۰ ریال')).toBeInTheDocument()
    expect(submit).toBeDisabled()

    fireEvent.change(within(getLineGroup(1)).getByLabelText('مبلغ'), {
      target: { value: '150,000' },
    })

    expect(screen.getByText('متوازن')).toBeInTheDocument()
    expect(screen.getByText('۰ ریال')).toBeInTheDocument()
    expect(submit).toBeEnabled()
  })

  it('validates amounts, currency and length limits', async () => {
    renderPage('admin')
    await waitForAccountsLoaded()

    fillLine(0, { accountId: cashAccount.id, amount: '12.5' })
    expect(
      within(getLineGroup(0)).getByText('مبلغ باید عدد صحیح بزرگ‌تر از صفر باشد.'),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'ثبت سند' })).toBeDisabled()

    fireEvent.change(within(getLineGroup(0)).getByLabelText('مبلغ'), {
      target: { value: '0' },
    })
    expect(
      within(getLineGroup(0)).getByText('مبلغ باید عدد صحیح بزرگ‌تر از صفر باشد.'),
    ).toBeInTheDocument()

    fireEvent.change(within(getLineGroup(0)).getByLabelText('مبلغ'), {
      target: { value: '۱۵۰,۰۰۰' },
    })
    expect(
      within(getLineGroup(0)).queryByText('مبلغ باید عدد صحیح بزرگ‌تر از صفر باشد.'),
    ).not.toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('شرح (اختیاری)'), {
      target: { value: 'x'.repeat(513) },
    })
    expect(screen.getByText('شرح نباید بیشتر از ۵۱۲ کاراکتر باشد.')).toBeInTheDocument()

    fireEvent.change(within(getLineGroup(0)).getByLabelText('توضیح'), {
      target: { value: 'y'.repeat(257) },
    })
    expect(
      screen.getByText('توضیح سطر نباید بیشتر از ۲۵۶ کاراکتر باشد.'),
    ).toBeInTheDocument()

    const currencyInput = screen.getByLabelText('ارز')
    fireEvent.change(currencyInput, { target: { value: 'us' } })
    expect(currencyInput).toHaveValue('US')
    expect(screen.getByText('کد ارز باید ۳ حرف انگلیسی باشد.')).toBeInTheDocument()

    fireEvent.change(currencyInput, { target: { value: 'usd' } })
    expect(currencyInput).toHaveValue('USD')
    expect(screen.queryByText('کد ارز باید ۳ حرف انگلیسی باشد.')).not.toBeInTheDocument()
  })

  it('adds and removes dynamic lines while keeping at least two lines', async () => {
    renderPage('admin')
    await waitForAccountsLoaded()

    expect(screen.getAllByRole('group', { name: /^سطر / })).toHaveLength(2)
    for (const button of screen.getAllByRole('button', { name: 'حذف سطر' })) {
      expect(button).toBeDisabled()
    }

    fireEvent.click(screen.getByRole('button', { name: 'افزودن سطر' }))
    expect(screen.getAllByRole('group', { name: /^سطر / })).toHaveLength(3)
    expect(getLineGroup(2)).toBeInTheDocument()
    const removeButtons = screen.getAllByRole('button', { name: 'حذف سطر' })
    expect(removeButtons).toHaveLength(3)
    for (const button of removeButtons) {
      expect(button).toBeEnabled()
    }

    fireEvent.click(removeButtons[2])
    expect(screen.getAllByRole('group', { name: /^سطر / })).toHaveLength(2)
    expect(screen.queryByRole('group', { name: 'سطر ۳' })).not.toBeInTheDocument()
    for (const button of screen.getAllByRole('button', { name: 'حذف سطر' })) {
      expect(button).toBeDisabled()
    }
  })

  it('submits the expected body with a stable Idempotency-Key across retries and navigates with replay state', async () => {
    const uuidSpy = vi.spyOn(crypto, 'randomUUID').mockReturnValue(IDEMPOTENCY_KEY)
    journalMocks.postJournal
      .mockRejectedValueOnce(
        new ApiError('دوره مالی قفل شده است.', { status: 409, code: 409 }),
      )
      .mockResolvedValueOnce({
        journal: createdJournal,
        idempotent_replay: true,
      } satisfies JournalMutationResponse)
    renderPage('accountant')
    await waitForAccountsLoaded()

    const today = todayIsoDate()
    fireEvent.change(screen.getByLabelText('شرح (اختیاری)'), {
      target: { value: '  فروش نقدی  ' },
    })
    fireEvent.change(screen.getByLabelText('ارز'), { target: { value: 'irr' } })
    fillLine(0, {
      accountId: cashAccount.id,
      amount: '۱۵۰٬۰۰۰',
      description: '  دریافت نقد  ',
    })
    fillLine(1, {
      accountId: salesAccount.id,
      amount: '150,000',
      description: '   ',
    })

    const submit = screen.getByRole('button', { name: 'ثبت سند' })
    expect(submit).toBeEnabled()
    fireEvent.click(submit)

    expect(await screen.findByText('دوره مالی قفل شده است.')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'ثبت سند' })).toBeEnabled()
    fireEvent.click(screen.getByRole('button', { name: 'ثبت سند' }))

    expect(await screen.findByRole('heading', { name: 'مقصد سند' })).toBeInTheDocument()
    expect(screen.getByTestId('created-journal-id')).toHaveTextContent(CREATED_JOURNAL_ID)
    expect(screen.getByTestId('idempotent-replay')).toHaveTextContent('true')

    const expectedPayload = {
      posting_date: today,
      description: 'فروش نقدی',
      currency: 'IRR',
      lines: [
        {
          account_id: cashAccount.id,
          side: 'debit',
          amount_minor: 150000,
          description: 'دریافت نقد',
        },
        {
          account_id: salesAccount.id,
          side: 'credit',
          amount_minor: 150000,
        },
      ],
    }
    expect(journalMocks.postJournal).toHaveBeenCalledTimes(2)
    expect(journalMocks.postJournal).toHaveBeenNthCalledWith(1, expectedPayload, IDEMPOTENCY_KEY)
    expect(journalMocks.postJournal).toHaveBeenNthCalledWith(2, expectedPayload, IDEMPOTENCY_KEY)
    expect(uuidSpy).toHaveBeenCalledTimes(1)
  })

  it('maps ApiError.fields to header and line errors and shows the server message', async () => {
    journalMocks.postJournal.mockRejectedValueOnce(
      new ApiError('اطلاعات ورودی نامعتبر است.', {
        status: 400,
        code: 400,
        fields: {
          posting_date: 'تاریخ سند معتبر نیست.',
          currency: 'ارز نامعتبر است.',
          lines: 'سطرها نامعتبر هستند.',
          'lines[0].account_id': 'حساب سطر اول الزامی است.',
          'lines[0].amount_minor': 'مبلغ سطر اول نامعتبر است.',
          'lines[1].description': 'توضیح سطر دوم طولانی است.',
        },
      }),
    )
    renderPage('admin')
    await waitForAccountsLoaded()

    fillLine(0, { accountId: cashAccount.id, amount: '150000' })
    fillLine(1, { accountId: salesAccount.id, amount: '150000' })
    fireEvent.click(screen.getByRole('button', { name: 'ثبت سند' }))

    expect(await screen.findByText('اطلاعات ورودی نامعتبر است.')).toBeInTheDocument()
    expect(screen.getByText('تاریخ سند معتبر نیست.')).toBeInTheDocument()
    expect(screen.getByText('ارز نامعتبر است.')).toBeInTheDocument()
    expect(screen.getByText('سطرها نامعتبر هستند.')).toBeInTheDocument()
    expect(
      within(getLineGroup(0)).getByText('حساب سطر اول الزامی است.'),
    ).toBeInTheDocument()
    expect(
      within(getLineGroup(0)).getByText('مبلغ سطر اول نامعتبر است.'),
    ).toBeInTheDocument()
    expect(
      within(getLineGroup(1)).getByText('توضیح سطر دوم طولانی است.'),
    ).toBeInTheDocument()
  })

  it('displays domain error messages returned by the server', async () => {
    journalMocks.postJournal
      .mockRejectedValueOnce(
        new ApiError('جمع بدهکار و بستانکار سند برابر نیست.', { status: 400, code: 400 }),
      )
      .mockRejectedValueOnce(
        new ApiError('ارز سند با ارز پایه هم‌خوانی ندارد.', { status: 400, code: 400 }),
      )
    renderPage('admin')
    await waitForAccountsLoaded()

    fillLine(0, { accountId: cashAccount.id, amount: '150000' })
    fillLine(1, { accountId: salesAccount.id, amount: '150000' })
    const submit = screen.getByRole('button', { name: 'ثبت سند' })
    fireEvent.click(submit)
    expect(
      await screen.findByText('جمع بدهکار و بستانکار سند برابر نیست.'),
    ).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'ثبت سند' }))
    expect(
      await screen.findByText('ارز سند با ارز پایه هم‌خوانی ندارد.'),
    ).toBeInTheDocument()
  })

  it('shows a loading state and disables the form while submitting', async () => {
    let resolvePost: ((value: JournalMutationResponse) => void) | undefined
    journalMocks.postJournal.mockReturnValueOnce(
      new Promise<JournalMutationResponse>((resolve) => {
        resolvePost = resolve
      }),
    )
    renderPage('admin')
    await waitForAccountsLoaded()

    fillLine(0, { accountId: cashAccount.id, amount: '150000' })
    fillLine(1, { accountId: salesAccount.id, amount: '150000' })
    fireEvent.click(screen.getByRole('button', { name: 'ثبت سند' }))

    const submittingButton = screen.getByRole('button', { name: /ثبت سند/ })
    expect(submittingButton).toBeDisabled()
    expect(submittingButton).toHaveAttribute('aria-busy', 'true')
    expect(screen.getByLabelText('تاریخ سند')).toBeDisabled()
    expect(within(getLineGroup(0)).getByLabelText('حساب')).toBeDisabled()

    await act(async () => {
      resolvePost?.({ journal: createdJournal, idempotent_replay: false })
    })

    expect(await screen.findByRole('heading', { name: 'مقصد سند' })).toBeInTheDocument()
    expect(screen.getByTestId('idempotent-replay')).toHaveTextContent('false')
  })

  it('shows an account load error and retries loading accounts', async () => {
    accountMocks.listAccounts
      .mockRejectedValueOnce(
        new ApiError('خطای داخلی سرور رخ داد.', { status: 500, code: 500 }),
      )
      .mockResolvedValueOnce({ items: [cashAccount, salesAccount] })
    renderPage('admin')

    expect(await screen.findByText('خطای داخلی سرور رخ داد.')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'تلاش دوباره' }))

    expect(
      (await screen.findAllByRole('option', { name: '۱۰۰۱ - صندوق' })).length,
    ).toBeGreaterThan(0)
    expect(accountMocks.listAccounts).toHaveBeenCalledTimes(2)
  })

  it('denies access to viewers without loading accounts or rendering the form', () => {
    renderPage('viewer')

    expect(screen.getByRole('heading', { name: 'ثبت سند جدید' })).toBeInTheDocument()
    expect(screen.getByText(/دسترسی ندارید/)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'بازگشت به فهرست اسناد' })).toHaveAttribute(
      'href',
      '/journals',
    )
    expect(screen.queryByLabelText('تاریخ سند')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'ثبت سند' })).not.toBeInTheDocument()
    expect(accountMocks.listAccounts).not.toHaveBeenCalled()
  })
})
