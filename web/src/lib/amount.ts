import { normalizeDigits } from '@/lib/jalali'

const ALLOWED_SEPARATOR_PATTERN = /[,\u060C\u066C]/
const VALID_AMOUNT_PATTERN = /^[0-9]+(?:[,\u060C\u066C][0-9]+)*$/

/**
 * Parses a user-entered amount into a positive safe integer minor amount.
 *
 * Accepts Persian/Arabic-Indic digits and thousands separators (Latin comma,
 * Arabic comma, Persian/Arabic thousands separator). Decimals, negative
 * numbers, zero and non-numeric input are rejected.
 */
export function parseAmountMinor(raw: string): number | null {
  const normalized = normalizeDigits(raw.trim())
  if (!normalized || !VALID_AMOUNT_PATTERN.test(normalized)) {
    return null
  }

  let digits = ''
  for (const char of normalized) {
    if (!ALLOWED_SEPARATOR_PATTERN.test(char)) {
      digits += char
    }
  }
  if (!digits) {
    return null
  }

  const amount = Number(digits)
  if (!Number.isSafeInteger(amount) || amount <= 0) {
    return null
  }
  return amount
}
