import { useEffect, useMemo, useState, type ChangeEvent, type FormEvent } from 'react'
import { useAuth } from '@/auth/AuthContext'
import {
  createAccount,
  deactivateAccount,
  listAccounts,
  type Account,
  type AccountType,
} from '@/api/accounts'
import { ApiError } from '@/lib/api'
import { toPersianDigits } from '@/lib/format'
import { normalizeDigits } from '@/lib/jalali'
import { accountTypeLabel } from '@/lib/labels'
import Alert from '@/components/ui/Alert'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'
import { Card, CardContent } from '@/components/ui/Card'
import ConfirmDialog from '@/components/ui/ConfirmDialog'
import EmptyState from '@/components/ui/EmptyState'
import Input from '@/components/ui/Input'
import Modal from '@/components/ui/Modal'
import Select from '@/components/ui/Select'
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
const CODE_MAX_LENGTH = 32
const NAME_MAX_LENGTH = 128
const ACCOUNT_TYPES: AccountType[] = ['asset', 'liability', 'equity', 'income', 'expense']

interface CreateFieldErrors {
  code?: string
  name?: string
  type?: string
}

function describeError(error: unknown, fallback: string): string {
  if (error instanceof ApiError) {
    return error.message || fallback
  }
  return fallback
}

function validateCreateForm(code: string, name: string, type: AccountType | ''): CreateFieldErrors {
  const errors: CreateFieldErrors = {}
  if (!code) {
    errors.code = 'کد حساب الزامی است.'
  } else if (code.length > CODE_MAX_LENGTH) {
    errors.code = `کد حساب نباید بیشتر از ${toPersianDigits(CODE_MAX_LENGTH)} کاراکتر باشد.`
  }
  if (!name) {
    errors.name = 'نام حساب الزامی است.'
  } else if (name.length > NAME_MAX_LENGTH) {
    errors.name = `نام حساب نباید بیشتر از ${toPersianDigits(NAME_MAX_LENGTH)} کاراکتر باشد.`
  }
  if (!type) {
    errors.type = 'نوع حساب الزامی است.'
  }
  return errors
}

export default function AccountsPage() {
  const { canManageAccounting } = useAuth()

  const [items, setItems] = useState<Account[]>([])
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<string | null>(null)
  const [offset, setOffset] = useState(0)
  const [includeInactive, setIncludeInactive] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)
  const [search, setSearch] = useState('')

  const [successMessage, setSuccessMessage] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)

  const [createOpen, setCreateOpen] = useState(false)
  const [newCode, setNewCode] = useState('')
  const [newName, setNewName] = useState('')
  const [newType, setNewType] = useState<AccountType | ''>('')
  const [createFieldErrors, setCreateFieldErrors] = useState<CreateFieldErrors>({})
  const [createError, setCreateError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)

  const [pendingDeactivate, setPendingDeactivate] = useState<Account | null>(null)
  const [deactivating, setDeactivating] = useState(false)

  useEffect(() => {
    let cancelled = false

    async function load() {
      setLoading(true)
      setLoadError(null)
      try {
        const response = await listAccounts({ limit: PAGE_SIZE, offset, includeInactive })
        if (!cancelled) {
          setItems(response.items)
        }
      } catch (error) {
        if (!cancelled) {
          setItems([])
          setLoadError(describeError(error, 'خطا در دریافت فهرست حساب‌ها.'))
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
  }, [offset, includeInactive, reloadKey])

  const filteredItems = useMemo(() => {
    const query = normalizeDigits(search.trim()).toLowerCase()
    if (!query) {
      return items
    }
    return items.filter((account) => {
      const code = normalizeDigits(account.code).toLowerCase()
      return code.includes(query) || account.name.toLowerCase().includes(query)
    })
  }, [items, search])

  const pageNumber = Math.floor(offset / PAGE_SIZE) + 1
  const hasNextPage = items.length === PAGE_SIZE

  function openCreateModal() {
    setNewCode('')
    setNewName('')
    setNewType('')
    setCreateFieldErrors({})
    setCreateError(null)
    setSuccessMessage(null)
    setActionError(null)
    setCreateOpen(true)
  }

  function closeCreateModal() {
    if (creating) {
      return
    }
    setCreateOpen(false)
    setCreateFieldErrors({})
    setCreateError(null)
  }

  function handleNewCodeChange(event: ChangeEvent<HTMLInputElement>) {
    setNewCode(event.target.value)
    if (createFieldErrors.code) {
      setCreateFieldErrors((previous) => ({ ...previous, code: undefined }))
    }
    if (createError) {
      setCreateError(null)
    }
  }

  function handleNewNameChange(event: ChangeEvent<HTMLInputElement>) {
    setNewName(event.target.value)
    if (createFieldErrors.name) {
      setCreateFieldErrors((previous) => ({ ...previous, name: undefined }))
    }
    if (createError) {
      setCreateError(null)
    }
  }

  function handleNewTypeChange(event: ChangeEvent<HTMLSelectElement>) {
    setNewType(event.target.value as AccountType | '')
    if (createFieldErrors.type) {
      setCreateFieldErrors((previous) => ({ ...previous, type: undefined }))
    }
    if (createError) {
      setCreateError(null)
    }
  }

  async function handleCreateSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (creating) {
      return
    }

    const code = newCode.trim()
    const name = newName.trim()
    const errors = validateCreateForm(code, name, newType)
    setCreateFieldErrors(errors)
    setCreateError(null)
    if (errors.code || errors.name || errors.type) {
      return
    }

    setCreating(true)
    try {
      const created = await createAccount({ code, name, type: newType as AccountType })
      setCreating(false)
      setCreateOpen(false)
      setNewCode('')
      setNewName('')
      setNewType('')
      setCreateFieldErrors({})
      setCreateError(null)
      setActionError(null)
      setSuccessMessage(`حساب «${created.name}» با موفقیت ساخته شد.`)
      setSearch('')
      setOffset(0)
      setReloadKey((key) => key + 1)
    } catch (error) {
      if (error instanceof ApiError && error.status === 400 && error.fields) {
        const serverFieldErrors: CreateFieldErrors = {}
        if (error.fields.code) {
          serverFieldErrors.code = error.fields.code
        }
        if (error.fields.name) {
          serverFieldErrors.name = error.fields.name
        }
        if (error.fields.type) {
          serverFieldErrors.type = error.fields.type
        }
        if (serverFieldErrors.code || serverFieldErrors.name || serverFieldErrors.type) {
          setCreateFieldErrors(serverFieldErrors)
        }
      }
      if (error instanceof ApiError) {
        setCreateError(
          error.message ||
            (error.status === 409 ? 'حسابی با این کد از قبل وجود دارد.' : 'ساخت حساب ناموفق بود.'),
        )
      } else {
        setCreateError('ساخت حساب ناموفق بود.')
      }
      setCreating(false)
    }
  }

  function handleAskDeactivate(account: Account) {
    setSuccessMessage(null)
    setActionError(null)
    setPendingDeactivate(account)
  }

  function handleCancelDeactivate() {
    if (deactivating) {
      return
    }
    setPendingDeactivate(null)
  }

  async function handleConfirmDeactivate() {
    if (!pendingDeactivate || deactivating) {
      return
    }
    const account = pendingDeactivate
    setDeactivating(true)
    try {
      await deactivateAccount(account.id)
      setPendingDeactivate(null)
      setDeactivating(false)
      setActionError(null)
      setSuccessMessage(`حساب «${account.name}» غیرفعال شد.`)
      setReloadKey((key) => key + 1)
    } catch (error) {
      setPendingDeactivate(null)
      setDeactivating(false)
      setActionError(describeError(error, 'غیرفعال‌سازی حساب ناموفق بود.'))
    }
  }

  function handleIncludeInactiveChange(event: ChangeEvent<HTMLInputElement>) {
    setIncludeInactive(event.target.checked)
    setOffset(0)
  }

  function handleRetry() {
    setReloadKey((key) => key + 1)
  }

  return (
    <div className="flex flex-col gap-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-text">حساب‌ها</h1>
          <p className="mt-1 text-sm text-muted">فهرست و مدیریت حساب‌های حسابداری</p>
        </div>
        {canManageAccounting ? <Button onClick={openCreateModal}>حساب جدید</Button> : null}
      </header>

      {successMessage ? <Alert variant="success">{successMessage}</Alert> : null}
      {actionError ? <Alert variant="danger">{actionError}</Alert> : null}

      <Card>
        <CardContent className="flex flex-col gap-4">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="w-full max-w-xs">
              <Input
                label="جست‌وجو"
                type="search"
                placeholder="کد یا نام حساب"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
            </div>
            <label className="inline-flex items-center gap-2 pb-2 text-sm text-text">
              <input
                type="checkbox"
                checked={includeInactive}
                onChange={handleIncludeInactiveChange}
                className="h-4 w-4 rounded border-border accent-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              />
              نمایش غیرفعال‌ها
            </label>
          </div>

          {loading ? (
            <div className="flex items-center justify-center gap-2 p-6 text-sm text-muted">
              <Spinner label="در حال بارگذاری حساب‌ها" />
              <span>در حال بارگذاری حساب‌ها...</span>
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
              title="حسابی یافت نشد"
              description={
                includeInactive
                  ? 'هنوز حسابی ثبت نشده است.'
                  : 'هنوز حساب فعالی ثبت نشده است. برای دیدن حساب‌های غیرفعال، «نمایش غیرفعال‌ها» را فعال کنید.'
              }
            />
          ) : filteredItems.length === 0 ? (
            <EmptyState title="نتیجه‌ای یافت نشد" description="حسابی با این جست‌وجو پیدا نشد." />
          ) : (
            <Table>
              <TableHead>
                <TableRow>
                  <TableHeaderCell>کد</TableHeaderCell>
                  <TableHeaderCell>نام</TableHeaderCell>
                  <TableHeaderCell>نوع</TableHeaderCell>
                  <TableHeaderCell>وضعیت</TableHeaderCell>
                  {canManageAccounting ? <TableHeaderCell>عملیات</TableHeaderCell> : null}
                </TableRow>
              </TableHead>
              <TableBody>
                {filteredItems.map((account) => (
                  <TableRow key={account.id}>
                    <TableCell className="font-mono">{toPersianDigits(account.code)}</TableCell>
                    <TableCell>{account.name}</TableCell>
                    <TableCell>{accountTypeLabel(account.type)}</TableCell>
                    <TableCell>
                      <Badge variant={account.is_active ? 'success' : 'neutral'}>
                        {account.is_active ? 'فعال' : 'غیرفعال'}
                      </Badge>
                    </TableCell>
                    {canManageAccounting ? (
                      <TableCell>
                        <Button
                          variant="danger"
                          size="sm"
                          disabled={!account.is_active}
                          onClick={() => handleAskDeactivate(account)}
                        >
                          غیرفعال‌سازی
                        </Button>
                      </TableCell>
                    ) : null}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}

          {!loading && !loadError && (items.length > 0 || offset > 0) ? (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3">
              <span className="text-xs text-muted">صفحه {toPersianDigits(pageNumber)}</span>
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

      <Modal
        open={canManageAccounting && createOpen}
        onClose={closeCreateModal}
        title="حساب جدید"
        footer={
          <>
            <Button variant="secondary" onClick={closeCreateModal} disabled={creating}>
              انصراف
            </Button>
            <Button type="submit" form="create-account-form" loading={creating}>
              ایجاد حساب
            </Button>
          </>
        }
      >
        <form id="create-account-form" noValidate onSubmit={handleCreateSubmit} className="flex flex-col gap-4">
          {createError ? <Alert variant="danger">{createError}</Alert> : null}
          <Input
            label="کد حساب"
            name="code"
            value={newCode}
            onChange={handleNewCodeChange}
            error={createFieldErrors.code}
            hint="حداکثر ۳۲ کاراکتر"
            disabled={creating}
            required
          />
          <Input
            label="نام حساب"
            name="name"
            value={newName}
            onChange={handleNewNameChange}
            error={createFieldErrors.name}
            hint="حداکثر ۱۲۸ کاراکتر"
            disabled={creating}
            required
          />
          <Select
            label="نوع حساب"
            name="type"
            value={newType}
            onChange={handleNewTypeChange}
            error={createFieldErrors.type}
            disabled={creating}
            required
          >
            <option value="">انتخاب کنید</option>
            {ACCOUNT_TYPES.map((type) => (
              <option key={type} value={type}>
                {accountTypeLabel(type)}
              </option>
            ))}
          </Select>
        </form>
      </Modal>

      <ConfirmDialog
        open={canManageAccounting && pendingDeactivate !== null}
        title="غیرفعال‌سازی حساب"
        description={
          pendingDeactivate ? (
            <>
              آیا از غیرفعال‌سازی حساب «{toPersianDigits(pendingDeactivate.code)} - {pendingDeactivate.name}»
              مطمئن هستید؟ این حساب از فهرست حساب‌های فعال حذف می‌شود.
            </>
          ) : null
        }
        confirmLabel="تأیید غیرفعال‌سازی"
        cancelLabel="انصراف"
        variant="danger"
        loading={deactivating}
        onConfirm={() => {
          void handleConfirmDeactivate()
        }}
        onCancel={handleCancelDeactivate}
      />
    </div>
  )
}
