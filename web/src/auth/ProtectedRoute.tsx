import { useCallback } from 'react'
import { Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '@/auth/AuthContext'
import FullPageSpinner from '@/components/common/FullPageSpinner'
import AppShell from '@/components/layout/AppShell'

export default function ProtectedRoute() {
  const { status, user, logout } = useAuth()
  const location = useLocation()
  const navigate = useNavigate()

  const handleLogout = useCallback(async () => {
    await logout()
    navigate('/login', { replace: true })
  }, [logout, navigate])

  if (status === 'loading') {
    return <FullPageSpinner />
  }

  if (status === 'anonymous' || !user) {
    return <Navigate to="/login" replace state={{ from: location }} />
  }

  return (
    <AppShell user={user} onLogout={handleLogout}>
      <Outlet />
    </AppShell>
  )
}
