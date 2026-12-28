import { isValidJalaaliDate, toGregorian, toJalaali } from 'jalaali-js'

const PERSIAN_DIGIT_ZERO = 0x06f0
const ARABIC_DIGIT_ZERO = 0x0660

export interface JalaliDate {
  jy: number
  jm: number
  jd: number
}

export interface GregorianDate {
  gy: number
  gm: number
  gd: number
}

function pad2(value: number): string {
  return String(value).padStart(2, '0')
}

/** Converts Persian/Arabic-Indic digits to Latin digits for parsing. */
export function normalizeDigits(value: string): string {
  let result = ''
  for (const char of value) {
    const code = char.codePointAt(0) ?? 0
    if (code >= PERSIAN_DIGIT_ZERO && code <= PERSIAN_DIGIT_ZERO + 9) {
      result += String(code - PERSIAN_DIGIT_ZERO)
    } else if (code >= ARABIC_DIGIT_ZERO && code <= ARABIC_DIGIT_ZERO + 9) {
      result += String(code - ARABIC_DIGIT_ZERO)
    } else {
      result += char
    }
  }
  return result
}

function isLeapGregorianYear(year: number): boolean {
  return (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0
}

function daysInGregorianMonth(year: number, month: number): number {
  switch (month) {
    case 2:
      return isLeapGregorianYear(year) ? 29 : 28
    case 4:
    case 6:
    case 9:
    case 11:
      return 30
    default:
      return 31
  }
}

export function isValidGregorianDate(gy: number, gm: number, gd: number): boolean {
  if (![gy, gm, gd].every(Number.isInteger)) {
    return false
  }
  if (gy < 1 || gy > 9999 || gm < 1 || gm > 12 || gd < 1) {
    return false
  }
  return gd <= daysInGregorianMonth(gy, gm)
}

export function isValidJalaliDate(jy: number, jm: number, jd: number): boolean {
  if (![jy, jm, jd].every(Number.isInteger)) {
    return false
  }
  try {
    return isValidJalaaliDate(jy, jm, jd)
  } catch {
    return false
  }
}

function parseIsoDateParts(isoDate: string): GregorianDate | null {
  const normalized = normalizeDigits(isoDate.trim())
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(normalized)
  if (!match) {
    return null
  }
  const gy = Number(match[1])
  const gm = Number(match[2])
  const gd = Number(match[3])
  if (!isValidGregorianDate(gy, gm, gd)) {
    return null
  }
  return { gy, gm, gd }
}

export function parseJalaliDate(value: string): JalaliDate | null {
  const normalized = normalizeDigits(value.trim())
  const match = /^(\d{4})[/\-.](\d{1,2})[/\-.](\d{1,2})$/.exec(normalized)
  if (!match) {
    return null
  }
  const jy = Number(match[1])
  const jm = Number(match[2])
  const jd = Number(match[3])
  if (!isValidJalaliDate(jy, jm, jd)) {
    return null
  }
  return { jy, jm, jd }
}

export function formatJalaliDate(jy: number, jm: number, jd: number): string {
  return `${jy}/${pad2(jm)}/${pad2(jd)}`
}

export function gregorianToJalali(isoDate: string): JalaliDate | null {
  const parts = parseIsoDateParts(isoDate)
  if (!parts) {
    return null
  }
  try {
    const { jy, jm, jd } = toJalaali(parts.gy, parts.gm, parts.gd)
    return { jy, jm, jd }
  } catch {
    return null
  }
}

export function jalaliToGregorian(jy: number, jm: number, jd: number): GregorianDate | null {
  if (!isValidJalaliDate(jy, jm, jd)) {
    return null
  }
  try {
    const { gy, gm, gd } = toGregorian(jy, jm, jd)
    return { gy, gm, gd }
  } catch {
    return null
  }
}

export function isoToJalali(isoDate: string): string | null {
  const jalali = gregorianToJalali(isoDate)
  return jalali ? formatJalaliDate(jalali.jy, jalali.jm, jalali.jd) : null
}

export function jalaliToIso(jalaliDate: string): string | null
export function jalaliToIso(jy: number, jm: number, jd: number): string | null
export function jalaliToIso(jalaliDateOrJy: string | number, jm?: number, jd?: number): string | null {
  let parts: JalaliDate | null
  if (typeof jalaliDateOrJy === 'string') {
    parts = parseJalaliDate(jalaliDateOrJy)
  } else {
    parts =
      jm !== undefined && jd !== undefined && isValidJalaliDate(jalaliDateOrJy, jm, jd)
        ? { jy: jalaliDateOrJy, jm, jd }
        : null
  }
  if (!parts) {
    return null
  }
  const gregorian = jalaliToGregorian(parts.jy, parts.jm, parts.jd)
  if (!gregorian) {
    return null
  }
  return `${String(gregorian.gy).padStart(4, '0')}-${pad2(gregorian.gm)}-${pad2(gregorian.gd)}`
}
