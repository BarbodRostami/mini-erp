import { clearTokens, getAccessToken, getRefreshToken, setTokens } from '@/lib/tokenStorage'

const LOGIN_PATH = '/v1/auth/login'
const REFRESH_PATH = '/v1/auth/refresh'
const JSON_CONTENT_TYPE = 'application/json'
const NETWORK_ERROR_MESSAGE = 'ارتباط با سرور برقرار نشد.'
const INVALID_RESPONSE_MESSAGE = 'پاسخ نامعتبر از سرور دریافت شد.'
const UNAUTHORIZED_MESSAGE = 'احراز هویت نامعتبر یا منقضی است.'
const FALLBACK_ERROR_MESSAGE = 'درخواست ناموفق بود.'

export interface ApiErrorOptions {
  status: number
  code: number
  fields?: Record<string, string>
  requestId?: string
}

export class ApiError extends Error {
  readonly status: number
  readonly code: number
  readonly fields?: Record<string, string>
  readonly requestId?: string

  constructor(message: string, options: ApiErrorOptions) {
    super(message)
    this.name = 'ApiError'
    this.status = options.status
    this.code = options.code
    this.fields = options.fields
    this.requestId = options.requestId
  }
}

interface ErrorEnvelope {
  success?: unknown
  message?: unknown
  code?: unknown
  fields?: unknown
  request_id?: unknown
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function buildUrl(path: string): string {
  const base = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/+$/, '')
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  return `${base}${normalizedPath}`
}

function isAuthPath(path: string): boolean {
  const pathname = path.split(/[?#]/, 1)[0].replace(/\/+$/, '')
  const normalized = pathname.startsWith('/') ? pathname : `/${pathname}`
  return normalized === LOGIN_PATH || normalized === REFRESH_PATH
}

function buildHeaders(options: RequestInit): Headers {
  const headers = new Headers(options.headers)
  if (!headers.has('Accept')) {
    headers.set('Accept', JSON_CONTENT_TYPE)
  }
  if (!headers.has('Content-Type')) {
    headers.set('Content-Type', JSON_CONTENT_TYPE)
  }
  const token = getAccessToken()
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }
  return headers
}

async function sendRequest(path: string, options: RequestInit): Promise<Response> {
  try {
    return await fetch(buildUrl(path), { ...options, headers: buildHeaders(options) })
  } catch {
    throw new ApiError(NETWORK_ERROR_MESSAGE, { status: 0, code: 0 })
  }
}

function normalizeFields(value: unknown): Record<string, string> | undefined {
  if (!isRecord(value)) {
    return undefined
  }
  const fields: Record<string, string> = {}
  for (const [key, item] of Object.entries(value)) {
    if (typeof item === 'string') {
      fields[key] = item
    }
  }
  return Object.keys(fields).length > 0 ? fields : undefined
}

function defaultErrorMessage(status: number): string {
  switch (status) {
    case 400:
      return 'درخواست نامعتبر است.'
    case 401:
      return UNAUTHORIZED_MESSAGE
    case 403:
      return 'دسترسی به این عملیات مجاز نیست.'
    case 404:
      return 'مورد درخواستی یافت نشد.'
    case 409:
      return 'تداخل در داده‌ها رخ داد.'
    case 500:
      return 'خطای داخلی سرور رخ داد.'
    case 503:
      return 'سرویس موقتاً در دسترس نیست.'
    default:
      return FALLBACK_ERROR_MESSAGE
  }
}

function getHeaderRequestId(response: Response): string | undefined {
  const value = response.headers?.get?.('X-Request-ID')
  return value || undefined
}

function createApiError(status: number, body: unknown, headerRequestId?: string): ApiError {
  const envelope = isRecord(body) ? (body as ErrorEnvelope) : {}
  const message =
    typeof envelope.message === 'string' && envelope.message.trim()
      ? envelope.message
      : defaultErrorMessage(status)
  const code =
    typeof envelope.code === 'number' && Number.isFinite(envelope.code)
      ? envelope.code
      : status
  const fields = normalizeFields(envelope.fields)
  const requestId =
    typeof envelope.request_id === 'string' && envelope.request_id.trim()
      ? envelope.request_id
      : headerRequestId

  return new ApiError(message, { status, code, fields, requestId })
}

async function readResponseText(response: Response): Promise<string> {
  if (typeof response.text === 'function') {
    try {
      return await response.text()
    } catch {
      return ''
    }
  }
  if (typeof response.json === 'function') {
    try {
      const data: unknown = await response.json()
      return data === undefined ? '' : JSON.stringify(data)
    } catch {
      return ''
    }
  }
  return ''
}

function isOkResponse(response: Response): boolean {
  return typeof response.ok === 'boolean'
    ? response.ok
    : response.status >= 200 && response.status < 300
}

async function parseResponse<T>(response: Response): Promise<T> {
  const text = await readResponseText(response)

  if (!isOkResponse(response)) {
    let body: unknown
    if (text.trim()) {
      try {
        body = JSON.parse(text) as unknown
      } catch {
        body = undefined
      }
    }
    throw createApiError(response.status, body, getHeaderRequestId(response))
  }

  if (!text.trim()) {
    return undefined as T
  }

  try {
    return JSON.parse(text) as T
  } catch {
    throw new ApiError(INVALID_RESPONSE_MESSAGE, {
      status: response.status,
      code: response.status,
      requestId: getHeaderRequestId(response),
    })
  }
}

async function toApiError(response: Response): Promise<ApiError> {
  const text = await readResponseText(response)
  let body: unknown
  if (text.trim()) {
    try {
      body = JSON.parse(text) as unknown
    } catch {
      body = undefined
    }
  }
  return createApiError(response.status, body, getHeaderRequestId(response))
}

let refreshPromise: Promise<string> | null = null

async function performRefresh(): Promise<string> {
  const refreshToken = getRefreshToken()
  if (!refreshToken) {
    clearTokens()
    throw new ApiError(UNAUTHORIZED_MESSAGE, { status: 401, code: 401 })
  }

  let response: Response
  try {
    response = await fetch(buildUrl(REFRESH_PATH), {
      method: 'POST',
      headers: { Accept: JSON_CONTENT_TYPE, 'Content-Type': JSON_CONTENT_TYPE },
      body: JSON.stringify({ refresh_token: refreshToken }),
    })
  } catch {
    clearTokens()
    throw new ApiError(NETWORK_ERROR_MESSAGE, { status: 401, code: 401 })
  }

  if (!isOkResponse(response)) {
    const error = await toApiError(response)
    clearTokens()
    throw new ApiError(error.message || UNAUTHORIZED_MESSAGE, {
      status: 401,
      code: error.code || 401,
      fields: error.fields,
      requestId: error.requestId,
    })
  }

  try {
    const text = await readResponseText(response)
    const parsed: unknown = text.trim() ? JSON.parse(text) : undefined
    if (
      !isRecord(parsed) ||
      typeof parsed.access_token !== 'string' ||
      parsed.access_token === '' ||
      typeof parsed.refresh_token !== 'string' ||
      parsed.refresh_token === ''
    ) {
      throw new Error('invalid refresh response')
    }
    setTokens(parsed.access_token, parsed.refresh_token)
    return parsed.access_token
  } catch {
    clearTokens()
    throw new ApiError(UNAUTHORIZED_MESSAGE, { status: 401, code: 401 })
  }
}

function refreshAccessToken(): Promise<string> {
  if (!refreshPromise) {
    refreshPromise = performRefresh().finally(() => {
      refreshPromise = null
    })
  }
  return refreshPromise
}

export async function apiFetch<T>(path: string, options: RequestInit = {}): Promise<T> {
  const tokenBefore = getAccessToken()
  const response = await sendRequest(path, options)

  if (response.status === 401 && !isAuthPath(path)) {
    const currentToken = getAccessToken()
    if (!currentToken || currentToken === tokenBefore) {
      await refreshAccessToken()
    }
    const retryResponse = await sendRequest(path, options)
    return parseResponse<T>(retryResponse)
  }

  return parseResponse<T>(response)
}
