import { useEffect, useMemo, useState, type ChangeEvent, type FormEvent } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { useAuth } from '@/auth/AuthContext'
import { listAccounts, type Account } from '@/api/accounts'
import {
  getJournal,
  reverseJournal,
  type Journal,
  type ReverseJournalInput,
} from '@/api/journals'
import { ApiError } from '@/lib/api'
import {
  currencyLabel,
  formatAmount,
  formatDate,
  formatDateTime,
  toPersianDigits,
} from '@/lib/format'
import { journalSideLabel } from '@/lib/labels'
import JalaliDateInput from '@/components/common/JalaliDateInput'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import Input from '@/components/ui/Input'
import Spinner from '@/components/ui/Spinner'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '@/components/ui/Table'

const DESCRIPTION_MAX_LENGTH = 512
const ACCOUNTS_PAGE_LIMIT = 100
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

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

function JournalDetailContent({ id }: { id: string }) {
  const { canManageAccounting } = useAuth()
  const location = useLocation()
  const locationState = location.state as { idempotent_replay?: boolean } | null
  const showIdempotentReplay = locationState?.idempotent_replay === true
  const isValidId = UUID_PATTERN.test(id)

  const [journal, setJournal] = useState<Journal | null>(null)
  const [accounts, setAccounts] = useState<Account[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [reloadKey, setReloadKey] = useState(0)

  const [postingDate, setPostingDate] = useState(() => todayIsoDate())
  const [postingDateError, setPostingDateError] = useState<string | undefined>(undefined)
  const [description, setDescription] = useState('')
  const [descriptionError, setDescriptionError] = useState<string | undefined>(undefined)
  const [idempotencyKey, setIdempotencyKey] = useState(() => generateIdempotencyKey())
  const [reversing, setReversing] = useState(false)
  const [reverseError, setReverseError] = useState<string | null>(null)
  const [reversedJournal, setReversedJournal] = useState<Journal | null>(null)

  useEffect(() => {
    if (!isValidId) {
      return
    }
    let cancelled = false

    async function load() {
      setLoading(true)
      setLoadError(null)
      try {
        const [journalResponse, accountsResponse] = await Promise.all([
          getJournal(id),
          listAccounts({ limit: ACCOUNTS_PAGE_LIMIT, includeInactive: true }),
        ])
        if (!cancelled) {
          setJournal(journalResponse)
          setAccounts(accountsResponse.items)
        }
      } catch (error) {
        if (!cancelled) {
          setJournal(null)
          setAccounts([])
          setLoadError(describeError(error, 'خطا در دریافت سند.'))
        }
      } finally {
        if (!cancelled) {
          setLoading(false)
        }
      }
    }

    void load()
    return () => {
      cancelled = true
    }
  }, [id, isValidId, reloadKey])

  const accountsById = useMemo(
    () => new Map(accounts.map((account) => [account.id, account])),
    [accounts],
  )

  const ambiguousLoadError = !isValidId ? 'سند مورد نظر یافت نشد.' : loadError
  const showLoading = isValidId && loading
  const showLoadError = !isValidId || (!loading && loadError !== null)

  function handlePostingDateChange(value: string) {
    setPostingDate(value)
    if (postingDateError) {
      setPostingDateError(undefined)
    }
    if (reverseError) {
      setReverseError(null)
    }
  }

  function handleDescriptionChange(event: ChangeEvent<HTMLInputElement>) {
    setDescription(event.target.value)
    if (descriptionError) {
      setDescriptionError(undefined)
    }
    if (reverseError) {
      setReverseError(null)
    }
  }

  async function handleReverseSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!journal || reversing) {
      return
    }

    const trimmedDescription = description.trim()
    let hasError = false
    if (!postingDate) {
      setPostingDateError('تاریخ برگشت الزامی است.')
      hasError = true
    }
    if (trimmedDescription.length > DESCRIPTION_MAX_LENGTH) {
      setDescriptionError(
        `شرح نباید بیشتر از ${toPersianDigits(DESCRIPTION_MAX_LENGTH)} کاراکتر باشد.`,
      )
      hasError = true
    }
    if (hasError) {
      return
    }

    setPostingDateError(undefined)
    setDescriptionError(undefined)
    setReverseError(null)
    setReversing(true)
    try {
      const input: ReverseJournalInput = { posting_date: postingDate }
      if (trimmedDescription) {
        input.description = trimmedDescription
      }
      const result = await reverseJournal(journal.id, input, idempotencyKey)
      setReversedJournal(result.journal)
      setDescription('')
      setIdempotencyKey(generateIdempotencyKey())
      setReversing(false)
      setReloadKey((key) => key + 1)
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.fields?.posting_date) {
          setPostingDateError(error.fields.posting_date)
        }
        if (error.fields?.description) {
          setDescriptionError(error.fields.description)
        }
        setReverseError(error.message || 'ثبت برگشت سند ناموفق بود.')
      } else {
        setReverseError('ثبت برگشت سند ناموفق بود.')
      }
      setReversing(false)
    }
  }

  function handleRetry() {
    setReloadKey((key) => key + 1)
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-text">جزئیات سند</h1>
          <p className="mt-1 text-sm text-muted">مشاهده سطرهای سند و امکان برگشت آن</p>
        </div>
        <Link
          to="/journals"
          className="text-sm font-medium text-primary underline-offset-2 hover:underline"
        >
          بازگشت به فهرست اسناد
        </Link>
      </header>

      {showIdempotentReplay ? (
        <Alert variant="info">
          این سند قبلاً با همین درخواست ثبت شده بود؛ سند موجود نمایش داده می‌شود.
        </Alert>
      ) : null}

      {reversedJournal ? (
        <Alert variant="success">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>
              سند برگشتی شماره {toPersianDigits(reversedJournal.number)} با موفقیت ثبت شد.
            </span>
            <Link
              to={`/journals/${reversedJournal.id}`}
              className="font-medium underline underline-offset-2"
            >
              مشاهده سند برگشتی
            </Link>
          </div>
        </Alert>
      ) : null}

      {showLoading ? (
        <div className="flex items-center justify-center gap-2 p-6 text-sm text-muted">
          <Spinner label="در حال بارگذاری سند" />
          <span>در حال بارگذاری سند...</span>
        </div>
      ) : showLoadError ? (
        <Alert variant="danger">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>{ambiguousLoadError}</span>
            {isValidId ? (
              <Button variant="secondary" size="sm" onClick={handleRetry}>
                تلاش دوباره
              </Button>
            ) : null}
          </div>
        </Alert>
      ) : journal ? (
        <>
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
              <CardTitle>اطلاعات سند</CardTitle>
              {journal.reversal_of_id ? <Badge variant="warning">برگشتی</Badge> : null}
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                <div>
                  <dt className="text-xs text-muted">شماره سند</dt>
                  <dd className="mt-1 text-sm font-medium tabular-nums text-text">
                    {toPersianDigits(journal.number)}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">تاریخ سند</dt>
                  <dd className="mt-1 text-sm font-medium tabular-nums text-text">
                    {formatDate(journal.posting_date)}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">ارز</dt>
                  <dd className="mt-1 text-sm font-medium text-text">
                    {currencyLabel(journal.currency) || '—'}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">جمع بدهکار</dt>
                  <dd className="mt-1 text-sm font-medium tabular-nums text-text">
                    {formatAmount(journal.total_debit_minor, journal.currency)}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">جمع بستانکار</dt>
                  <dd className="mt-1 text-sm font-medium tabular-nums text-text">
                    {formatAmount(journal.total_credit_minor, journal.currency)}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">تاریخ ایجاد</dt>
                  <dd className="mt-1 text-sm font-medium tabular-nums text-text">
                    {formatDateTime(journal.created_at)}
                  </dd>
                </div>
                <div className="sm:col-span-2 lg:col-span-3">
                  <dt className="text-xs text-muted">شرح</dt>
                  <dd className="mt-1 text-sm text-text">{journal.description || '—'}</dd>
                </div>
                {journal.reversal_of_id ? (
                  <div className="sm:col-span-2 lg:col-span-3">
                    <dt className="text-xs text-muted">سند اصلی</dt>
                    <dd className="mt-1 flex flex-wrap items-center gap-2 text-sm">
                      <span className="font-mono text-xs text-muted" dir="ltr">
                        {journal.reversal_of_id}
                      </span>
                      <Link
                        to={`/journals/${journal.reversal_of_id}`}
                        className="font-medium text-primary underline-offset-2 hover:underline"
                      >
                        مشاهده سند اصلی
                      </Link>
                    </dd>
                  </div>
                ) : null}
              </dl>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>سطرهای سند</CardTitle>
            </CardHeader>
            <CardContent>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableHeaderCell>ردیف</TableHeaderCell>
                    <TableHeaderCell>حساب</TableHeaderCell>
                    <TableHeaderCell>نوع</TableHeaderCell>
                    <TableHeaderCell>مبلغ</TableHeaderCell>
                    <TableHeaderCell>شرح</TableHeaderCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {journal.lines.map((line) => {
                    const account = accountsById.get(line.account_id)
                    return (
                      <TableRow key={line.id}>
                        <TableCell className="tabular-nums">
                          {toPersianDigits(line.line_no)}
                        </TableCell>
                        <TableCell>
                          {account ? (
                            `${toPersianDigits(account.code)} - ${account.name}`
                          ) : (
                            <span className="font-mono text-xs" dir="ltr">
                              {line.account_id}
                            </span>
                          )}
                        </TableCell>
                        <TableCell>
                          <Badge variant={line.side === 'debit' ? 'info' : 'neutral'}>
                            {journalSideLabel(line.side)}
                          </Badge>
                        </TableCell>
                        <TableCell className="tabular-nums">
                          {formatAmount(line.amount_minor, journal.currency)}
                        </TableCell>
                        <TableCell>{line.description || '—'}</TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            </CardContent>
          </Card>

          {canManageAccounting && !reversedJournal ? (
            <Card>
              <CardHeader>
                <CardTitle>برگشت سند</CardTitle>
              </CardHeader>
              <CardContent>
                <form noValidate onSubmit={handleReverseSubmit} className="flex flex-col gap-4">
                  <p className="text-sm text-muted">
                    با ثبت برگشت، سند جدیدی با سطرهای معکوس ساخته می‌شود و سند اصلی
                    تغییرناپذیر باقی می‌ماند.
                  </p>
                  {reverseError ? <Alert variant="danger">{reverseError}</Alert> : null}
                  <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                    <JalaliDateInput
                      label="تاریخ برگشت"
                      name="posting_date"
                      value={postingDate}
                      onChange={handlePostingDateChange}
                      error={postingDateError}
                      required
                      disabled={reversing}
                    />
                    <Input
                      label="شرح (اختیاری)"
                      name="description"
                      value={description}
                      onChange={handleDescriptionChange}
                      error={descriptionError}
                      hint="حداکثر ۵۱۲ کاراکتر"
                      disabled={reversing}
                    />
                  </div>
                  <div className="flex justify-end">
                    <Button type="submit" loading={reversing}>
                      ثبت برگشت سند
                    </Button>
                  </div>
                </form>
              </CardContent>
            </Card>
          ) : null}
        </>
      ) : null}
    </div>
  )
}

export default function JournalDetailPage() {
  const { id = '' } = useParams<{ id: string }>()
  return <JournalDetailContent key={id} id={id} />
}
