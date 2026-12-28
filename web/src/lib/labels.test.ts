import { describe, expect, it } from 'vitest'
import {
  ACCOUNT_TYPE_LABELS,
  ROLE_LABELS,
  accountTypeLabel,
  roleLabel,
} from '@/lib/labels'

describe('labels', () => {
  it('maps roles to Persian labels', () => {
    expect(ROLE_LABELS).toEqual({
      admin: 'مدیر',
      accountant: 'حسابدار',
      viewer: 'بیننده',
    })
    expect(roleLabel('admin')).toBe('مدیر')
    expect(roleLabel('accountant')).toBe('حسابدار')
    expect(roleLabel('viewer')).toBe('بیننده')
  })

  it('maps account types to Persian labels', () => {
    expect(ACCOUNT_TYPE_LABELS).toEqual({
      asset: 'دارایی',
      liability: 'بدهی',
      equity: 'سرمایه',
      income: 'درآمد',
      expense: 'هزینه',
    })
    expect(accountTypeLabel('asset')).toBe('دارایی')
    expect(accountTypeLabel('liability')).toBe('بدهی')
    expect(accountTypeLabel('equity')).toBe('سرمایه')
    expect(accountTypeLabel('income')).toBe('درآمد')
    expect(accountTypeLabel('expense')).toBe('هزینه')
  })

  it('falls back to the raw value for unknown keys', () => {
    expect(roleLabel('guest')).toBe('guest')
    expect(accountTypeLabel('other')).toBe('other')
  })
})
