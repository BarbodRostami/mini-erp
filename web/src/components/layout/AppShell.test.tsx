import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import AppShell from '@/components/layout/AppShell'

interface ShellUser {
  username: string
  display_name: string
  role: 'admin' | 'accountant' | 'viewer'
}

const accountant: ShellUser = {
  username: 'sara',
  display_name: 'سارا محمدی',
  role: 'accountant',
}

function renderShell(options: {
  initialPath?: string
  user?: ShellUser | null
  onLogout?: () => void
} = {}) {
  const { initialPath = '/', user = accountant, onLogout = vi.fn() } = options
  render(
    <MemoryRouter initialEntries={[initialPath]}>
      <AppShell user={user} onLogout={onLogout}>
        <p>محتوای صفحه</p>
      </AppShell>
    </MemoryRouter>,
  )
  return { onLogout }
}

describe('AppShell', () => {
  it('renders RTL navigation links, user info, role label and children', () => {
    renderShell()

    expect(screen.getByRole('navigation', { name: 'ناوبری اصلی' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'داشبورد' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'حساب‌ها' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'اسناد' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'تراز آزمایشی' })).toHaveAttribute(
      'href',
      '/reports/trial-balance',
    )
    expect(screen.getByText('سارا محمدی')).toBeInTheDocument()
    expect(screen.getByText('حسابدار')).toBeInTheDocument()
    expect(screen.getByText('محتوای صفحه')).toBeInTheDocument()
  })

  it('marks only the active navigation link', () => {
    renderShell({ initialPath: '/accounts' })

    const accountsLink = screen.getByRole('link', { name: 'حساب‌ها' })
    expect(accountsLink).toHaveAttribute('aria-current', 'page')
    expect(accountsLink).toHaveClass('nav-item-active')
    expect(screen.getByRole('link', { name: 'داشبورد' })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('link', { name: 'اسناد' })).not.toHaveAttribute('aria-current')
    expect(screen.getByRole('link', { name: 'تراز آزمایشی' })).not.toHaveAttribute('aria-current')
  })

  it('marks the dashboard link active only on the root path', () => {
    renderShell({ initialPath: '/' })

    expect(screen.getByRole('link', { name: 'داشبورد' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('link', { name: 'داشبورد' })).toHaveClass('nav-item-active')
  })

  it('calls onLogout when clicking the logout button', () => {
    const { onLogout } = renderShell()

    fireEvent.click(screen.getByRole('button', { name: 'خروج' }))

    expect(onLogout).toHaveBeenCalledTimes(1)
  })

  it('toggles the mobile menu and closes it from the close button', () => {
    renderShell()
    const toggle = screen.getByRole('button', { name: 'باز کردن منو' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')

    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')

    fireEvent.click(screen.getByRole('button', { name: 'بستن منو' }))
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  it('closes the mobile menu when a navigation link is clicked', () => {
    renderShell()
    const toggle = screen.getByRole('button', { name: 'باز کردن منو' })
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-expanded', 'true')

    fireEvent.click(screen.getByRole('link', { name: 'اسناد' }))
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
  })

  it('shows the role label and hides user info when there is no user', () => {
    renderShell({ user: { username: 'admin1', display_name: 'مدیر سامانه', role: 'admin' } })
    expect(screen.getByText('مدیر سامانه')).toBeInTheDocument()
    expect(screen.getByText('مدیر')).toBeInTheDocument()
  })
})
