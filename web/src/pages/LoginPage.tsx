import { useState, type ChangeEvent, type FormEvent } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuth } from '@/auth/AuthContext'
import { ApiError } from '@/lib/api'
import FullPageSpinner from '@/components/common/FullPageSpinner'
import Alert from '@/components/ui/Alert'
import Button from '@/components/ui/Button'
import Input from '@/components/ui/Input'

const MIN_PASSWORD_LENGTH = 6

interface FieldErrors {
  username?: string
  password?: string
}

function validateForm(username: string, password: string): FieldErrors {
  const errors: FieldErrors = {}
  if (!username.trim()) {
    errors.username = 'نام کاربری الزامی است.'
  }
  if (!password) {
    errors.password = 'رمز عبور الزامی است.'
  } else if (password.length < MIN_PASSWORD_LENGTH) {
    errors.password = 'رمز عبور باید حداقل ۶ کاراکتر باشد.'
  }
  return errors
}

function safePath(path: string): string {
  if (!path.startsWith('/') || path.startsWith('//') || path.startsWith('/login')) {
    return '/'
  }
  return path
}

function resolveRedirectTarget(state: unknown): string {
  if (typeof state !== 'object' || state === null) {
    return '/'
  }
  const from = (state as { from?: unknown }).from
  if (typeof from === 'string') {
    return safePath(from)
  }
  if (typeof from === 'object' && from !== null) {
    const location = from as { pathname?: unknown; search?: unknown; hash?: unknown }
    if (typeof location.pathname === 'string') {
      const search = typeof location.search === 'string' ? location.search : ''
      const hash = typeof location.hash === 'string' ? location.hash : ''
      return safePath(`${location.pathname}${search}${hash}`)
    }
  }
  return '/'
}

function describeLoginError(error: ApiError): string {
  switch (error.status) {
    case 401:
      return 'نام کاربری یا رمز عبور نادرست است.'
    case 403:
      return 'حساب کاربری شما غیرفعال است. با مدیر سامانه تماس بگیرید.'
    case 400:
      return error.message || 'اطلاعات ورودی نامعتبر است.'
    default:
      return error.message || 'ورود ناموفق بود. لطفاً دوباره تلاش کنید.'
  }
}

export default function LoginPage() {
  const { status, login } = useAuth()
  const location = useLocation()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const redirectTarget = resolveRedirectTarget(location.state)

  if (status === 'loading') {
    return <FullPageSpinner />
  }

  if (status === 'authenticated') {
    return <Navigate to={redirectTarget} replace />
  }

  function handleUsernameChange(event: ChangeEvent<HTMLInputElement>) {
    setUsername(event.target.value)
    if (fieldErrors.username) {
      setFieldErrors((previous) => ({ ...previous, username: undefined }))
    }
  }

  function handlePasswordChange(event: ChangeEvent<HTMLInputElement>) {
    setPassword(event.target.value)
    if (fieldErrors.password) {
      setFieldErrors((previous) => ({ ...previous, password: undefined }))
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitting) {
      return
    }

    const trimmedUsername = username.trim()
    const errors = validateForm(trimmedUsername, password)
    setFieldErrors(errors)
    setFormError(null)
    if (errors.username || errors.password) {
      return
    }

    setSubmitting(true)
    try {
      await login(trimmedUsername, password)
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 400 && error.fields) {
          const serverFieldErrors: FieldErrors = {}
          if (error.fields.username) {
            serverFieldErrors.username = error.fields.username
          }
          if (error.fields.password) {
            serverFieldErrors.password = error.fields.password
          }
          if (serverFieldErrors.username || serverFieldErrors.password) {
            setFieldErrors(serverFieldErrors)
          }
        }
        setFormError(describeLoginError(error))
      } else {
        setFormError('خطای غیرمنتظره‌ای رخ داد. لطفاً دوباره تلاش کنید.')
      }
      setSubmitting(false)
    }
  }

  return (
    <main
      dir="rtl"
      className="login-backdrop flex min-h-screen items-center justify-center bg-background p-6 text-text"
    >
      <section className="w-full max-w-sm overflow-hidden rounded-xl border border-border bg-surface shadow-card">
        <div className="login-panel px-8 py-7 text-center">
          <span
            aria-hidden="true"
            className="mx-auto mb-3 flex h-11 w-11 items-center justify-center rounded-xl bg-primary-contrast text-lg font-extrabold text-primary shadow-sm"
          >
            م
          </span>
          <h1 className="text-2xl font-bold text-primary-contrast">سامانه حسابداری</h1>
          <p className="mt-2 text-sm text-primary-contrast">برای ورود، نام کاربری و رمز عبور خود را وارد کنید.</p>
        </div>
        <div className="p-8">
          <form onSubmit={handleSubmit} noValidate className="flex flex-col gap-4">
            {formError ? <Alert variant="danger">{formError}</Alert> : null}
            <Input
              label="نام کاربری"
              name="username"
              autoComplete="username"
              dir="ltr"
              value={username}
              onChange={handleUsernameChange}
              error={fieldErrors.username}
              disabled={submitting}
              required
            />
            <Input
              label="رمز عبور"
              name="password"
              type="password"
              autoComplete="current-password"
              dir="ltr"
              value={password}
              onChange={handlePasswordChange}
              error={fieldErrors.password}
              disabled={submitting}
              required
            />
            <Button type="submit" loading={submitting} disabled={submitting} className="w-full">
              ورود
            </Button>
          </form>
        </div>
      </section>
    </main>
  )
}
