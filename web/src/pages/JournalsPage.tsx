import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { useAuth } from '@/auth/AuthContext'
import { listJournals, type Journal, type ListJournalsParams } from '@/api/journals'
import { ApiError } from '@/lib/api'
import { currencyLabel, formatAmount, formatDate, toPersianDigits } from '@/lib/format'
import JalaliDateInput from '@/components/common/JalaliDateInput'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent } from '@/components/ui/Card'
import EmptyState from '@/components/ui/EmptyState'
import Spinner from '@/components/ui/Spinner'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeaderCell,
  TableRow,
} from '@/components/ui/Table'

const PAGE_SIZE = 10

function describeError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message || fallback
  }
  return fallback
}

export default function JournalsPage() {
  const { canManageAccounting } = useAuth()

  const [items, setItems] = useState<Journal[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [offset, setOffset] = useState(0)
  const [reloadKey, setReloadKey] = useState(0)

  const [fromDate, setFromDate] = useState('')
  const [toDate, setToDate] = useState('')
  const [appliedFromDate, setAppliedFromDate] = useState('')
  const [appliedToDate, setAppliedToDate] = useState('')
  const [filterError, setFilterError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false

    async function load() {
      setLoading(true)
      setLoadError(null)
      try {
        const params: ListJournalsParams = { limit: PAGE_SIZE, offset }
        if (appliedFromDate) {
          params.fromDate = appliedFromDate
        }
        if (appliedToDate) {
          params.toDate = appliedToDate
        }
        const response = await listJournals(params)
        if (!cancelled) {
          setItems(response.items)
        }
      } catch (error) {
        if (!cancelled) {
          setItems([])
          setLoadError(describeError(error, 'خطا در دریافت فهرست اسناد.'))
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
  }, [offset, appliedFromDate, appliedToDate, reloadKey])

  const hasActiveFilter = appliedFromDate !== '' || appliedToDate !== ''
  const pageNumber = Math.floor(offset / PAGE_SIZE) + 1
  const hasNextPage = items.length === PAGE_SIZE

  function handleApplyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (fromDate && toDate && fromDate > toDate) {
      setFilterError('تاریخ شروع نباید بعد از تاریخ پایان باشد.')
      return
    }
    setFilterError(null)
    setAppliedFromDate(fromDate)
    setAppliedToDate(toDate)
    setOffset(0)
    setReloadKey((key) => key + 1)
  }

  function handleResetFilters() {
    setFromDate('')
    setToDate('')
    setAppliedFromDate('')
    setAppliedToDate('')
    setFilterError(null)
    setOffset(0)
    setReloadKey((key) => key + 1)
  }

  function handleRetry() {
    setReloadKey((key) => key + 1)
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-text">اسناد حسابداری</h1>
          <p className="mt-1 text-sm text-muted">فهرست اسناد ثبت‌شده در دفتر کل</p>
        </div>
        {canManageAccounting ? (
          <Link
            to="/journals/new"
            className="inline-flex items-center justify-center gap-2 rounded-md btn-glow bg-primary px-4 py-2 text-sm font-medium text-primary-contrast transition-colors hover:bg-primary-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background"
          >
            ثبت سند جدید
          </Link>
        ) : null}
      </header>

      <Card>
        <CardContent className="flex flex-col gap-4">
          <form
            noValidate
            onSubmit={handleApplyFilters}
            className="flex flex-wrap items-end gap-3"
          >
            <div className="w-full max-w-[180px]">
              <JalaliDateInput
                label="از تاریخ"
                name="from_date"
                value={fromDate}
                onChange={(value) => {
                  setFromDate(value)
                  if (filterError) {
                    setFilterError(null)
                  }
                }}
              />
            </div>
            <div className="w-full max-w-[180px]">
              <JalaliDateInput
                label="تا تاریخ"
                name="to_date"
                value={toDate}
                onChange={(value) => {
                  setToDate(value)
                  if (filterError) {
                    setFilterError(null)
                  }
                }}
              />
            </div>
            <div className="flex flex-wrap items-center gap-2 pb-1">
              <Button type="submit" variant="secondary">
                اعمال فیلتر
              </Button>
              {fromDate || toDate || hasActiveFilter ? (
                <Button type="button" variant="ghost" onClick={handleResetFilters}>
                  حذف فیلتر
                </Button>
              ) : null}
            </div>
          </form>

          {filterError ? <Alert variant="danger">{filterError}</Alert> : null}

          {loading ? (
            <div className="flex items-center justify-center gap-2 p-6 text-sm text-muted">
              <Spinner label="در حال بارگذاری اسناد" />
              <span>در حال بارگذاری اسناد...</span>
            </div>
          ) : loadError ? (
            <Alert variant="danger">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span>{loadError}</span>
                <Button variant="secondary" size="sm" onClick={handleRetry}>
                  تلاش دوباره
                </Button>
              </div>
            </Alert>
          ) : items.length === 0 ? (
            <EmptyState
              title="سندی یافت نشد"
              description={
                hasActiveFilter
                  ? 'در بازه تاریخ انتخاب‌شده سندی ثبت نشده است.'
                  : 'هنوز سندی ثبت نشده است.'
              }
            />
          ) : (
            <Table>
              <TableHead>
                <TableRow>
                  <TableHeaderCell>شماره</TableHeaderCell>
                  <TableHeaderCell>تاریخ</TableHeaderCell>
                  <TableHeaderCell>شرح</TableHeaderCell>
                  <TableHeaderCell>ارز</TableHeaderCell>
                  <TableHeaderCell>جمع بدهکار</TableHeaderCell>
                  <TableHeaderCell>جمع بستانکار</TableHeaderCell>
                  <TableHeaderCell>وضعیت</TableHeaderCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {items.map((journal) => (
                  <TableRow key={journal.id}>
                    <TableCell>
                      <Link
                        to={`/journals/${journal.id}`}
                        className="font-medium tabular-nums text-link underline-offset-2 hover:underline"
                      >
                        {toPersianDigits(journal.number)}
                      </Link>
                    </TableCell>
                    <TableCell className="tabular-nums">{formatDate(journal.posting_date)}</TableCell>
                    <TableCell>{journal.description || '—'}</TableCell>
                    <TableCell>{currencyLabel(journal.currency) || '—'}</TableCell>
                    <TableCell className="tabular-nums">
                      {formatAmount(journal.total_debit_minor, journal.currency)}
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatAmount(journal.total_credit_minor, journal.currency)}
                    </TableCell>
                    <TableCell>
                      {journal.reversal_of_id ? (
                        <div className="flex flex-col items-start gap-1">
                          <Badge variant="warning">برگشتی</Badge>
                          <Link
                            to={`/journals/${journal.reversal_of_id}`}
                            className="text-xs font-medium text-link underline-offset-2 hover:underline"
                          >
                            سند اصلی
                          </Link>
                        </div>
                      ) : (
                        <Badge variant="success">ثبت‌شده</Badge>
                      )}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}

          {!loading && !loadError && (items.length > 0 || offset > 0) ? (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3">
              <span className="text-xs text-muted">
                صفحه {toPersianDigits(pageNumber)}
              </span>
              <div className="flex items-center gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={offset === 0}
                  onClick={() => setOffset((current) => Math.max(0, current - PAGE_SIZE))}
                >
                  صفحه قبل
                </Button>
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!hasNextPage}
                  onClick={() => setOffset((current) => current + PAGE_SIZE)}
                >
                  صفحه بعد
                </Button>
              </div>
            </div>
          ) : null}
        </CardContent>
      </Card>
    </div>
  )
}
