import { useEffect, useState, type ReactNode } from 'react'
import { NavLink } from 'react-router-dom'
import type { User } from '@/api/auth'
import { cn } from '@/lib/cn'
import { roleLabel } from '@/lib/labels'
import Badge from '@/components/ui/Badge'
import Button from '@/components/ui/Button'

export interface AppShellProps {
  user: Pick<User, 'username' | 'display_name' | 'role'> | null
  onLogout: () => void | Promise<void>
  children: ReactNode
}

const NAV_ITEMS = [
  { to: '/', label: 'داشبورد', end: true },
  { to: '/accounts', label: 'حساب‌ها', end: false },
  { to: '/journals', label: 'اسناد', end: false },
  { to: '/reports/trial-balance', label: 'تراز آزمایشی', end: false },
] as const

export default function AppShell({ user, onLogout, children }: AppShellProps) {
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)

  useEffect(() => {
    if (!mobileMenuOpen) {
      return
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setMobileMenuOpen(false)
      }
    }
    document.addEventListener('keydown', handleKeyDown)
    return () => document.removeEventListener('keydown', handleKeyDown)
  }, [mobileMenuOpen])

  const displayName = user ? user.display_name || user.username : ''
  const avatarInitial = displayName.trim().charAt(0) || '؟'

  return (
    <div dir="rtl" className="flex min-h-screen text-text">
      {mobileMenuOpen ? (
        <div
          className="fixed inset-0 z-30 bg-black/60 backdrop-blur-sm lg:hidden"
          aria-hidden="true"
          onClick={() => setMobileMenuOpen(false)}
        />
      ) : null}
      <aside
        id="app-sidebar"
        className={cn(
          'fixed inset-y-0 start-0 z-40 w-64 flex-col border-e border-border bg-sidebar backdrop-blur-xl lg:static lg:z-auto lg:flex',
          mobileMenuOpen ? 'flex' : 'hidden',
        )}
      >
        <div className="flex h-16 items-center justify-between border-b border-border px-4">
          <div className="flex items-center gap-2.5">
            <span
              aria-hidden="true"
              className="brand-mark flex h-8 w-8 items-center justify-center rounded-lg text-sm font-extrabold"
            >
              م
            </span>
            <span className="text-lg font-bold text-text">سامانه حسابداری</span>
          </div>
          {mobileMenuOpen ? (
            <button
              type="button"
              aria-label="بستن منو"
              onClick={() => setMobileMenuOpen(false)}
              className="rounded-md px-2 py-1 text-lg text-muted hover:bg-surface-muted hover:text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary lg:hidden"
            >
              ×
            </button>
          ) : null}
        </div>
        <nav aria-label="ناوبری اصلی" className="flex-1 p-3">
          <ul className="flex flex-col gap-1">
            {NAV_ITEMS.map((item) => (
              <li key={item.to}>
                <NavLink
                  to={item.to}
                  end={item.end}
                  onClick={() => setMobileMenuOpen(false)}
                  className={({ isActive }) =>
                    cn(
                      'flex items-center gap-2 rounded-md px-3 py-2 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background',
                      isActive
                        ? 'nav-item-active bg-primary-soft text-link shadow-[inset_0_0_0_1px_rgba(40,200,208,0.28)]'
                        : 'text-muted hover:bg-surface-muted hover:text-text',
                    )
                  }
                >
                  {({ isActive }) => (
                    <>
                      {isActive ? (
                        <span aria-hidden="true" className="h-1.5 w-1.5 rounded-full bg-primary" />
                      ) : null}
                      {item.label}
                    </>
                  )}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className="border-t border-border px-4 py-3 text-xs text-faint">
          MiniERP · نسخهٔ ۰.۱.۰
        </div>
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-16 items-center gap-3 border-b border-border bg-sidebar px-4 backdrop-blur-xl">
          <Button
            variant="ghost"
            size="sm"
            className="lg:hidden"
            aria-label="باز کردن منو"
            aria-controls="app-sidebar"
            aria-expanded={mobileMenuOpen}
            onClick={() => setMobileMenuOpen((open) => !open)}
          >
            <svg className="h-5 w-5" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true">
              <path
                fillRule="evenodd"
                d="M3 5h14a1 1 0 1 1 0 2H3a1 1 0 1 1 0-2Zm0 4h14a1 1 0 1 1 0 2H3a1 1 0 1 1 0-2Zm0 4h14a1 1 0 1 1 0 2H3a1 1 0 1 1 0-2Z"
                clipRule="evenodd"
              />
            </svg>
          </Button>
          <div className="ms-auto flex items-center gap-3">
            {user ? (
              <>
                <span
                  aria-hidden="true"
                  className="hidden h-9 w-9 items-center justify-center rounded-full bg-primary-soft text-sm font-bold text-link sm:flex"
                >
                  {avatarInitial}
                </span>
                <div className="text-start">
                  <p className="text-sm font-medium text-text">{displayName}</p>
                  <Badge variant="info" className="mt-0.5">
                    {roleLabel(user.role)}
                  </Badge>
                </div>
              </>
            ) : null}
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                void onLogout()
              }}
            >
              خروج
            </Button>
          </div>
        </header>
        <main className="flex-1 p-4 lg:p-6">{children}</main>
      </div>
    </div>
  )
}