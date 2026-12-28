import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import JalaliDateInput from '@/components/common/JalaliDateInput'

describe('JalaliDateInput', () => {
  it('displays the Jalali form of the ISO value with Persian digits', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="2024-03-20" onChange={onChange} />)

    expect(screen.getByLabelText('تاریخ')).toHaveValue('۱۴۰۳/۰۱/۰۱')
  })

  it('accepts Latin digits and emits the ISO date', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="" onChange={onChange} />)

    fireEvent.change(screen.getByLabelText('تاریخ'), { target: { value: '1403/01/01' } })

    expect(onChange).toHaveBeenLastCalledWith('2024-03-20')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('accepts Persian digits and hyphen separators', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="" onChange={onChange} />)

    fireEvent.change(screen.getByLabelText('تاریخ'), { target: { value: '۱۴۰۳-۰۱-۰۱' } })

    expect(onChange).toHaveBeenLastCalledWith('2024-03-20')
  })

  it('shows a validation error for an invalid Jalali date and does not emit', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="" onChange={onChange} />)
    const input = screen.getByLabelText('تاریخ')

    fireEvent.change(input, { target: { value: '1403/13/01' } })

    expect(onChange).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('تاریخ واردشده معتبر نیست.')
    expect(input).toHaveAttribute('aria-invalid', 'true')
  })

  it('rejects a non-leap Jalali date such as 1402/12/30', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="" onChange={onChange} />)

    fireEvent.change(screen.getByLabelText('تاریخ'), { target: { value: '۱۴۰۲/۱۲/۳۰' } })

    expect(onChange).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('تاریخ واردشده معتبر نیست.')
  })

  it('shows a format error when leaving an incomplete value', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="" onChange={onChange} />)
    const input = screen.getByLabelText('تاریخ')

    fireEvent.change(input, { target: { value: '1403/01' } })
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    fireEvent.blur(input)

    expect(onChange).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('تاریخ را به شکل ۱۴۰۳/۰۱/۰۱ وارد کنید.')
  })

  it('normalizes the display to Persian digits on blur after a valid Latin entry', () => {
    const onChange = vi.fn()
    render(<JalaliDateInput label="تاریخ" value="" onChange={onChange} />)
    const input = screen.getByLabelText('تاریخ')

    fireEvent.change(input, { target: { value: '1403/01/01' } })
    fireEvent.blur(input)

    expect(input).toHaveValue('۱۴۰۳/۰۱/۰۱')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('syncs when the ISO value changes externally and emits on clearing', () => {
    const onChange = vi.fn()
    const { rerender } = render(<JalaliDateInput label="تاریخ" value="2024-03-20" onChange={onChange} />)
    const input = screen.getByLabelText('تاریخ')
    expect(input).toHaveValue('۱۴۰۳/۰۱/۰۱')

    rerender(<JalaliDateInput label="تاریخ" value="2025-03-21" onChange={onChange} />)
    expect(input).toHaveValue('۱۴۰۴/۰۱/۰۱')

    fireEvent.change(input, { target: { value: '' } })
    expect(onChange).toHaveBeenLastCalledWith('')
  })
})
