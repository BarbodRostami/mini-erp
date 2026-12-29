import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { getTrialBalance, type TrialBalanceResponse } from '@/api/reports'
import { ApiError } from '@/lib/api'
import { formatAmount, toPersianDigits } from '@/lib/format'
import { normalizeDigits } from '@/lib/jalali'
import { accountTypeLabel } from '@/lib/labels'
import JalaliDateInput from '@/components/common/JalaliDateInput'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent } from '@/components/ui/Card'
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

function describeError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message || fallback
  }
  return fallback
}

export default function TrialBalancePage() {
  const [report, setReport] = useState<TrialBalanceResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [asOfDate, setAsOfDate] = useState('')
  const [reloadKey, setReloadKey] = useState(0)
  const [search, setSearch] = useState('')

  useEffect(() => {
    let cancelled = false

    async function load() {
      setLoading(true)
      setLoadError(null)
      try {
        const response = await getTrialBalance(asOfDate || undefined)
        if (!cancelled) {
          setReport(response)
        }
      } catch (error) {
        if (!cancelled) {
          setReport(null)
          setLoadError(describeError(error, 'خطا در دریافت گزارش تراز آزمایشی.'))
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
  }, [asOfDate, reloadKey])

  const filteredRows = useMemo(() => {
    if (!report) {
      return []
    }
    const query = normalizeDigits(search.trim()).toLowerCase()
    if (!query) {
      return report.rows
    }
    return report.rows.filter((row) => {
      const code = normalizeDigits(row.account_code).toLowerCase()
      const name = row.account_name.toLowerCase()
      const type = accountTypeLabel(row.account_type).toLowerCase()
      return code.includes(query) || name.includes(query) || type.includes(query)
    })
  }, [report, search])

  const isBalanced = report ? report.total_debit_minor === report.total_credit_minor : true
  const difference = report ? report.total_debit_minor - report.total_credit_minor : 0

  function handleRetry() {
    setReloadKey((key) => key + 1)
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-text">تراز آزمایشی</h1>
          <p className="mt-1 text-sm text-muted">مانده حساب‌ها تا تاریخ انتخابی</p>
        </div>
        {report ? (
          <div className="flex items-center gap-2">
            <span className="text-sm text-muted">وضعیت تراز:</span>
            <Badge variant={isBalanced ? 'success' : 'danger'}>
              {isBalanced ? 'متوازن' : 'نامتوازن'}
            </Badge>
          </div>
        ) : null}
      </header>

      <Card>
        <CardContent className="flex flex-col gap-4">
          <div className="flex flex-wrap items-end gap-3">
            <div className="w-full max-w-[200px]">
              <JalaliDateInput
                label="تا تاریخ"
                name="as_of_date"
                value={asOfDate}
                onChange={(value) => setAsOfDate(value)}
              />
            </div>
            {asOfDate ? (
              <div className="pb-1">
                <Button variant="ghost" onClick={() => setAsOfDate('')}>
                  پاک کردن
                </Button>
              </div>
            ) : null}
            <div className="ms-auto w-full max-w-xs">
              <Input
                label="جست‌وجو"
                type="search"
                placeholder="کد یا نام حساب"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
            </div>
          </div>

          {loading ? (
            <div className="flex items-center justify-center gap-2 p-6 text-sm text-muted">
              <Spinner label="در حال بارگذاری تراز آزمایشی" />
              <span>در حال بارگذاری تراز آزمایشی...</span>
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
          ) : report && report.rows.length === 0 ? (
            <EmptyState
              title="سندی یافت نشد"
              description={
                asOfDate
                  ? 'تا این تاریخ سندی ثبت نشده است.'
                  : 'هنوز سندی ثبت نشده است.'
              }
            />
          ) : report && filteredRows.length === 0 ? (
            <EmptyState
              title="نتیجه‌ای یافت نشد"
              description="حسابی با این جست‌وجو پیدا نشد."
            />
          ) : report ? (
            <Table>
              <TableHead>
                <TableRow>
                  <TableHeaderCell>کد حساب</TableHeaderCell>
                  <TableHeaderCell>نام حساب</TableHeaderCell>
                  <TableHeaderCell>نوع</TableHeaderCell>
                  <TableHeaderCell>بدهکار</TableHeaderCell>
                  <TableHeaderCell>بستانکار</TableHeaderCell>
                  <TableHeaderCell>مانده</TableHeaderCell>
                  <TableHeaderCell>عملیات</TableHeaderCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {filteredRows.map((row) => (
                  <TableRow key={row.account_id}>
                    <TableCell className="font-mono">{toPersianDigits(row.account_code)}</TableCell>
                    <TableCell>{row.account_name}</TableCell>
                    <TableCell>{accountTypeLabel(row.account_type)}</TableCell>
                    <TableCell className="tabular-nums">
                      {formatAmount(row.debit_minor, report.currency)}
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatAmount(row.credit_minor, report.currency)}
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {formatAmount(row.balance_minor, report.currency)}
                    </TableCell>
                    <TableCell>
                      <Link
                        to={`/accounts/${row.account_id}/ledger`}
                        className="font-medium text-primary underline-offset-2 hover:underline"
                      >
                        دفتر کل
                      </Link>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
              <tfoot className="border-t border-border bg-surface-muted font-semibold">
                <TableRow className="hover:bg-transparent">
                  <TableCell colSpan={3}>جمع کل</TableCell>
                  <TableCell className="tabular-nums">
                    {formatAmount(report.total_debit_minor, report.currency)}
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatAmount(report.total_credit_minor, report.currency)}
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {formatAmount(difference, report.currency)}
                  </TableCell>
                  <TableCell />
                </TableRow>
              </tfoot>
            </Table>
          ) : null}
        </CardContent>
      </Card>
    </div>
  )
}
