import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { AuthProvider } from '@/auth/AuthContext'
import { ACCESS_TOKEN_KEY, REFRESH_TOKEN_KEY, setTokens } from '@/lib/tokenStorage'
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

function LocationDisplay() {
  const location = useLocation()
  return <p data-testid="location">{`${location.pathname}${location.search}${location.hash}`}</p>
}

type InitialEntry = string | { pathname: string; search?: string; hash?: string; state?: unknown }

function renderLogin(initialEntry: InitialEntry = '/login') {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <AuthProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/" element={<p>صفحه اصلی</p>} />
          <Route path="/journals" element={<LocationDisplay />} />
        </Routes>
      </AuthProvider>
    </MemoryRouter>,
  )
}

async function fillAndSubmit(username: string, password: string) {
  const usernameInput = await screen.findByLabelText('نام کاربری')
  fireEvent.change(usernameInput, { target: { value: username } })
  fireEvent.change(screen.getByLabelText('رمز عبور'), { target: { value: password } })
  fireEvent.click(screen.getByRole('button', { name: 'ورود' }))
}

describe('LoginPage', () => {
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

  it('validates required fields and minimum password length before calling the API', async () => {
    renderLogin()
    await fillAndSubmit('', '')

    expect(screen.getByText('نام کاربری الزامی است.')).toBeInTheDocument()
    expect(screen.getByText('رمز عبور الزامی است.')).toBeInTheDocument()
    expect(screen.getByLabelText('نام کاربری')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('رمز عبور')).toHaveAttribute('aria-invalid', 'true')
    expect(fetchMock).not.toHaveBeenCalled()

    fireEvent.change(screen.getByLabelText('نام کاربری'), { target: { value: '   ' } })
    fireEvent.change(screen.getByLabelText('رمز عبور'), { target: { value: '12345' } })
    fireEvent.click(screen.getByRole('button', { name: 'ورود' }))

    expect(screen.getByText('نام کاربری الزامی است.')).toBeInTheDocument()
    expect(screen.getByText('رمز عبور باید حداقل ۶ کاراکتر باشد.')).toBeInTheDocument()
    expect(screen.queryByText('رمز عبور الزامی است.')).not.toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('disables the submit button while pending and redirects to / after a successful login', async () => {
    let resolveLogin: ((response: Response) => void) | undefined
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        resolveLogin = resolve
      }),
    )
    renderLogin()
    await fillAndSubmit('  sara  ', 'secret123')

    const submitButton = screen.getByRole('button', { name: 'ورود' })
    await waitFor(() => expect(submitButton).toBeDisabled())
    expect(submitButton).toHaveAttribute('aria-busy', 'true')
    expect(screen.getByLabelText('نام کاربری')).toBeDisabled()
    expect(screen.getByLabelText('رمز عبور')).toBeDisabled()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/auth/login')
    expect(init.method).toBe('POST')
    expect(JSON.parse(String(init.body))).toEqual({ username: 'sara', password: 'secret123' })

    await act(async () => {
      resolveLogin?.(mockResponse({ body: authResult }))
    })

    expect(await screen.findByText('صفحه اصلی')).toBeInTheDocument()
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBe('access-1')
    expect(localStorage.getItem(REFRESH_TOKEN_KEY)).toBe('refresh-1')
  })

  it('redirects to the preserved from path after login', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: authResult }))
    renderLogin({
      pathname: '/login',
      state: { from: { pathname: '/journals', search: '?page=2', hash: '#top' } },
    })
    await fillAndSubmit('sara', 'secret123')

    expect(await screen.findByText('/journals?page=2#top')).toBeInTheDocument()
  })

  it('ignores unsafe redirect targets and falls back to /', async () => {
    fetchMock.mockResolvedValueOnce(mockResponse({ body: authResult }))
    renderLogin({ pathname: '/login', state: { from: '//evil.example/path' } })
    await fillAndSubmit('sara', 'secret123')

    expect(await screen.findByText('صفحه اصلی')).toBeInTheDocument()
  })

  it('shows a Persian error for 401 invalid credentials and stays on the login page', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        status: 401,
        body: {
          success: false,
          message: 'احراز هویت نامعتبر یا منقضی است.',
          code: 401,
          request_id: 'req-login-401',
        },
      }),
    )
    renderLogin()
    await fillAndSubmit('sara', 'wrongpass')

    expect(await screen.findByRole('alert')).toHaveTextContent('نام کاربری یا رمز عبور نادرست است.')
    expect(screen.getByLabelText('نام کاربری')).toBeInTheDocument()
    expect(screen.queryByText('صفحه اصلی')).not.toBeInTheDocument()
    expect(localStorage.getItem(ACCESS_TOKEN_KEY)).toBeNull()
    expect(screen.getByRole('button', { name: 'ورود' })).toBeEnabled()
  })

  it('shows a Persian error for 403 inactive accounts', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        status: 403,
        body: {
          success: false,
          message: 'دسترسی به این عملیات مجاز نیست.',
          code: 403,
          request_id: 'req-login-403',
        },
      }),
    )
    renderLogin()
    await fillAndSubmit('sara', 'secret123')

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'حساب کاربری شما غیرفعال است. با مدیر سامانه تماس بگیرید.',
    )
    expect(screen.queryByText('صفحه اصلی')).not.toBeInTheDocument()
  })

  it('maps 400 validation fields onto the matching form fields', async () => {
    fetchMock.mockResolvedValueOnce(
      mockResponse({
        status: 400,
        body: {
          success: false,
          message: 'اطلاعات ورودی نامعتبر است.',
          code: 400,
          request_id: 'req-login-400',
          fields: {
            username: 'این فیلد الزامی است.',
            password: 'طول این فیلد نباید کمتر از 6 کاراکتر باشد.',
          },
        },
      }),
    )
    renderLogin()
    await fillAndSubmit('sara', 'secret123')

    expect(await screen.findByText('اطلاعات ورودی نامعتبر است.')).toBeInTheDocument()
    expect(screen.getByText('این فیلد الزامی است.')).toBeInTheDocument()
    expect(screen.getByText('طول این فیلد نباید کمتر از 6 کاراکتر باشد.')).toBeInTheDocument()
    expect(screen.getByLabelText('نام کاربری')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByLabelText('رمز عبور')).toHaveAttribute('aria-invalid', 'true')
    expect(screen.queryByText('صفحه اصلی')).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'ورود' })).toBeEnabled()
  })

  it('redirects already-authenticated users from /login to /', async () => {
    setTokens('access-1', 'refresh-1')
    fetchMock.mockResolvedValueOnce(mockResponse({ body: accountantUser }))
    renderLogin()

    expect(await screen.findByText('صفحه اصلی')).toBeInTheDocument()
    expect(screen.queryByLabelText('نام کاربری')).not.toBeInTheDocument()
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/v1/me')
    expect(new Headers(init.headers).get('Authorization')).toBe('Bearer access-1')
  })

  it('shows a full-page spinner while the session is loading', async () => {
    setTokens('access-1', 'refresh-1')
    let resolveMe: ((response: Response) => void) | undefined
    fetchMock.mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        resolveMe = resolve
      }),
    )
    renderLogin()

    expect(screen.getByRole('status', { name: 'در حال بارگذاری' })).toBeInTheDocument()
    expect(screen.queryByLabelText('نام کاربری')).not.toBeInTheDocument()

    await act(async () => {
      resolveMe?.(mockResponse({ body: accountantUser }))
    })
    expect(await screen.findByText('صفحه اصلی')).toBeInTheDocument()
  })
})
