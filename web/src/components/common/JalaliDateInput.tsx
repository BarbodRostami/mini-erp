import { useEffect, useId, useRef, useState, type ChangeEvent } from 'react'
import Input from '@/components/ui/Input'
import { cn } from '@/lib/cn'
import { isoToJalali, jalaliToIso, normalizeDigits, parseJalaliDate } from '@/lib/jalali'
import { toPersianDigits } from '@/lib/format'

export interface JalaliDateInputProps {
  value: string
  onChange: (isoDate: string) => void
  label?: string
  id?: string
  name?: string
  hint?: string
  error?: string
  required?: boolean
  disabled?: boolean
  placeholder?: string
  className?: string
}

const INVALID_DATE_MESSAGE = 'تاریخ واردشده معتبر نیست.'
const FORMAT_ERROR_MESSAGE = 'تاریخ را به شکل ۱۴۰۳/۰۱/۰۱ وارد کنید.'
const REQUIRED_ERROR_MESSAGE = 'وارد کردن تاریخ الزامی است.'
const DEFAULT_PLACEHOLDER = '۱۴۰۳/۰۱/۰۱'

type DraftResult =
  | { kind: 'empty' }
  | { kind: 'incomplete' }
  | { kind: 'invalid' }
  | { kind: 'valid'; iso: string }

function toDisplayValue(isoDate: string): string {
  if (!isoDate) {
    return ''
  }
  const jalali = isoToJalali(isoDate)
  return jalali ? toPersianDigits(jalali) : ''
}

function parseDraft(rawValue: string): DraftResult {
  const trimmed = rawValue.trim()
  if (!trimmed) {
    return { kind: 'empty' }
  }
  const normalized = normalizeDigits(trimmed)
  if (!/^[0-9/.-]+$/.test(normalized)) {
    return { kind: 'invalid' }
  }
  const parts = normalized.split(/[/.-]/)
  if (parts.length > 3) {
    return { kind: 'invalid' }
  }
  if (parts.length < 3) {
    return { kind: 'incomplete' }
  }
  const [yearPart, monthPart, dayPart] = parts
  if (!yearPart || !monthPart || !dayPart) {
    return { kind: 'incomplete' }
  }
  if (yearPart.length !== 4 || monthPart.length > 2 || dayPart.length > 2) {
    return { kind: 'invalid' }
  }
  if (monthPart === '0' || dayPart === '0') {
    return { kind: 'incomplete' }
  }
  const jalali = parseJalaliDate(`${yearPart}/${monthPart}/${dayPart}`)
  if (!jalali) {
    return { kind: 'invalid' }
  }
  const iso = jalaliToIso(jalali.jy, jalali.jm, jalali.jd)
  return iso ? { kind: 'valid', iso } : { kind: 'invalid' }
}

export default function JalaliDateInput({
  value,
  onChange,
  label,
  id,
  name,
  hint,
  error,
  required = false,
  disabled = false,
  placeholder = DEFAULT_PLACEHOLDER,
  className,
}: JalaliDateInputProps) {
  const generatedId = useId()
  const inputId = id ?? generatedId
  const [text, setText] = useState(() => toDisplayValue(value))
  const [internalError, setInternalError] = useState<string | null>(null)
  const lastEmittedRef = useRef<string | null>(null)

  useEffect(() => {
    const externalValue = value ?? ''
    if (externalValue === lastEmittedRef.current) {
      return
    }
    lastEmittedRef.current = null
    setText(toDisplayValue(externalValue))
    setInternalError(null)
  }, [value])

  function emit(nextValue: string) {
    lastEmittedRef.current = nextValue
    onChange(nextValue)
  }

  function handleChange(event: ChangeEvent<HTMLInputElement>) {
    const rawValue = event.target.value
    setText(rawValue)
    const draft = parseDraft(rawValue)
    switch (draft.kind) {
      case 'empty':
        setInternalError(null)
        if (lastEmittedRef.current !== '') {
          emit('')
        }
        return
      case 'valid':
        setInternalError(null)
        if (draft.iso !== value) {
          emit(draft.iso)
        }
        return
      case 'incomplete':
        setInternalError(null)
        return
      case 'invalid':
        setInternalError(INVALID_DATE_MESSAGE)
        return
    }
  }

  function handleBlur() {
    const draft = parseDraft(text)
    if (draft.kind === 'valid') {
      setInternalError(null)
      setText(toDisplayValue(draft.iso))
      if (draft.iso === value) {
        lastEmittedRef.current = draft.iso
      }
      return
    }
    if (draft.kind === 'empty') {
      setInternalError(required ? REQUIRED_ERROR_MESSAGE : null)
      return
    }
    setInternalError(draft.kind === 'invalid' ? INVALID_DATE_MESSAGE : FORMAT_ERROR_MESSAGE)
  }

  const displayError = internalError ?? error ?? undefined

  return (
    <Input
      id={inputId}
      name={name}
      label={label}
      value={text}
      onChange={handleChange}
      onBlur={handleBlur}
      error={displayError}
      hint={hint}
      placeholder={placeholder}
      disabled={disabled}
      required={required}
      inputMode="numeric"
      autoComplete="off"
      className={cn('tabular-nums', className)}
    />
  )
}
