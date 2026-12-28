#!/usr/bin/env node
// اسکریپت seed داده نمونه ایدمپوتنت برای MiniERP (Node 18+، بدون وابستگی npm).
// فقط از fetch سراسری استفاده می‌کند و هیچ رمز یا توکنی را چاپ نمی‌کند.

const API_URL = (process.env.MINIERP_API_URL || 'http://localhost:18080').replace(/\/+$/, '')
const ADMIN_USERNAME = process.env.MINIERP_ADMIN_USERNAME || 'admin'
const ADMIN_PASSWORD = process.env.MINIERP_ADMIN_PASSWORD || 'admin123'
const SEED_DATE = process.env.MINIERP_SEED_DATE || '2026-12-15'
const REQUEST_TIMEOUT_MS = 15_000
const ACCOUNT_PAGE_SIZE = 100
const MAX_ACCOUNT_PAGES = 100
const CURRENCY = 'IRR'

const ACCOUNT_DEFINITIONS = [
  { code: '1001', name: 'نقد', type: 'asset' },
  { code: '1101', name: 'حساب‌های دریافتنی', type: 'asset' },
  { code: '2001', name: 'حساب‌های پرداختنی', type: 'liability' },
  { code: '3001', name: 'سرمایه', type: 'equity' },
  { code: '4001', name: 'درآمد فروش', type: 'income' },
  { code: '5001', name: 'هزینه اجاره', type: 'expense' },
]

const JOURNAL_DEFINITIONS = [
  {
    key: 'minierp-demo-capital-v1',
    dayOffset: 0,
    description: 'آورده سرمایه اولیه',
    lines: [
      { accountCode: '1001', side: 'debit', amountMinor: 500_000_000, description: 'واریز سرمایه به حساب نقد' },
      { accountCode: '3001', side: 'credit', amountMinor: 500_000_000, description: 'سرمایه اولیه' },
    ],
  },
  {
    key: 'minierp-demo-cash-sale-v1',
    dayOffset: 1,
    description: 'فروش نقدی',
    lines: [
      { accountCode: '1001', side: 'debit', amountMinor: 120_000_000, description: 'دریافت نقدی فروش' },
      { accountCode: '4001', side: 'credit', amountMinor: 120_000_000, description: 'درآمد فروش نقدی' },
    ],
  },
  {
    key: 'minierp-demo-credit-sale-v1',
    dayOffset: 2,
    description: 'فروش اعتباری',
    lines: [
      { accountCode: '1101', side: 'debit', amountMinor: 80_000_000, description: 'مطالبات فروش اعتباری' },
      { accountCode: '4001', side: 'credit', amountMinor: 80_000_000, description: 'درآمد فروش اعتباری' },
    ],
  },
  {
    key: 'minierp-demo-rent-expense-v1',
    dayOffset: 3,
    description: 'ثبت هزینه اجاره',
    lines: [
      { accountCode: '5001', side: 'debit', amountMinor: 30_000_000, description: 'هزینه اجاره دوره' },
      { accountCode: '2001', side: 'credit', amountMinor: 30_000_000, description: 'بدهی اجاره' },
    ],
  },
  {
    key: 'minierp-demo-rent-payment-v1',
    dayOffset: 4,
    description: 'پرداخت بخشی از اجاره',
    lines: [
      { accountCode: '2001', side: 'debit', amountMinor: 10_000_000, description: 'تسویه بخشی از بدهی اجاره' },
      { accountCode: '1001', side: 'credit', amountMinor: 10_000_000, description: 'پرداخت نقدی اجاره' },
    ],
  },
]

class HttpError extends Error {
  constructor(method, path, status, code, message) {
    const codePart = code ? ` (کد ${code})` : ''
    super(`${method} ${path} با خطای HTTP ${status}${codePart} پاسخ داد: ${message}`)
    this.name = 'HttpError'
    this.status = status
    this.code = code
  }
}

function isValidDate(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return false
  }
  const [year, month, day] = value.split('-').map(Number)
  const date = new Date(Date.UTC(year, month - 1, day))
  return (
    date.getUTCFullYear() === year &&
    date.getUTCMonth() === month - 1 &&
    date.getUTCDate() === day
  )
}

function addDays(value, days) {
  const [year, month, day] = value.split('-').map(Number)
  return new Date(Date.UTC(year, month - 1, day + days)).toISOString().slice(0, 10)
}

function assertDefinitions() {
  const accountCodes = new Set(ACCOUNT_DEFINITIONS.map((account) => account.code))
  if (accountCodes.size !== ACCOUNT_DEFINITIONS.length) {
    throw new Error('تعریف حساب‌های نمونه دارای کد تکراری است.')
  }
  const journalKeys = new Set(JOURNAL_DEFINITIONS.map((journal) => journal.key))
  if (journalKeys.size !== JOURNAL_DEFINITIONS.length) {
    throw new Error('کلیدهای Idempotency تعریف اسناد نمونه تکراری هستند.')
  }
  for (const journal of JOURNAL_DEFINITIONS) {
    let debit = 0
    let credit = 0
    for (const line of journal.lines) {
      if (!accountCodes.has(line.accountCode)) {
        throw new Error(`حساب ${line.accountCode} در تعریف سند «${journal.description}» وجود ندارد.`)
      }
      if (line.side === 'debit') {
        debit += line.amountMinor
      } else if (line.side === 'credit') {
        credit += line.amountMinor
      } else {
        throw new Error(`سمت نامعتبر در تعریف سند «${journal.description}».`)
      }
    }
    if (debit <= 0 || debit !== credit) {
      throw new Error(`سند نمونه «${journal.description}» متوازن نیست.`)
    }
  }
}

async function apiRequest(path, options = {}) {
  const { method = 'GET', token, body, headers = {} } = options
  const requestHeaders = { Accept: 'application/json', ...headers }
  if (token) {
    requestHeaders.Authorization = `Bearer ${token}`
  }
  if (body !== undefined) {
    requestHeaders['Content-Type'] = 'application/json'
  }

  let response
  try {
    response = await fetch(`${API_URL}${path}`, {
      method,
      headers: requestHeaders,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    })
  } catch (error) {
    const reason = error instanceof Error ? error.message : String(error)
    throw new Error(`اتصال به ${API_URL} برقرار نشد: ${reason}`)
  }

  const raw = await response.text()
  let payload = null
  if (raw) {
    try {
      payload = JSON.parse(raw)
    } catch {
      payload = null
    }
  }

  if (!response.ok) {
    const message =
      payload && typeof payload.message === 'string' && payload.message.trim()
        ? payload.message.trim()
        : response.statusText || 'خطای ناشناخته'
    const code =
      payload && payload.code !== undefined && payload.code !== null ? String(payload.code) : ''
    throw new HttpError(method, path, response.status, code, message)
  }

  if (raw && payload === null) {
    throw new Error(`پاسخ JSON نامعتبر از ${method} ${path} دریافت شد.`)
  }
  return payload
}

async function login() {
  const result = await apiRequest('/v1/auth/login', {
    method: 'POST',
    body: { username: ADMIN_USERNAME, password: ADMIN_PASSWORD },
  })
  if (!result || typeof result.access_token !== 'string' || result.access_token.length === 0) {
    throw new Error('پاسخ ورود فاقد access_token معتبر است.')
  }
  const user = result.user && typeof result.user === 'object' ? result.user : {}
  return {
    token: result.access_token,
    userID: typeof user.id === 'string' ? user.id : 'نامشخص',
    role: typeof user.role === 'string' ? user.role : 'نامشخص',
  }
}

async function listAllAccounts(token) {
  const accounts = []
  let offset = 0
  for (let page = 0; page < MAX_ACCOUNT_PAGES; page += 1) {
    const data = await apiRequest(
      `/v1/accounts?limit=${ACCOUNT_PAGE_SIZE}&offset=${offset}&include_inactive=true`,
      { token },
    )
    const items = data && Array.isArray(data.items) ? data.items : []
    accounts.push(...items)
    if (items.length < ACCOUNT_PAGE_SIZE) {
      return accounts
    }
    offset += ACCOUNT_PAGE_SIZE
  }
  throw new Error('تعداد صفحه‌های فهرست حساب‌ها از حد مجاز بیشتر شد.')
}

function validateResolvedAccount(definition, account) {
  if (!account || typeof account.id !== 'string' || account.id.length === 0) {
    throw new Error(`پاسخ نامعتبر برای حساب ${definition.code} دریافت شد.`)
  }
  if (account.is_active === false) {
    throw new Error(`حساب ${definition.code} («${definition.name}») غیرفعال است و امکان ثبت سند روی آن وجود ندارد.`)
  }
  if (account.type !== definition.type) {
    throw new Error(
      `حساب موجود با کد ${definition.code} از نوع «${account.type}» است، اما نوع «${definition.type}» انتظار می‌رفت.`,
    )
  }
}

async function ensureAccounts(token) {
  const existing = await listAllAccounts(token)
  const byCode = new Map()
  for (const account of existing) {
    if (account && typeof account.code === 'string') {
      byCode.set(account.code, account)
    }
  }

  const resolved = new Map()
  let createdCount = 0
  let existingCount = 0

  for (const definition of ACCOUNT_DEFINITIONS) {
    let account = byCode.get(definition.code)
    let created = false

    if (!account) {
      try {
        account = await apiRequest('/v1/accounts', {
          method: 'POST',
          token,
          body: { code: definition.code, name: definition.name, type: definition.type },
        })
        created = true
      } catch (error) {
        if (!(error instanceof HttpError) || error.status !== 409) {
          throw error
        }
        const refreshed = await listAllAccounts(token)
        account = refreshed.find((item) => item && item.code === definition.code)
        if (!account) {
          throw new Error(
            `ایجاد حساب ${definition.code} با 409 رد شد و حساب موجودی با این کد پیدا نشد: ${error.message}`,
          )
        }
      }
    }

    validateResolvedAccount(definition, account)
    resolved.set(definition.code, account)
    if (created) {
      createdCount += 1
      console.log(
        `[accounts] ساخته شد: ${definition.code} — ${account.name ?? definition.name} (${account.type}) id=${account.id}`,
      )
    } else {
      existingCount += 1
      console.log(
        `[accounts] موجود: ${definition.code} — ${account.name ?? definition.name} (${account.type}) id=${account.id}`,
      )
    }
  }

  return { resolved, createdCount, existingCount }
}

async function postJournals(token, accountsByCode) {
  let createdCount = 0
  let replayCount = 0

  for (const definition of JOURNAL_DEFINITIONS) {
    const postingDate = addDays(SEED_DATE, definition.dayOffset)
    const payload = {
      posting_date: postingDate,
      description: definition.description,
      currency: CURRENCY,
      lines: definition.lines.map((line) => {
        const account = accountsByCode.get(line.accountCode)
        if (!account) {
          throw new Error(`حساب ${line.accountCode} برای سند «${definition.description}» پیدا نشد.`)
        }
        return {
          account_id: account.id,
          side: line.side,
          amount_minor: line.amountMinor,
          description: line.description,
        }
      }),
    }

    const result = await apiRequest('/v1/journals', {
      method: 'POST',
      token,
      headers: { 'Idempotency-Key': definition.key },
      body: payload,
    })
    const journal = result && result.journal
    if (
      !journal ||
      typeof journal.id !== 'string' ||
      journal.id.length === 0 ||
      typeof journal.number !== 'number'
    ) {
      throw new Error(`پاسخ نامعتبر برای سند «${definition.description}» دریافت شد.`)
    }

    const replay = Boolean(result.idempotent_replay)
    const journalDate =
      typeof journal.posting_date === 'string' && journal.posting_date.length > 0
        ? journal.posting_date
        : postingDate
    if (replay) {
      replayCount += 1
      console.log(
        `[journals] replay: #${journal.number} — ${definition.description} (${journalDate}) id=${journal.id}`,
      )
    } else {
      createdCount += 1
      console.log(
        `[journals] ثبت شد: #${journal.number} — ${definition.description} (${journalDate}) id=${journal.id}`,
      )
    }
  }

  return { createdCount, replayCount }
}

async function main() {
  assertDefinitions()
  if (!isValidDate(SEED_DATE)) {
    throw new Error(`مقدار MINIERP_SEED_DATE نامعتبر است: «${SEED_DATE}». قالب معتبر YYYY-MM-DD است.`)
  }

  console.log(`[seed] شروع ساخت داده نمونه (تاریخ پایه: ${SEED_DATE})`)
  const auth = await login()
  console.log(`[auth] ورود ادمین موفق بود (user_id=${auth.userID}، role=${auth.role})`)

  const accounts = await ensureAccounts(auth.token)
  const journals = await postJournals(auth.token, accounts.resolved)

  console.log(
    `[summary] حساب‌ها: ${accounts.createdCount} ساخته‌شده، ${accounts.existingCount} موجود | اسناد: ${journals.createdCount} ثبت‌شده، ${journals.replayCount} replay`,
  )
}

main().catch((error) => {
  const message = error instanceof Error ? error.message : String(error)
  console.error(`[seed] خطا: ${message}`)
  process.exitCode = 1
})
