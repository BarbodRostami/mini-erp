import { isoToJalali, normalizeDigits } from '@/lib/jalali'

const PERSIAN_THOUSANDS_SEPARATOR = '٬'
const CURRENCY_LABELS: Record<string, string> = {
  IRR: 'ریال',
}

const ISO_TIMESTAMP_PATTERN =
  /^(\d{4})-(\d{2})-(\d{2})[T ](\d{2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?$/

export function toPersianDigits(value: string | number): string {
  return String(value).replace(/[0-9]/g, (digit) =>
    String.fromCharCode(digit.charCodeAt(0) + (0x06f0 - 0x30)),
  )
}

export function formatNumber(value: number): string {
  if (!Number.isFinite(value)) {
    return ''
  }
  const normalized = Object.is(value, -0) ? 0 : value
  const sign = normalized < 0 ? '-' : ''
  const absolute = Math.abs(normalized)
  const [integerPart, decimalPart] = String(absolute).split('.')
  const grouped = integerPart.replace(/\B(?=(\d{3})+(?!\d))/g, PERSIAN_THOUSANDS_SEPARATOR)
  const withDecimal = decimalPart ? `${grouped}.${decimalPart}` : grouped
  return toPersianDigits(`${sign}${withDecimal}`)
}

export function currencyLabel(currency: string): string {
  const code = currency.trim().toUpperCase()
  if (!code) {
    return ''
  }
  return CURRENCY_LABELS[code] ?? code
}

export function formatAmount(amountMinor: number, currency: string): string {
  const formatted = formatNumber(amountMinor)
  const label = currencyLabel(currency)
  return [formatted, label].filter(Boolean).join(' ')
}

export function formatDate(isoDate: string): string {
  const jalali = isoToJalali(isoDate)
  return jalali ? toPersianDigits(jalali) : isoDate
}

export function formatDateTime(isoTimestamp: string): string {
  const normalized = normalizeDigits(isoTimestamp.trim())
  const match = ISO_TIMESTAMP_PATTERN.exec(normalized)
  if (!match) {
    return isoTimestamp
  }
  const [, year, month, day, hour, minute, second] = match
  const hours = Number(hour)
  const minutes = Number(minute)
  const seconds = second ? Number(second) : 0
  if (hours > 23 || minutes > 59 || seconds > 59) {
    return isoTimestamp
  }
  const jalali = isoToJalali(`${year}-${month}-${day}`)
  if (!jalali) {
    return isoTimestamp
  }
  return toPersianDigits(`${jalali} ${hour}:${minute}`)
}
