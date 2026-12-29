import { useEffect, useState, type ChangeEvent, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { useAuth } from '@/auth/AuthContext'
import { listAccounts } from '@/api/accounts'
import { listJournals, type Journal } from '@/api/journals'
import { listPeriodLocks, lockPeriod, type PeriodLock } from '@/api/periods'
import { getTrialBalance, type TrialBalanceResponse } from '@/api/reports'
import { ApiError } from '@/lib/api'
import { cn } from '@/lib/cn'
import { formatAmount, formatDate, formatDateTime, toPersianDigits } from '@/lib/format'
import { normalizeDigits } from '@/lib/jalali'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
import EmptyState from '@/components/ui/EmptyState'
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

const ACTIVE_ACCOUNTS_LIMIT = 100
const RECENT_JOURNALS_LIMIT = 5
const PERIOD_PATTERN = /^\d{4}-(0[1-9]|1[0-2])$/

const QUICK_ACTION_BASE =
  'inline-flex items-center justify-center gap-2 rounded-md px-4 py-2 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background'
const QUICK_ACTION_PRIMARY = 'btn-glow bg-primary text-primary-contrast hover:bg-primary-strong'
const QUICK_ACTION_SECONDARY =
  'border border-border bg-surface text-text hover:bg-surface-muted'

function describeError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message || fallback
  }
  return fallback
}

function normalizePeriodInput(value: string): string | null {
  const normalized = normalizeDigits(value.trim())
  return PERIOD_PATTERN.test(normalized) ? normalized : null
}

function BalanceIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="h-5 w-5"
      aria-hidden="true"
    >
      <path d="M12 3v18M8 21h8M5 7h14M7 7l-2.5 6a3 3 0 0 0 5 0L7 7ZM17 7l-2.5 6a3 3 0 0 0 5 0L17 7Z" />
    </svg>
  )
}

function UsersIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="h-5 w-5"
      aria-hidden="true"
    >
      <path d="M16 19v-1.5a3.5 3.5 0 0 0-3.5-3.5h-5A3.5 3.5 0 0 0 4 17.5V19M10 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM20 19v-1.5a3.5 3.5 0 0 0-2.6-3.36M15.5 4.2a3.5 3.5 0 0 1 0 6.6" />
    </svg>
  )
}

function LockIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="h-5 w-5"
      aria-hidden="true"
    >
      <path d="M7 10V7a5 5 0 0 1 10 0v3M6 10h12a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-8a1 1 0 0 1 1-1Z" />
    </svg>
  )
}

interface SectionErrorProps {
  message: string
  onRetry: () => void
}

function SectionError({ message, onRetry }: SectionErrorProps) {
  return (
    <Alert variant="danger">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span>{message}</span>
        <Button variant="secondary" size="sm" onClick={onRetry}>
          تلاش دوباره
        </Button>
      </div>
    </Alert>
  )
}

export default function DashboardPage() {
  const { canManageAccounting, isAdmin } = useAuth()

  const [trialBalance, setTrialBalance] = useState<TrialBalanceResponse | null>(null)
  const [trialBalanceLoading, setTrialBalanceLoading] = useState(true)
  const [trialBalanceError, setTrialBalanceError] = useState<string | null>(null)
  const [trialBalanceReloadKey, setTrialBalanceReloadKey] = useState(0)

  const [activeAccountsCount, setActiveAccountsCount] = useState<number | null>(null)
  const [accountsLoading, setAccountsLoading] = useState(true)
  const [accountsError, setAccountsError] = useState<string | null>(null)
  const [accountsReloadKey, setAccountsReloadKey] = useState(0)

  const [recentJournals, setRecentJournals] = useState<Journal[]>([])
  const [journalsLoading, setJournalsLoading] = useState(true)
  const [journalsError, setJournalsError] = useState<string | null>(null)
  const [journalsReloadKey, setJournalsReloadKey] = useState(0)

  const [locks, setLocks] = useState<PeriodLock[]>([])
  const [locksLoading, setLocksLoading] = useState(true)
  const [locksError, setLocksError] = useState<string | null>(null)
  const [locksReloadKey, setLocksReloadKey] = useState(0)

  const [periodInput, setPeriodInput] = useState('')
  const [periodFieldError, setPeriodFieldError] = useState<string | undefined>(undefined)
  const [locking, setLocking] = useState(false)
  const [lockError, setLockError] = useState<string | null>(null)
  const [lockSuccess, setLockSuccess] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false

    async function load() {
      setTrialBalanceLoading(true)
      setTrialBalanceError(null)
      try {
        const response = await getTrialBalance()
        if (!cancelled) {
          setTrialBalance(response)
        }
      } catch (error) {
        if (!cancelled) {
          setTrialBalance(null)
          setTrialBalanceError(describeError(error, 'خطا در دریافت تراز آزمایشی.'))
        }
      } finally {
        if (!cancelled) {
          setTrialBalanceLoading(false)
        }
      }
    }

    void load()
    return () => {
      cancelled = true
    }
  }, [trialBalanceReloadKey])

  useEffect(() => {
    let cancelled = false

    async function load() {
      setAccountsLoading(true)
      setAccountsError(null)
      try {
        const response = await listAccounts({
          limit: ACTIVE_ACCOUNTS_LIMIT,
          includeInactive: false,
        })
        if (!cancelled) {
          setActiveAccountsCount(response.items.filter((account) => account.is_active).length)
        }
      } catch (error) {
        if (!cancelled) {
          setActiveAccountsCount(null)
          setAccountsError(describeError(error, 'خطا در دریافت فهرست حساب‌ها.'))
        }
      } finally {
        if (!cancelled) {
          setAccountsLoading(false)
        }
      }
    }

    void load()
    return () => {
      cancelled = true
    }
  }, [accountsReloadKey])

  useEffect(() => {
    let cancelled = false

    async function load() {
      setJournalsLoading(true)
      setJournalsError(null)
      try {
        const response = await listJournals({ limit: RECENT_JOURNALS_LIMIT })
        if (!cancelled) {
          setRecentJournals(response.items.slice(0, RECENT_JOURNALS_LIMIT))
        }
      } catch (error) {
        if (!cancelled) {
          setRecentJournals([])
          setJournalsError(describeError(error, 'خطا در دریافت اسناد اخیر.'))
        }
      } finally {
        if (!cancelled) {
          setJournalsLoading(false)
        }
      }
    }

    void load()
    return () => {
      cancelled = true
    }
  }, [journalsReloadKey])

  useEffect(() => {
    let cancelled = false

    async function load() {
      setLocksLoading(true)
      setLocksError(null)
      try {
        const response = await listPeriodLocks()
        if (!cancelled) {
          setLocks(response.items)
        }
      } catch (error) {
        if (!cancelled) {
          setLocks([])
          setLocksError(describeError(error, 'خطا در دریافت دوره‌های قفل‌شده.'))
        }
      } finally {
        if (!cancelled) {
          setLocksLoading(false)
        }
      }
    }

    void load()
    return () => {
      cancelled = true
    }
  }, [locksReloadKey])

  const isBalanced = trialBalance
    ? trialBalance.total_debit_minor === trialBalance.total_credit_minor
    : true

  function handlePeriodChange(event: ChangeEvent<HTMLInputElement>) {
    setPeriodInput(event.target.value)
    if (periodFieldError) {
      setPeriodFieldError(undefined)
    }
  }

  async function handleLockPeriod(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!isAdmin || locking) {
      return
    }
    const normalized = normalizePeriodInput(periodInput)
    setLockError(null)
    setLockSuccess(null)
    if (!normalized) {
      setPeriodFieldError('فرمت دوره باید YYYY-MM باشد (مثلاً ۱۴۰۵-۰۳).')
      return
    }
    setPeriodFieldError(undefined)
    setLocking(true)
    try {
      await lockPeriod(normalized)
      setPeriodInput('')
      setLockSuccess(`دوره ${toPersianDigits(normalized)} با موفقیت قفل شد.`)
      setLocksReloadKey((key) => key + 1)
    } catch (error) {
      setLockError(describeError(error, 'خطا در قفل دوره.'))
    } finally {
      setLocking(false)
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <header>
        <h1 className="text-2xl font-bold text-text">داشبورد</h1>
        <p className="mt-1 text-sm text-muted">نمای کلی وضعیت حسابداری</p>
      </header>

      <Card role="region" aria-labelledby="dashboard-quick-access-title" className="hero-card">
        <CardHeader>
          <CardTitle id="dashboard-quick-access-title">دسترسی سریع</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-wrap gap-2">
          {canManageAccounting ? (
            <Link
              to="/journals/new"
              className={cn(QUICK_ACTION_BASE, QUICK_ACTION_PRIMARY)}
            >
              ثبت سند جدید
            </Link>
          ) : null}
          <Link to="/accounts" className={cn(QUICK_ACTION_BASE, QUICK_ACTION_SECONDARY)}>
            حساب‌ها
          </Link>
          <Link
            to="/reports/trial-balance"
            className={cn(QUICK_ACTION_BASE, QUICK_ACTION_SECONDARY)}
          >
            تراز آزمایشی
          </Link>
        </CardContent>
      </Card>

      <div className="grid gap-4 md:grid-cols-3">
        <Card role="region" aria-labelledby="dashboard-kpi-trial-balance-title" className="kpi-card kpi-blue">
          <CardHeader>
            <div className="flex items-center justify-between gap-2">
              <CardTitle id="dashboard-kpi-trial-balance-title">تراز آزمایشی</CardTitle>
              <span
                aria-hidden="true"
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-primary-soft text-link"
              >
                <BalanceIcon />
              </span>
            </div>
          </CardHeader>
          <CardContent>
            {trialBalanceLoading ? (
              <div className="flex items-center gap-2 text-sm text-muted">
                <Spinner label="در حال بارگذاری تراز آزمایشی" className="h-4 w-4" />
                <span>در حال بارگذاری تراز آزمایشی...</span>
              </div>
            ) : trialBalanceError ? (
              <SectionError
                message={trialBalanceError}
                onRetry={() => setTrialBalanceReloadKey((key) => key + 1)}
              />
            ) : trialBalance ? (
              <div className="flex flex-col gap-3">
                <div>
                  <p className="text-xs text-muted">جمع بدهکار</p>
                  <p className="text-gradient mt-1 text-lg font-semibold tabular-nums">
                    {formatAmount(trialBalance.total_debit_minor, trialBalance.currency)}
                  </p>
                </div>
                <div>
                  <p className="text-xs text-muted">جمع بستانکار</p>
                  <p className="text-gradient mt-1 text-lg font-semibold tabular-nums">
                    {formatAmount(trialBalance.total_credit_minor, trialBalance.currency)}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <span className="text-sm text-muted">وضعیت توازن:</span>
                  <Badge variant={isBalanced ? 'success' : 'danger'}>
                    {isBalanced ? 'متوازن' : 'نامتوازن'}
                  </Badge>
                </div>
              </div>
            ) : null}
          </CardContent>
        </Card>

        <Card role="region" aria-labelledby="dashboard-kpi-accounts-title" className="kpi-card kpi-green">
          <CardHeader>
            <div className="flex items-center justify-between gap-2">
              <CardTitle id="dashboard-kpi-accounts-title">حساب‌های فعال</CardTitle>
              <span
                aria-hidden="true"
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-success-soft text-success"
              >
                <UsersIcon />
              </span>
            </div>
          </CardHeader>
          <CardContent>
            {accountsLoading ? (
              <div className="flex items-center gap-2 text-sm text-muted">
                <Spinner label="در حال بارگذاری حساب‌های فعال" className="h-4 w-4" />
                <span>در حال بارگذاری حساب‌های فعال...</span>
              </div>
            ) : accountsError ? (
              <SectionError
                message={accountsError}
                onRetry={() => setAccountsReloadKey((key) => key + 1)}
              />
            ) : activeAccountsCount !== null ? (
              <p className="text-gradient text-2xl font-bold tabular-nums">
                {`${toPersianDigits(activeAccountsCount)} حساب فعال`}
              </p>
            ) : null}
          </CardContent>
        </Card>

        <Card role="region" aria-labelledby="dashboard-kpi-locks-title" className="kpi-card kpi-amber">
          <CardHeader>
            <div className="flex items-center justify-between gap-2">
              <CardTitle id="dashboard-kpi-locks-title">دوره‌های قفل‌شده</CardTitle>
              <span
                aria-hidden="true"
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-warning-soft text-warning"
              >
                <LockIcon />
              </span>
            </div>
          </CardHeader>
          <CardContent>
            {locksLoading ? (
              <div className="flex items-center gap-2 text-sm text-muted">
                <Spinner label="در حال بارگذاری تعداد دوره‌های قفل‌شده" className="h-4 w-4" />
                <span>در حال بارگذاری دوره‌های قفل‌شده...</span>
              </div>
            ) : locksError ? (
              <SectionError
                message={locksError}
                onRetry={() => setLocksReloadKey((key) => key + 1)}
              />
            ) : (
              <p className="text-gradient text-2xl font-bold tabular-nums">
                {`${toPersianDigits(locks.length)} دوره قفل‌شده`}
              </p>
            )}
          </CardContent>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card role="region" aria-labelledby="dashboard-recent-journals-title">
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <CardTitle id="dashboard-recent-journals-title">اسناد اخیر</CardTitle>
              <Link
                to="/journals"
                className="text-sm font-medium text-link underline-offset-2 hover:underline"
              >
                مشاهده همه
              </Link>
            </div>
          </CardHeader>
          <CardContent>
            {journalsLoading ? (
              <div className="flex items-center gap-2 text-sm text-muted">
                <Spinner label="در حال بارگذاری اسناد اخیر" className="h-4 w-4" />
                <span>در حال بارگذاری اسناد اخیر...</span>
              </div>
            ) : journalsError ? (
              <SectionError
                message={journalsError}
                onRetry={() => setJournalsReloadKey((key) => key + 1)}
              />
            ) : recentJournals.length === 0 ? (
              <EmptyState
                title="سندی ثبت نشده است"
                description="هنوز هیچ سندی ثبت نشده است."
              />
            ) : (
              <Table>
                <TableHead>
                  <TableRow>
                    <TableHeaderCell>شماره</TableHeaderCell>
                    <TableHeaderCell>تاریخ</TableHeaderCell>
                    <TableHeaderCell>شرح</TableHeaderCell>
                    <TableHeaderCell>جمع</TableHeaderCell>
                    <TableHeaderCell>جزئیات</TableHeaderCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {recentJournals.map((journal) => (
                    <TableRow key={journal.id}>
                      <TableCell className="tabular-nums">
                        {toPersianDigits(journal.number)}
                      </TableCell>
                      <TableCell className="tabular-nums">
                        {formatDate(journal.posting_date)}
                      </TableCell>
                      <TableCell>{journal.description || '—'}</TableCell>
                      <TableCell className="tabular-nums">
                        {formatAmount(journal.total_debit_minor, journal.currency)}
                      </TableCell>
                      <TableCell>
                        <Link
                          to={`/journals/${journal.id}`}
                          className="font-medium text-link underline-offset-2 hover:underline"
                        >
                          جزئیات
                        </Link>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>

        <Card role="region" aria-labelledby="dashboard-period-locks-title">
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <CardTitle id="dashboard-period-locks-title">قفل دوره‌ها</CardTitle>
              <Button
                variant="secondary"
                size="sm"
                loading={locksLoading}
                onClick={() => setLocksReloadKey((key) => key + 1)}
              >
                به‌روزرسانی
              </Button>
            </div>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            {isAdmin ? (
              <form
                onSubmit={handleLockPeriod}
                noValidate
                className="flex flex-col gap-3 rounded-md border border-border bg-surface-muted p-3"
              >
                <div className="flex flex-wrap items-start gap-2">
                  <div className="w-full max-w-[220px]">
                    <Input
                      label="دوره جدید"
                      name="period"
                      placeholder="YYYY-MM"
                      hint="مثال: ۱۴۰۵-۰۳"
                      value={periodInput}
                      error={periodFieldError}
                      onChange={handlePeriodChange}
                    />
                  </div>
                  <Button type="submit" loading={locking} className="mt-6">
                    قفل دوره
                  </Button>
                </div>
                {lockError ? <Alert variant="danger">{lockError}</Alert> : null}
                {lockSuccess ? <Alert variant="success">{lockSuccess}</Alert> : null}
              </form>
            ) : null}

            {locksLoading ? (
              <div className="flex items-center gap-2 text-sm text-muted">
                <Spinner label="در حال بارگذاری دوره‌های قفل‌شده" className="h-4 w-4" />
                <span>در حال بارگذاری دوره‌های قفل‌شده...</span>
              </div>
            ) : locksError ? (
              <SectionError
                message={locksError}
                onRetry={() => setLocksReloadKey((key) => key + 1)}
              />
            ) : locks.length === 0 ? (
              <EmptyState
                title="دوره‌ای قفل نشده است"
                description="هنوز هیچ دوره مالی قفل نشده است."
              />
            ) : (
              <Table>
                <TableHead>
                  <TableRow>
                    <TableHeaderCell>دوره</TableHeaderCell>
                    <TableHeaderCell>زمان قفل</TableHeaderCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {locks.map((lock) => (
                    <TableRow key={lock.period}>
                      <TableCell className="font-mono">{toPersianDigits(lock.period)}</TableCell>
                      <TableCell className="tabular-nums">
                        {formatDateTime(lock.locked_at)}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
