import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App, { AppRoutes } from '@/App'
import { AuthProvider } from '@/auth/AuthContext'
import { setTokens } from '@/lib/tokenStorage'
import { mockResponse } from '@/test/mockResponse'

const adminUser = {
  id: 'u1',
  username: 'admin',
  display_name: 'مدیر سامانه',
  role: 'admin' as const,
  is_active: true,
}

function renderApp(initialEntry = '/') {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('App routing', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    fetchMock.mockReset()
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/v1/reports/trial-balance') {
        return mockResponse({
          body: {
            rows: [],
            total_debit_minor: 0,
            total_credit_minor: 0,
            currency: 'IRR',
          },
        })
      }
      if (url.startsWith('/v1/accounts')) {
        return mockResponse({ body: { items: [] } })
      }
      if (url.startsWith('/v1/journals')) {
        return mockResponse({ body: { items: [] } })
      }
      if (url === '/v1/period-locks') {
        return mockResponse({ body: { items: [] } })
      }
      throw new Error(`unexpected request: ${url}`)
    })
    vi.stubGlobal('fetch', fetchMock)
    window.history.replaceState({}, '', '/')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('wires BrowserRouter, AuthProvider and protected routes in the default App export', async () => {
    render(<App />)

    expect(await screen.findByLabelText('نام کاربری')).toBeInTheDocument()
    expect(window.location.pathname).toBe('/login')
    expect(screen.queryByRole('navigation', { name: 'ناوبری اصلی' })).not.toBeInTheDocument()
  })

  it('redirects anonymous users from / to the login page', async () => {
    renderApp('/')

    expect(await screen.findByLabelText('نام کاربری')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'داشبورد' })).not.toBeInTheDocument()
  })

  it('renders the protected dashboard inside the shell for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/v1/me') {
        return mockResponse({ body: adminUser })
      }
      if (url === '/v1/reports/trial-balance') {
        return mockResponse({
          body: {
            rows: [],
            total_debit_minor: 150000,
            total_credit_minor: 150000,
            currency: 'IRR',
          },
        })
      }
      if (url.startsWith('/v1/accounts')) {
        return mockResponse({ body: { items: [] } })
      }
      if (url.startsWith('/v1/journals')) {
        return mockResponse({ body: { items: [] } })
      }
      if (url === '/v1/period-locks') {
        return mockResponse({ body: { items: [] } })
      }
      throw new Error(`unexpected request: ${url}`)
    })
    renderApp('/')

    expect(await screen.findByRole('heading', { name: 'داشبورد' })).toBeInTheDocument()
    expect(await screen.findByText('متوازن')).toBeInTheDocument()
    expect(screen.getByRole('region', { name: 'دسترسی سریع' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(screen.getByText('مدیر سامانه')).toBeInTheDocument()
    expect(screen.getByText('مدیر')).toBeInTheDocument()
  })

  it('redirects anonymous users on unknown paths to login', async () => {
    renderApp('/missing-page')

    expect(await screen.findByLabelText('نام کاربری')).toBeInTheDocument()
    expect(screen.queryByText('صفحه مورد نظر پیدا نشد')).not.toBeInTheDocument()
  })

  it('renders the Persian NotFound page inside the shell for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: adminUser }))
    renderApp('/missing-page')

    expect(await screen.findByRole('heading', { name: 'صفحه مورد نظر پیدا نشد' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()

    fireEvent.click(screen.getByRole('link', { name: 'بازگشت به داشبورد' }))
    expect(await screen.findByRole('heading', { name: 'داشبورد' })).toBeInTheDocument()
  })

  it('redirects authenticated users away from /login to /', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: adminUser }))
    renderApp('/login')

    expect(await screen.findByRole('heading', { name: 'داشبورد' })).toBeInTheDocument()
    expect(screen.queryByLabelText('نام کاربری')).not.toBeInTheDocument()
  })

  it('renders the journals page on /journals for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ body: adminUser }))
      .mockResolvedValueOnce(mockResponse({ body: { items: [] } }))
    renderApp('/journals')

    expect(await screen.findByRole('heading', { name: 'اسناد حسابداری' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(await screen.findByText('سندی یافت نشد')).toBeInTheDocument()
  })

  it('renders the journal create page on /journals/new for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/v1/me') {
        return mockResponse({ body: adminUser })
      }
      if (url.startsWith('/v1/accounts')) {
        return mockResponse({ body: { items: [] } })
      }
      throw new Error(`unexpected request: ${url}`)
    })
    renderApp('/journals/new')

    expect(await screen.findByRole('heading', { name: 'ثبت سند جدید' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(await screen.findAllByRole('option', { name: 'انتخاب حساب' })).toHaveLength(2)
  })

  it('renders the journal detail page on /journals/:id for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    const journalId = '11111111-1111-4111-8111-111111111111'
    const journal = {
      id: journalId,
      number: 5,
      posting_date: '2024-03-20',
      description: 'فروش نقدی',
      currency: 'IRR',
      total_debit_minor: 1000,
      total_credit_minor: 1000,
      idempotency_key: 'k-5',
      reversal_of_id: '',
      created_at: '2024-03-20T08:05:00Z',
      lines: [],
    }
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/v1/me') {
        return mockResponse({ body: adminUser })
      }
      if (url === `/v1/journals/${journalId}`) {
        return mockResponse({ body: journal })
      }
      if (url.startsWith('/v1/accounts')) {
        return mockResponse({ body: { items: [] } })
      }
      throw new Error(`unexpected request: ${url}`)
    })
    renderApp(`/journals/${journalId}`)

    expect(await screen.findByRole('heading', { name: 'جزئیات سند' })).toBeInTheDocument()
    expect(await screen.findByText('فروش نقدی')).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
  })

  it('renders the accounts page on /accounts for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ body: adminUser }))
      .mockResolvedValueOnce(mockResponse({ body: { items: [] } }))
    renderApp('/accounts')

    expect(await screen.findByRole('heading', { name: 'حساب‌ها' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(await screen.findByText('حسابی یافت نشد')).toBeInTheDocument()
  })

  it('renders the trial balance page on /reports/trial-balance for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    const trialBalance = {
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
      ],
      total_debit_minor: 150000,
      total_credit_minor: 150000,
      currency: 'IRR',
    }
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/v1/me') {
        return mockResponse({ body: adminUser })
      }
      if (url === '/v1/reports/trial-balance') {
        return mockResponse({ body: trialBalance })
      }
      throw new Error(`unexpected request: ${url}`)
    })
    renderApp('/reports/trial-balance')

    expect(await screen.findByRole('heading', { name: 'تراز آزمایشی' })).toBeInTheDocument()
    expect(await screen.findByText('صندوق')).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'تراز آزمایشی' })).toHaveAttribute(
      'href',
      '/reports/trial-balance',
    )
  })

  it('renders the account ledger page on /accounts/:id/ledger for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    const accountId = '11111111-1111-4111-8111-111111111111'
    const account = {
      id: accountId,
      code: '1001',
      name: 'صندوق',
      type: 'asset',
      is_active: true,
      created_at: '2024-03-01T08:00:00Z',
      updated_at: '2024-03-01T08:00:00Z',
    }
    const ledger = {
      entries: [
        {
          journal_id: '22222222-2222-4222-8222-222222222222',
          journal_number: 12,
          posting_date: '2024-03-20',
          journal_description: 'فروش نقدی',
          line_description: 'دریافت نقد',
          side: 'debit',
          amount_minor: 100000,
          running_balance_minor: 150000,
        },
      ],
      opening_balance_minor: 50000,
      closing_balance_minor: 150000,
      currency: 'IRR',
    }
    fetchMock.mockImplementation(async (input: RequestInfo | URL) => {
      const url = String(input)
      if (url === '/v1/me') {
        return mockResponse({ body: adminUser })
      }
      if (url === `/v1/accounts/${accountId}`) {
        return mockResponse({ body: account })
      }
      if (url === `/v1/accounts/${accountId}/ledger`) {
        return mockResponse({ body: ledger })
      }
      throw new Error(`unexpected request: ${url}`)
    })
    renderApp(`/accounts/${accountId}/ledger`)

    expect(await screen.findByRole('heading', { name: 'دفتر کل حساب' })).toBeInTheDocument()
    expect(await screen.findByText('صندوق')).toBeInTheDocument()
    expect(await screen.findByText('دریافت نقد')).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
  })
})
