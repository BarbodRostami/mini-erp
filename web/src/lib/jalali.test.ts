import { describe, expect, it } from 'vitest'
import {
  formatJalaliDate,
  gregorianToJalali,
  isValidGregorianDate,
  isValidJalaliDate,
  isoToJalali,
  jalaliToGregorian,
  jalaliToIso,
  normalizeDigits,
  parseJalaliDate,
} from '@/lib/jalali'

describe('jalali', () => {
  it('converts the known Nowruz sample 2024-03-20 <-> 1403/01/01', () => {
    expect(isoToJalali('2024-03-20')).toBe('1403/01/01')
    expect(jalaliToIso('1403/01/01')).toBe('2024-03-20')
    expect(gregorianToJalali('2024-03-20')).toEqual({ jy: 1403, jm: 1, jd: 1 })
    expect(jalaliToGregorian(1403, 1, 1)).toEqual({ gy: 2024, gm: 3, gd: 20 })
    expect(jalaliToIso(1403, 1, 1)).toBe('2024-03-20')
    expect(formatJalaliDate(1403, 1, 1)).toBe('1403/01/01')
  })

  it('accepts Persian and Latin digits', () => {
    expect(isoToJalali('۲۰۲۴-۰۳-۲۰')).toBe('1403/01/01')
    expect(jalaliToIso('۱۴۰۳/۰۱/۰۱')).toBe('2024-03-20')
    expect(jalaliToIso('۱۴۰۳-۱-۱')).toBe('2024-03-20')
    expect(normalizeDigits('۱۲۳۴۵۶۷۸۹۰')).toBe('1234567890')
    expect(normalizeDigits('١٢٣٤٥٦٧٨٩٠')).toBe('1234567890')
    expect(parseJalaliDate(' 1403/1/1 ')).toEqual({ jy: 1403, jm: 1, jd: 1 })
  })

  it('round-trips every day across multiple years', () => {
    const cursor = new Date(Date.UTC(2016, 0, 1))
    const end = Date.UTC(2030, 11, 31)
    while (cursor.getTime() <= end) {
      const iso = cursor.toISOString().slice(0, 10)
      const jalali = isoToJalali(iso)
      expect(jalali).not.toBeNull()
      expect(jalaliToIso(jalali as string)).toBe(iso)
      cursor.setUTCDate(cursor.getUTCDate() + 1)
    }
  })

  it('handles Jalali leap years', () => {
    expect(isValidJalaliDate(1403, 12, 30)).toBe(true)
    expect(jalaliToIso('1403/12/30')).toBe('2025-03-20')
    expect(isValidJalaliDate(1402, 12, 30)).toBe(false)
    expect(jalaliToIso('1402/12/30')).toBeNull()
    expect(isValidJalaliDate(1403, 12, 31)).toBe(false)
  })

  it('rejects invalid dates and malformed input', () => {
    expect(jalaliToIso('1403/13/01')).toBeNull()
    expect(jalaliToIso('1403/00/10')).toBeNull()
    expect(jalaliToIso('1403/01/32')).toBeNull()
    expect(jalaliToIso('1403/07/31')).toBeNull()
    expect(jalaliToIso('03/01/01')).toBeNull()
    expect(jalaliToIso('1403/01')).toBeNull()
    expect(jalaliToIso('')).toBeNull()
    expect(jalaliToIso(1403, 13, 1)).toBeNull()
    expect(isoToJalali('2024-02-30')).toBeNull()
    expect(isoToJalali('2024-13-01')).toBeNull()
    expect(isoToJalali('2024-3-20')).toBeNull()
    expect(isoToJalali('not-a-date')).toBeNull()
    expect(gregorianToJalali('2023-02-29')).toBeNull()
    expect(gregorianToJalali('2024-02-29')).toEqual({ jy: 1402, jm: 12, jd: 10 })
    expect(isValidGregorianDate(2024, 2, 29)).toBe(true)
    expect(isValidGregorianDate(2023, 2, 29)).toBe(false)
    expect(isValidGregorianDate(2024, 4, 31)).toBe(false)
    expect(parseJalaliDate('1403/01/01/')).toBeNull()
  })
})
