import type { Role } from '@/api/auth'

export type AccountType = 'asset' | 'liability' | 'equity' | 'income' | 'expense'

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

export function roleLabel(role: Role | string): string {
  return ROLE_LABELS[role as Role] ?? role
}

export function accountTypeLabel(type: AccountType | string): string {
  return ACCOUNT_TYPE_LABELS[type as AccountType] ?? type
}
