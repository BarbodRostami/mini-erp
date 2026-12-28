import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import App from '@/App'

describe('App', () => {
  it('renders the Persian RTL placeholder', () => {
    render(<App />)

    expect(
      screen.getByRole('heading', { level: 1, name: 'سامانه حسابداری' }),
    ).toBeInTheDocument()
    expect(screen.getByText(/اسکلت اپ وب آماده است/)).toBeInTheDocument()
    expect(screen.getByRole('main')).toHaveAttribute('dir', 'rtl')
  })
})
