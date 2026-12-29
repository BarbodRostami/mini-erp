import { useEffect, useMemo, useRef, useState, type ChangeEvent, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '@/auth/AuthContext'
import { listAccounts, type Account } from '@/api/accounts'
import {
  postJournal,
  type JournalSide,
  type PostJournalInput,
  type PostJournalLineInput,
} from '@/api/journals'
import { parseAmountMinor } from '@/lib/amount'
import { ApiError } from '@/lib/api'
import { formatAmount, toPersianDigits } from '@/lib/format'
import { isValidGregorianDate } from '@/lib/jalali'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import Input from '@/components/ui/Input'
import Select from '@/components/ui/Select'
import Spinner from '@/components/ui/Spinner'
import JalaliDateInput from '@/components/common/JalaliDateInput'

const DESCRIPTION_MAX_LENGTH = 512
const LINE_DESCRIPTION_MAX_LENGTH = 256
const MIN_LINES = 2
const MAX_LINES = 100
const ACCOUNTS_PAGE_LIMIT = 100

interface LineDraft {
  key: string
  accountId: string
  side: JournalSide
  amount: string
  description: string
}

type LineField = 'accountId' | 'side' | 'amount' | 'description'

interface LineErrors {
  accountId?: string
  side?: string
  amount?: string
  description?: string
}

interface FormErrors {
  postingDate?: string
  description?: string
  currency?: string
  lines?: string
  lineErrors: Record<string, LineErrors>
  isValid: boolean
}

interface ServerFieldErrors {
  postingDate?: string
  description?: string
  currency?: string
  lines?: string
  lineErrors: Record<string, LineErrors>
}

interface TouchedState {
  postingDate: boolean
  description: boolean
  currency: boolean
  lines: Record<string, Partial<Record<LineField, boolean>>>
}

function describeError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message || fallback
  }
  return fallback
}

function todayIsoDate(): string {
  const now = new Date()
  const year = now.getFullYear()
  const month = String(now.getMonth() + 1).padStart(2, '0')
  const day = String(now.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

function generateIdempotencyKey(): string {
  return crypto.randomUUID()
}

function isValidIsoDate(value: string): boolean {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!match) {
    return false
  }
  return isValidGregorianDate(Number(match[1]), Number(match[2]), Number(match[3]))
}

function validateForm(
  postingDate: string,
  description: string,
  currency: string,
  lines: LineDraft[],
): FormErrors {
  const errors: FormErrors = { lineErrors: {}, isValid: true }

  if (!postingDate) {
    errors.postingDate = 'تاریخ سند الزامی است.'
  } else if (!isValidIsoDate(postingDate)) {
    errors.postingDate = 'تاریخ سند معتبر نیست.'
  }

  if (description.trim().length > DESCRIPTION_MAX_LENGTH) {
    errors.description = `شرح نباید بیشتر از ${toPersianDigits(DESCRIPTION_MAX_LENGTH)} کاراکتر باشد.`
  }

  const normalizedCurrency = currency.trim().toUpperCase()
  if (!normalizedCurrency) {
    errors.currency = 'ارز سند الزامی است.'
  } else if (!/^[A-Z]{3}$/.test(normalizedCurrency)) {
    errors.currency = 'کد ارز باید ۳ حرف انگلیسی باشد.'
  }

  if (lines.length < MIN_LINES) {
    errors.lines = `حداقل ${toPersianDigits(MIN_LINES)} سطر برای سند لازم است.`
  } else if (lines.length > MAX_LINES) {
    errors.lines = `حداکثر ${toPersianDigits(MAX_LINES)} سطر مجاز است.`
  }

  for (const line of lines) {
    const lineErrors: LineErrors = {}
    if (!line.accountId) {
      lineErrors.accountId = 'انتخاب حساب الزامی است.'
    }
    if (!line.amount.trim()) {
      lineErrors.amount = 'مبلغ الزامی است.'
    } else if (parseAmountMinor(line.amount) === null) {
      lineErrors.amount = 'مبلغ باید عدد صحیح بزرگ‌تر از صفر باشد.'
    }
    if (line.description.trim().length > LINE_DESCRIPTION_MAX_LENGTH) {
      lineErrors.description = `توضیح سطر نباید بیشتر از ${toPersianDigits(LINE_DESCRIPTION_MAX_LENGTH)} کاراکتر باشد.`
    }
    if (Object.keys(lineErrors).length > 0) {
      errors.lineErrors[line.key] = lineErrors
    }
  }

  errors.isValid =
    !errors.postingDate &&
    !errors.description &&
    !errors.currency &&
    !errors.lines &&
    Object.keys(errors.lineErrors).length === 0

  return errors
}

function mapServerFieldErrors(
  fields: Record<string, string>,
  lines: LineDraft[],
): ServerFieldErrors {
  const mapped: ServerFieldErrors = { lineErrors: {} }

  for (const [key, message] of Object.entries(fields)) {
    if (key === 'posting_date') {
      mapped.postingDate = message
      continue
    }
    if (key === 'description') {
      mapped.description = message
      continue
    }
    if (key === 'currency') {
      mapped.currency = message
      continue
    }
    if (key === 'lines') {
      mapped.lines = message
      continue
    }

    const match = /^lines\[(\d+)\]\.(account_id|side|amount_minor|description)$/.exec(key)
    if (!match) {
      continue
    }
    const line = lines[Number(match[1])]
    if (!line) {
      continue
    }
    const field = match[2]
    const lineErrors = mapped.lineErrors[line.key] ?? {}
    if (field === 'account_id') {
      lineErrors.accountId = message
    } else if (field === 'side') {
      lineErrors.side = message
    } else if (field === 'amount_minor') {
      lineErrors.amount = message
    } else {
      lineErrors.description = message
    }
    mapped.lineErrors[line.key] = lineErrors
  }

  return mapped
}

function JournalCreateAccessDenied() {
  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-2xl font-bold text-text">ثبت سند جدید</h1>
        <p className="mt-1 text-sm text-muted">ایجاد سند حسابداری دوطرفه با چند سطر</p>
      </header>
      <Alert variant="danger">
        <div className="flex flex-col items-start gap-2">
          <span>شما به این صفحه دسترسی ندارید. ثبت سند جدید فقط برای مدیر و حسابدار مجاز است.</span>
          <Link
            to="/journals"
            className="font-medium underline underline-offset-2"
          >
            بازگشت به فهرست اسناد
          </Link>
        </div>
      </Alert>
    </div>
  )
}

function JournalCreateForm() {
  const navigate = useNavigate()

  const [postingDate, setPostingDate] = useState(() => todayIsoDate())
  const [description, setDescription] = useState('')
  const [currency, setCurrency] = useState('IRR')
  const [idempotencyKey] = useState(() => generateIdempotencyKey())

  const nextLineKeyRef = useRef(2)
  const [lines, setLines] = useState<LineDraft[]>(() => [
    { key: 'line-0', accountId: '', side: 'debit', amount: '', description: '' },
    { key: 'line-1', accountId: '', side: 'credit', amount: '', description: '' },
  ])

  const [accounts, setAccounts] = useState<Account[]>([])
  const [accountsLoading, setAccountsLoading] = useState(true)
  const [accountsError, setAccountsError] = useState<string | null>(null)
  const [accountsReloadKey, setAccountsReloadKey] = useState(0)

  const [touched, setTouched] = useState<TouchedState>({
    postingDate: false,
    description: false,
    currency: false,
    lines: {},
  })
  const [serverErrors, setServerErrors] = useState<ServerFieldErrors>({ lineErrors: {} })
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    let cancelled = false

    async function loadAccounts() {
      setAccountsLoading(true)
      setAccountsError(null)
      try {
        const activeAccounts: Account[] = []
        const seenIds = new Set<string>()
        let offset = 0

        while (true) {
          const response = await listAccounts({
            limit: ACCOUNTS_PAGE_LIMIT,
            offset,
            includeInactive: false,
          })
          const page = response.items ?? []
          let added = 0
          for (const account of page) {
            if (account.is_active && !seenIds.has(account.id)) {
              seenIds.add(account.id)
              activeAccounts.push(account)
              added += 1
            }
          }
          if (page.length < ACCOUNTS_PAGE_LIMIT || added === 0) {
            break
          }
          offset += ACCOUNTS_PAGE_LIMIT
        }

        if (!cancelled) {
          setAccounts(activeAccounts)
        }
      } catch (error) {
        if (!cancelled) {
          setAccounts([])
          setAccountsError(describeError(error, 'خطا در دریافت فهرست حساب‌ها.'))
        }
      } finally {
        if (!cancelled) {
          setAccountsLoading(false)
        }
      }
    }

    void loadAccounts()
    return () => {
      cancelled = true
    }
  }, [accountsReloadKey])

  const formErrors = useMemo(
    () => validateForm(postingDate, description, currency, lines),
    [postingDate, description, currency, lines],
  )

  const totals = useMemo(() => {
    let debit = 0
    let credit = 0
    for (const line of lines) {
      const amount = parseAmountMinor(line.amount)
      if (amount === null) {
        continue
      }
      if (line.side === 'debit') {
        debit += amount
      } else {
        credit += amount
      }
    }
    return {
      debit,
      credit,
      difference: Math.abs(debit - credit),
    }
  }, [lines])

  const isBalanced = totals.debit > 0 && totals.debit === totals.credit
  const displayCurrency = currency.trim().toUpperCase() || 'IRR'
  const canSubmit =
    formErrors.isValid &&
    isBalanced &&
    !submitting &&
    !accountsLoading &&
    accountsError === null

  const postingDateError =
    serverErrors.postingDate ?? (touched.postingDate ? formErrors.postingDate : undefined)
  const descriptionError =
    serverErrors.description ?? (touched.description ? formErrors.description : undefined)
  const currencyError =
    serverErrors.currency ?? (touched.currency ? formErrors.currency : undefined)
  const linesError = serverErrors.lines ?? formErrors.lines

  function lineError(line: LineDraft, field: LineField): string | undefined {
    const serverMessage = serverErrors.lineErrors[line.key]?.[field]
    if (serverMessage) {
      return serverMessage
    }
    const isTouched = touched.lines[line.key]?.[field]
    if (!isTouched) {
      return undefined
    }
    return formErrors.lineErrors[line.key]?.[field]
  }

  function clearSubmitError() {
    if (submitError) {
      setSubmitError(null)
    }
  }

  function clearServerHeaderField(field: 'postingDate' | 'description' | 'currency') {
    setServerErrors((previous) => {
      if (!previous[field]) {
        return previous
      }
      return { ...previous, [field]: undefined }
    })
  }

  function markHeaderTouched(field: 'postingDate' | 'description' | 'currency') {
    setTouched((previous) => {
      if (previous[field]) {
        return previous
      }
      return { ...previous, [field]: true }
    })
  }

  function handlePostingDateChange(value: string) {
    setPostingDate(value)
    markHeaderTouched('postingDate')
    clearServerHeaderField('postingDate')
    clearSubmitError()
  }

  function handleDescriptionChange(event: ChangeEvent<HTMLInputElement>) {
    setDescription(event.target.value)
    markHeaderTouched('description')
    clearServerHeaderField('description')
    clearSubmitError()
  }

  function handleCurrencyChange(event: ChangeEvent<HTMLInputElement>) {
    setCurrency(event.target.value.toUpperCase())
    markHeaderTouched('currency')
    clearServerHeaderField('currency')
    clearSubmitError()
  }

  function handleLineChange<K extends LineField>(key: string, field: K, value: LineDraft[K]) {
    setLines((previous) =>
      previous.map((line) => (line.key === key ? { ...line, [field]: value } : line)),
    )
    setTouched((previous) => {
      const lineTouched = previous.lines[key] ?? {}
      if (lineTouched[field]) {
        return previous
      }
      return {
        ...previous,
        lines: {
          ...previous.lines,
          [key]: { ...lineTouched, [field]: true },
        },
      }
    })
    setServerErrors((previous) => {
      const lineErrors = previous.lineErrors[key]
      if (!lineErrors || !lineErrors[field]) {
        return previous
      }
      const nextLineErrors = { ...lineErrors }
      delete nextLineErrors[field]
      const nextAllLineErrors = { ...previous.lineErrors }
      if (Object.keys(nextLineErrors).length > 0) {
        nextAllLineErrors[key] = nextLineErrors
      } else {
        delete nextAllLineErrors[key]
      }
      return { ...previous, lineErrors: nextAllLineErrors }
    })
    clearSubmitError()
  }

  function handleAddLine() {
    if (submitting || lines.length >= MAX_LINES) {
      return
    }
    const key = `line-${nextLineKeyRef.current}`
    nextLineKeyRef.current += 1
    setLines((previous) => [
      ...previous,
      { key, accountId: '', side: 'debit', amount: '', description: '' },
    ])
    setServerErrors((previous) => ({
      ...previous,
      lines: undefined,
      lineErrors: {},
    }))
    clearSubmitError()
  }

  function handleRemoveLine(key: string) {
    if (submitting || lines.length <= MIN_LINES) {
      return
    }
    setLines((previous) => previous.filter((line) => line.key !== key))
    setTouched((previous) => {
      if (!previous.lines[key]) {
        return previous
      }
      const nextLines = { ...previous.lines }
      delete nextLines[key]
      return { ...previous, lines: nextLines }
    })
    setServerErrors((previous) => ({
      ...previous,
      lines: undefined,
      lineErrors: {},
    }))
    clearSubmitError()
  }

  function handleRetryAccounts() {
    setAccountsReloadKey((key) => key + 1)
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitting) {
      return
    }

    const allLineFields: Partial<Record<LineField, boolean>> = {
      accountId: true,
      side: true,
      amount: true,
      description: true,
    }
    setTouched((previous) => ({
      ...previous,
      postingDate: true,
      description: true,
      currency: true,
      lines: Object.fromEntries(lines.map((line) => [line.key, allLineFields])),
    }))

    if (!formErrors.isValid || !isBalanced || accountsLoading || accountsError !== null) {
      return
    }

    const payloadLines: PostJournalLineInput[] = []
    for (const line of lines) {
      const amount = parseAmountMinor(line.amount)
      if (amount === null) {
        return
      }
      const lineInput: PostJournalLineInput = {
        account_id: line.accountId,
        side: line.side,
        amount_minor: amount,
      }
      const lineDescription = line.description.trim()
      if (lineDescription) {
        lineInput.description = lineDescription
      }
      payloadLines.push(lineInput)
    }

    const payload: PostJournalInput = {
      posting_date: postingDate,
      currency: currency.trim().toUpperCase(),
      lines: payloadLines,
    }
    const trimmedDescription = description.trim()
    if (trimmedDescription) {
      payload.description = trimmedDescription
    }

    setSubmitError(null)
    setServerErrors({ lineErrors: {} })
    setSubmitting(true)
    try {
      const result = await postJournal(payload, idempotencyKey)
      navigate(`/journals/${result.journal.id}`, {
        state: { idempotent_replay: result.idempotent_replay },
      })
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.fields) {
          setServerErrors(mapServerFieldErrors(error.fields, lines))
        }
        setSubmitError(error.message || 'ثبت سند ناموفق بود.')
      } else {
        setSubmitError('ثبت سند ناموفق بود.')
      }
      setSubmitting(false)
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-text">ثبت سند جدید</h1>
          <p className="mt-1 text-sm text-muted">ایجاد سند حسابداری دوطرفه با چند سطر</p>
        </div>
        <Link
          to="/journals"
          className="text-sm font-medium text-primary underline-offset-2 hover:underline"
        >
          بازگشت به فهرست اسناد
        </Link>
      </header>

      <form noValidate onSubmit={handleSubmit} className="flex flex-col gap-4">
        {submitError ? <Alert variant="danger">{submitError}</Alert> : null}

        <Card>
          <CardHeader>
            <CardTitle>اطلاعات سند</CardTitle>
          </CardHeader>
          <CardContent className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <JalaliDateInput
              label="تاریخ سند"
              name="posting_date"
              value={postingDate}
              onChange={handlePostingDateChange}
              error={postingDateError}
              required
              disabled={submitting}
            />
            <Input
              label="شرح (اختیاری)"
              name="description"
              value={description}
              onChange={handleDescriptionChange}
              error={descriptionError}
              hint="حداکثر ۵۱۲ کاراکتر"
              disabled={submitting}
            />
            <Input
              label="ارز"
              name="currency"
              value={currency}
              onChange={handleCurrencyChange}
              error={currencyError}
              hint="کد سه‌حرفی، مانند IRR"
              placeholder="IRR"
              autoComplete="off"
              disabled={submitting}
            />
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
            <CardTitle>سطرهای سند</CardTitle>
            <span className="text-xs text-muted">
              {toPersianDigits(lines.length)} سطر از حداکثر {toPersianDigits(MAX_LINES)} سطر
            </span>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            {accountsLoading ? (
              <div className="flex items-center justify-center gap-2 p-2 text-sm text-muted">
                <Spinner label="در حال بارگذاری حساب‌ها" />
                <span>در حال بارگذاری حساب‌ها...</span>
              </div>
            ) : null}

            {accountsError ? (
              <Alert variant="danger">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span>{accountsError}</span>
                  <Button variant="secondary" size="sm" onClick={handleRetryAccounts}>
                    تلاش دوباره
                  </Button>
                </div>
              </Alert>
            ) : null}

            {linesError ? <Alert variant="danger">{linesError}</Alert> : null}

            {lines.map((line, index) => (
              <div
                key={line.key}
                role="group"
                aria-label={`سطر ${toPersianDigits(index + 1)}`}
                className="rounded-md border border-border p-3"
              >
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <h3 className="text-sm font-semibold text-text">
                    سطر {toPersianDigits(index + 1)}
                  </h3>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={lines.length <= MIN_LINES || submitting}
                    onClick={() => handleRemoveLine(line.key)}
                  >
                    حذف سطر
                  </Button>
                </div>
                <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-4">
                  <Select
                    label="حساب"
                    name={`lines[${index}].account_id`}
                    value={line.accountId}
                    onChange={(event) =>
                      handleLineChange(line.key, 'accountId', event.target.value)
                    }
                    error={lineError(line, 'accountId')}
                    disabled={submitting || accountsLoading}
                    required
                  >
                    <option value="">انتخاب حساب</option>
                    {accounts.map((account) => (
                      <option key={account.id} value={account.id}>
                        {`${toPersianDigits(account.code)} - ${account.name}`}
                      </option>
                    ))}
                  </Select>
                  <Select
                    label="نوع"
                    name={`lines[${index}].side`}
                    value={line.side}
                    onChange={(event) =>
                      handleLineChange(line.key, 'side', event.target.value as JournalSide)
                    }
                    error={lineError(line, 'side')}
                    disabled={submitting}
                    required
                  >
                    <option value="debit">بدهکار</option>
                    <option value="credit">بستانکار</option>
                  </Select>
                  <Input
                    label="مبلغ"
                    name={`lines[${index}].amount_minor`}
                    value={line.amount}
                    onChange={(event) => handleLineChange(line.key, 'amount', event.target.value)}
                    error={lineError(line, 'amount')}
                    placeholder="مثلاً ۱٬۵۰۰٬۰۰۰"
                    inputMode="numeric"
                    autoComplete="off"
                    disabled={submitting}
                    required
                  />
                  <Input
                    label="توضیح"
                    name={`lines[${index}].description`}
                    value={line.description}
                    onChange={(event) =>
                      handleLineChange(line.key, 'description', event.target.value)
                    }
                    error={lineError(line, 'description')}
                    hint="حداکثر ۲۵۶ کاراکتر"
                    disabled={submitting}
                  />
                </div>
              </div>
            ))}

            <div className="flex flex-wrap items-center justify-between gap-2">
              <Button
                variant="secondary"
                disabled={lines.length >= MAX_LINES || submitting}
                onClick={handleAddLine}
              >
                افزودن سطر
              </Button>
              <span className="text-xs text-muted">
                حداقل {toPersianDigits(MIN_LINES)} سطر برای ثبت سند لازم است.
              </span>
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
            <CardTitle>جمع و تراز سند</CardTitle>
            <Badge variant={isBalanced ? 'success' : 'warning'}>
              {isBalanced ? 'متوازن' : 'نامتوازن'}
            </Badge>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            <dl
              aria-live="polite"
              className="grid grid-cols-1 gap-4 sm:grid-cols-3"
            >
              <div>
                <dt className="text-xs text-muted">جمع بدهکار</dt>
                <dd className="mt-1 text-sm font-semibold tabular-nums text-text">
                  {formatAmount(totals.debit, displayCurrency)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted">جمع بستانکار</dt>
                <dd className="mt-1 text-sm font-semibold tabular-nums text-text">
                  {formatAmount(totals.credit, displayCurrency)}
                </dd>
              </div>
              <div>
                <dt className="text-xs text-muted">اختلاف</dt>
                <dd className="mt-1 text-sm font-semibold tabular-nums text-text">
                  {formatAmount(totals.difference, displayCurrency)}
                </dd>
              </div>
            </dl>
            <div className="flex flex-wrap items-center justify-end gap-2 border-t border-border pt-4">
              <Link
                to="/journals"
                className="inline-flex items-center justify-center rounded-md border border-border bg-surface px-4 py-2 text-sm font-medium text-text transition-colors hover:bg-surface-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background"
              >
                انصراف
              </Link>
              <Button type="submit" loading={submitting} disabled={!canSubmit}>
                ثبت سند
              </Button>
            </div>
          </CardContent>
        </Card>
      </form>
    </div>
  )
}

export default function JournalCreatePage() {
  const { canManageAccounting } = useAuth()
  if (!canManageAccounting) {
    return <JournalCreateAccessDenied />
  }
  return <JournalCreateForm />
}
