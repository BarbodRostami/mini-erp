import { useEffect, useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { getAccount, type Account } from '@/api/accounts'
import {
  getAccountLedger,
  type AccountLedgerParams,
  type AccountLedgerResponse,
} from '@/api/reports'
import { ApiError } from '@/lib/api'
import { formatAmount, formatDate, toPersianDigits } from '@/lib/format'
import { accountTypeLabel, journalSideLabel } from '@/lib/labels'
import JalaliDateInput from '@/components/common/JalaliDateInput'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/Card'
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

function describeError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message || fallback
  }
  return fallback
}

function AccountLedgerContent({ id }: { id: string }) {
  const [account, setAccount] = useState<Account | null>(null)
  const [accountLoading, setAccountLoading] = useState(true)
  const [accountError, setAccountError] = useState<string | null>(null)
  const [accountReloadKey, setAccountReloadKey] = useState(0)

  const [ledger, setLedger] = useState<AccountLedgerResponse | null>(null)
  const [ledgerLoading, setLedgerLoading] = useState(true)
  const [ledgerError, setLedgerError] = useState<string | null>(null)
  const [ledgerReloadKey, setLedgerReloadKey] = useState(0)

  const [fromDate, setFromDate] = useState('')
  const [toDate, setToDate] = useState('')
  const [appliedFromDate, setAppliedFromDate] = useState('')
  const [appliedToDate, setAppliedToDate] = useState('')
  const [filterError, setFilterError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false

    async function loadAccount() {
      setAccountLoading(true)
      setAccountError(null)
      try {
        const response = await getAccount(id)
        if (!cancelled) {
          setAccount(response)
        }
      } catch (error) {
        if (!cancelled) {
          setAccount(null)
          setAccountError(describeError(error, 'خطا در دریافت حساب.'))
        }
      } finally {
        if (!cancelled) {
          setAccountLoading(false)
        }
      }
    }

    void loadAccount()
    return () => {
      cancelled = true
    }
  }, [id, accountReloadKey])

  useEffect(() => {
    let cancelled = false

    async function loadLedger() {
      setLedgerLoading(true)
      setLedgerError(null)
      try {
        const params: AccountLedgerParams = {}
        if (appliedFromDate) {
          params.fromDate = appliedFromDate
        }
        if (appliedToDate) {
          params.toDate = appliedToDate
        }
        const response = await getAccountLedger(id, params)
        if (!cancelled) {
          setLedger(response)
        }
      } catch (error) {
        if (!cancelled) {
          setLedger(null)
          setLedgerError(describeError(error, 'خطا در دریافت دفتر کل حساب.'))
        }
      } finally {
        if (!cancelled) {
          setLedgerLoading(false)
        }
      }
    }

    void loadLedger()
    return () => {
      cancelled = true
    }
  }, [id, appliedFromDate, appliedToDate, ledgerReloadKey])

  const hasActiveFilter = appliedFromDate !== '' || appliedToDate !== ''

  function handleApplyFilters(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (fromDate && toDate && fromDate > toDate) {
      setFilterError('تاریخ شروع نباید بعد از تاریخ پایان باشد.')
      return
    }
    setFilterError(null)
    setAppliedFromDate(fromDate)
    setAppliedToDate(toDate)
    setLedgerReloadKey((key) => key + 1)
  }

  function handleResetFilters() {
    setFromDate('')
    setToDate('')
    setAppliedFromDate('')
    setAppliedToDate('')
    setFilterError(null)
    setLedgerReloadKey((key) => key + 1)
  }

  function handleLedgerRetry() {
    setLedgerReloadKey((key) => key + 1)
  }

  function handleAccountRetry() {
    setAccountReloadKey((key) => key + 1)
    setLedgerReloadKey((key) => key + 1)
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-text">دفتر کل حساب</h1>
          <p className="mt-1 text-sm text-muted">مشاهده گردش حساب و مانده‌ها</p>
        </div>
        <Link
          to="/reports/trial-balance"
          className="text-sm font-medium text-primary underline-offset-2 hover:underline"
        >
          بازگشت به تراز آزمایشی
        </Link>
      </header>

      {accountLoading ? (
        <div className="flex items-center justify-center gap-2 p-6 text-sm text-muted">
          <Spinner label="در حال بارگذاری حساب" />
          <span>در حال بارگذاری حساب...</span>
        </div>
      ) : accountError ? (
        <Alert variant="danger">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>{accountError}</span>
            <Button variant="secondary" size="sm" onClick={handleAccountRetry}>
              تلاش دوباره
            </Button>
          </div>
        </Alert>
      ) : account ? (
        <>
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
              <CardTitle>اطلاعات حساب</CardTitle>
              <Badge variant="info">{accountTypeLabel(account.type)}</Badge>
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                <div>
                  <dt className="text-xs text-muted">کد حساب</dt>
                  <dd className="mt-1 text-sm font-medium font-mono text-text">
                    {toPersianDigits(account.code)}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">نام حساب</dt>
                  <dd className="mt-1 text-sm font-medium text-text">{account.name}</dd>
                </div>
                <div>
                  <dt className="text-xs text-muted">وضعیت</dt>
                  <dd className="mt-1">
                    <Badge variant={account.is_active ? 'success' : 'neutral'}>
                      {account.is_active ? 'فعال' : 'غیرفعال'}
                    </Badge>
                  </dd>
                </div>
              </dl>
            </CardContent>
          </Card>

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

              {ledgerLoading ? (
                <div className="flex items-center justify-center gap-2 p-6 text-sm text-muted">
                  <Spinner label="در حال بارگذاری دفتر کل" />
                  <span>در حال بارگذاری دفتر کل...</span>
                </div>
              ) : ledgerError ? (
                <Alert variant="danger">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span>{ledgerError}</span>
                    <Button variant="secondary" size="sm" onClick={handleLedgerRetry}>
                      تلاش دوباره
                    </Button>
                  </div>
                </Alert>
              ) : ledger ? (
                <>
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-surface-muted px-3 py-2">
                    <span className="text-sm text-muted">مانده ابتدایی</span>
                    <span className="text-sm font-semibold tabular-nums text-text">
                      {formatAmount(ledger.opening_balance_minor, ledger.currency)}
                    </span>
                  </div>

                  {ledger.entries.length === 0 ? (
                    <EmptyState
                      title="سندی یافت نشد"
                      description={
                        hasActiveFilter
                          ? 'در بازه تاریخ انتخاب‌شده گردشی ثبت نشده است.'
                          : 'برای این حساب هنوز گردشی ثبت نشده است.'
                      }
                    />
                  ) : (
                    <Table>
                      <TableHead>
                        <TableRow>
                          <TableHeaderCell>تاریخ</TableHeaderCell>
                          <TableHeaderCell>شماره سند</TableHeaderCell>
                          <TableHeaderCell>شرح سند</TableHeaderCell>
                          <TableHeaderCell>شرح سطر</TableHeaderCell>
                          <TableHeaderCell>بدهکار/بستانکار</TableHeaderCell>
                          <TableHeaderCell>مبلغ</TableHeaderCell>
                          <TableHeaderCell>مانده جاری</TableHeaderCell>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {ledger.entries.map((entry, index) => (
                          <TableRow key={`${entry.journal_id}-${index}`}>
                            <TableCell className="tabular-nums">
                              {formatDate(entry.posting_date)}
                            </TableCell>
                            <TableCell>
                              <Link
                                to={`/journals/${entry.journal_id}`}
                                className="font-medium tabular-nums text-primary underline-offset-2 hover:underline"
                              >
                                {toPersianDigits(entry.journal_number)}
                              </Link>
                            </TableCell>
                            <TableCell>{entry.journal_description || '—'}</TableCell>
                            <TableCell>{entry.line_description || '—'}</TableCell>
                            <TableCell>
                              <Badge variant={entry.side === 'debit' ? 'info' : 'neutral'}>
                                {journalSideLabel(entry.side)}
                              </Badge>
                            </TableCell>
                            <TableCell className="tabular-nums">
                              {formatAmount(entry.amount_minor, ledger.currency)}
                            </TableCell>
                            <TableCell className="tabular-nums">
                              {formatAmount(entry.running_balance_minor, ledger.currency)}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  )}

                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-md bg-surface-muted px-3 py-2">
                    <span className="text-sm text-muted">مانده پایانی</span>
                    <span className="text-sm font-semibold tabular-nums text-text">
                      {formatAmount(ledger.closing_balance_minor, ledger.currency)}
                    </span>
                  </div>
                </>
              ) : null}
            </CardContent>
          </Card>
        </>
      ) : null}
    </div>
  )
}

export default function AccountLedgerPage() {
  const { id = '' } = useParams<{ id: string }>()
  return <AccountLedgerContent key={id} id={id} />
}
