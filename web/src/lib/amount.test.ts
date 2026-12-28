import { describe, expect, it } from 'vitest'
import { parseAmountMinor } from '@/lib/amount'

describe('parseAmountMinor', () => {
  it('parses Latin digits and thousands separators', () => {
    expect(parseAmountMinor('1500')).toBe(1500)
    expect(parseAmountMinor('1,500,000')).toBe(1500000)
    expect(parseAmountMinor('  001,000  ')).toBe(1000)
  })

  it('parses Persian and Arabic-Indic digits with separators', () => {
    expect(parseAmountMinor('۱۵۰۰')).toBe(1500)
    expect(parseAmountMinor('۱٬۵۰۰٬۰۰۰')).toBe(1500000)
    expect(parseAmountMinor('١٢٣')).toBe(123)
    expect(parseAmountMinor('1٬500,000')).toBe(1500000)
    expect(parseAmountMinor('1،500')).toBe(1500)
  })

  it('rejects empty, zero, negative and non-numeric input', () => {
    expect(parseAmountMinor('')).toBeNull()
    expect(parseAmountMinor('   ')).toBeNull()
    expect(parseAmountMinor('0')).toBeNull()
    expect(parseAmountMinor('۰۰۰')).toBeNull()
    expect(parseAmountMinor('-1500')).toBeNull()
    expect(parseAmountMinor('+1500')).toBeNull()
    expect(parseAmountMinor('abc')).toBeNull()
    expect(parseAmountMinor('12a')).toBeNull()
    expect(parseAmountMinor(',100')).toBeNull()
    expect(parseAmountMinor('100,')).toBeNull()
    expect(parseAmountMinor('1,,000')).toBeNull()
  })

  it('rejects decimal values in Latin and Persian notation', () => {
    expect(parseAmountMinor('12.5')).toBeNull()
    expect(parseAmountMinor('1,500.75')).toBeNull()
    expect(parseAmountMinor('۱۲.۵')).toBeNull()
    expect(parseAmountMinor('۱۲٫۵')).toBeNull()
  })

  it('rejects unsafe integers', () => {
    expect(parseAmountMinor('9007199254740992')).toBeNull()
  })
})
