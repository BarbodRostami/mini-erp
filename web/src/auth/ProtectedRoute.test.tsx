import { act, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '@/auth/AuthContext'
import ProtectedRoute from '@/auth/ProtectedRoute'
import { getAccessToken, getRefreshToken, setTokens } from '@/lib/tokenStorage'
import LoginPage from '@/pages/LoginPage'
import { mockResponse } from '@/test/mockResponse'

const accountantUser = {
  id: 'u2',
  username: 'sara',
  display_name: 'سارا محمدی',
  role: 'accountant' as const,
  is_active: true,
}

const authResult = {
  access_token: 'access-1',
  refresh_token: 'refresh-1',
  token_type: 'Bearer',
  expires_in: 900,
  user: {
    id: 'u2',
    username: 'sara',
    display_name: 'سارا محمدی',
    role: 'accountant' as const,
  },
}

function AccountsPage() {
  const location = useLocation()
  return (
    <div>
      <p>فهرست حساب‌ها</p>
      <p data-testid="location">{`${location.pathname}${location.search}${location.hash}`}</p>
    </div>
  )
}

type InitialEntry = string | { pathname: string; search?: string; hash?: string; state?: unknown }

function renderProtected(initialEntry: InitialEntry = '/accounts') {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route element={<ProtectedRoute />}>
            <Route path="/" element={<p>محتوای صفحه اصلی</p>} />
            <Route path="/accounts" element={<AccountsPage />} />
            <Route path="*" element={<p>صفحه پیدا نشد</p>} />
          </Route>
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
}

describe('ProtectedRoute', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    fetchMock.mockReset()
    vi.stubGlobal('fetch', fetchMock)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it('redirects anonymous users to /login without rendering protected content and preserves the attempted path', async () => {
    renderProtected('/accounts?page=2#list')

    expect(await screen.findByLabelText('نام کاربری')).toBeInTheDocument()
    expect(screen.queryByText('فهرست حساب‌ها')).not.toBeInTheDocument()
    expect(screen.queryByTestId('location')).not.toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'ناوبری اصلی' })).not.toBeInTheDocument()

    fetchMock.mockResolvedValueOnce(mockResponse({ body: authResult }))
    fireEvent.change(screen.getByLabelText('نام کاربری'), { target: { value: 'sara' } })
    fireEvent.change(screen.getByLabelText('رمز عبور'), { target: { value: 'secret123' } })
    fireEvent.click(screen.getByRole('button', { name: 'ورود' }))

    expect(await screen.findByText('فهرست حساب‌ها')).toBeInTheDocument()
    expect(screen.getByTestId('location')).toHaveTextContent('/accounts?page=2#list')
    expect(screen.queryByLabelText('نام کاربری')).not.toBeInTheDocument()
  })

  it('shows a full-page spinner while loading and never renders protected content early', async () => {
    setTokens('access-1', 'refresh-1')
    let resolveMe: ((response: Response) => void) | undefined
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        resolveMe = resolve
      }),
    )
    renderProtected('/accounts')

    expect(screen.getByRole('status', { name: 'در حال بارگذاری' })).toBeInTheDocument()
    expect(screen.queryByText('فهرست حساب‌ها')).not.toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'ناوبری اصلی' })).not.toBeInTheDocument()

    await act(async () => {
      resolveMe?.(mockResponse({ body: accountantUser }))
    })

    expect(await screen.findByText('فهرست حساب‌ها')).toBeInTheDocument()
  })

  it('renders the AppShell with display name, role label and the protected outlet for authenticated users', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: accountantUser }))
    renderProtected('/accounts')

    expect(await screen.findByText('فهرست حساب‌ها')).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(screen.getByText('سارا محمدی')).toBeInTheDocument()
    expect(screen.getByText('حسابدار')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'خروج' })).toBeInTheDocument()
  })

  it('calls logout, clears the session and navigates to /login when logout is clicked', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ body: accountantUser }))
      .mockResolvedValueOnce(mockResponse({ body: { status: 'ok' } }))
    renderProtected('/accounts')

    expect(await screen.findByText('فهرست حساب‌ها')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'خروج' }))

    expect(await screen.findByLabelText('نام کاربری')).toBeInTheDocument()
    expect(screen.queryByText('فهرست حساب‌ها')).not.toBeInTheDocument()
    expect(screen.queryByRole('navigation', { name: 'ناوبری اصلی' })).not.toBeInTheDocument()
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
    const [url, init] = fetchMock.mock.calls[1] as [string, RequestInit]
    expect(url).toBe('/v1/auth/logout')
    expect(init.method).toBe('POST')
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer access-1')
  })

  it('still redirects to /login when the logout API call fails', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock
      .mockResolvedValueOnce(mockResponse({ body: accountantUser }))
      .mockRejectedValueOnce(new TypeError('offline'))
    renderProtected('/accounts')

    expect(await screen.findByText('فهرست حساب‌ها')).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'خروج' }))

    expect(await screen.findByLabelText('نام کاربری')).toBeInTheDocument()
    expect(getAccessToken()).toBeNull()
    expect(getRefreshToken()).toBeNull()
  })
})
