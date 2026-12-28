import { describe, expect, it } from 'vitest'
import {
  currencyLabel,
  formatAmount,
  formatDate,
  formatDateTime,
  formatNumber,
  toPersianDigits,
} from '@/lib/format'

describe('format', () => {
  it('converts Latin digits to Persian digits', () => {
    expect(toPersianDigits('0123456789')).toBe('۰۱۲۳۴۵۶۷۸۹')
    expect(toPersianDigits(1403)).toBe('۱۴۰۳')
    expect(toPersianDigits('1403-01')).toBe('۱۴۰۳-۰۱')
  })

  it('formats numbers with thousands separators and Persian digits', () => {
    expect(formatNumber(0)).toBe('۰')
    expect(formatNumber(999)).toBe('۹۹۹')
    expect(formatNumber(1000)).toBe('۱٬۰۰۰')
    expect(formatNumber(1234567)).toBe('۱٬۲۳۴٬۵۶۷')
    expect(formatNumber(-1234567)).toBe('-۱٬۲۳۴٬۵۶۷')
    expect(formatNumber(-0)).toBe('۰')
    expect(formatNumber(Number.NaN)).toBe('')
    expect(formatNumber(Number.POSITIVE_INFINITY)).toBe('')
  })

  it('maps currency codes to Persian labels with a raw-code fallback', () => {
    expect(currencyLabel('IRR')).toBe('ریال')
    expect(currencyLabel('irr')).toBe('ریال')
    expect(currencyLabel('USD')).toBe('USD')
    expect(currencyLabel('')).toBe('')
  })

  it('formats amounts in raw API minor units with currency labels', () => {
    expect(formatAmount(1500000, 'IRR')).toBe('۱٬۵۰۰٬۰۰۰ ریال')
    expect(formatAmount(-25000, 'irr')).toBe('-۲۵٬۰۰۰ ریال')
    expect(formatAmount(1200, 'USD')).toBe('۱٬۲۰۰ USD')
    expect(formatAmount(0, '')).toBe('۰')
  })

  it('formats ISO dates in Jalali with Persian digits', () => {
    expect(formatDate('2024-03-20')).toBe('۱۴۰۳/۰۱/۰۱')
    expect(formatDate('۲۰۲۴-۰۳-۲۰')).toBe('۱۴۰۳/۰۱/۰۱')
    expect(formatDate('invalid')).toBe('invalid')
  })

  it('formats ISO timestamps in Jalali with Persian digits', () => {
    expect(formatDateTime('2024-03-20T08:05:00Z')).toBe('۱۴۰۳/۰۱/۰۱ ۰۸:۰۵')
    expect(formatDateTime('2024-03-20T23:30:00+03:30')).toBe('۱۴۰۳/۰۱/۰۱ ۲۳:۳۰')
    expect(formatDateTime('2024-03-20T08:05:00.123Z')).toBe('۱۴۰۳/۰۱/۰۱ ۰۸:۰۵')
    expect(formatDateTime('2024-02-30T08:05:00Z')).toBe('2024-02-30T08:05:00Z')
    expect(formatDateTime('invalid')).toBe('invalid')
    expect(formatDateTime('2024-03-20T25:00:00Z')).toBe('2024-03-20T25:00:00Z')
  })
})
