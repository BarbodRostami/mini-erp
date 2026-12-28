import type { AccountType } from '@/api/accounts'
import type { Role } from '@/api/auth'
import type { JournalSide } from '@/api/journals'

export type { AccountType }

export const ROLE_LABELS: Record<Role, string> = {
  admin: 'مدیر',
  accountant: 'حسابدار',
  viewer: 'بیننده',
}

export const ACCOUNT_TYPE_LABELS: Record<AccountType, string> = {
  asset: 'دارایی',
  liability: 'بدهی',
  equity: 'سرمایه',
  income: 'درآمد',
  expense: 'هزینه',
}

export const JOURNAL_SIDE_LABELS: Record<JournalSide, string> = {
  debit: 'بدهکار',
  credit: 'بستانکار',
}

export function roleLabel(role: Role | string): string {
  return ROLE_LABELS[role as Role] ?? role
}

export function accountTypeLabel(type: AccountType | string): string {
  return ACCOUNT_TYPE_LABELS[type as AccountType] ?? type
}

export function journalSideLabel(side: JournalSide | string): string {
  return JOURNAL_SIDE_LABELS[side as JournalSide] ?? side
}
