import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react'
import {
  getMe,
  login as loginRequest,
  logout as logoutRequest,
  type Role,
  type User,
} from '@/api/auth'
import { clearTokens, getAccessToken, getRefreshToken, setTokens } from '@/lib/tokenStorage'

export type AuthStatus = 'loading' | 'authenticated' | 'anonymous'

export interface AuthContextValue {
  status: AuthStatus
  user: User | null
  login: (username: string, password: string) => Promise<void>
  logout: () => Promise<void>
  hasRole: (...roles: Role[]) => boolean
  canManageAccounting: boolean
  isAdmin: boolean
}

export const AuthContext = createContext<AuthContextValue | undefined>(undefined)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading')
  const [user, setUser] = useState<User | null>(null)

  useEffect(() => {
    let cancelled = false

    async function bootstrap() {
      const hasStoredToken = Boolean(getAccessToken() || getRefreshToken())
      if (!hasStoredToken) {
        if (!cancelled) {
          setUser(null)
          setStatus('anonymous')
        }
        return
      }

      try {
        const currentUser = await getMe()
        if (!cancelled) {
          setUser(currentUser)
          setStatus('authenticated')
        }
      } catch {
        clearTokens()
        if (!cancelled) {
          setUser(null)
          setStatus('anonymous')
        }
      }
    }

    void bootstrap()
    return () => {
      cancelled = true
    }
  }, [])

  const login = useCallback(async (username: string, password: string) => {
    const result = await loginRequest(username, password)
    setTokens(result.access_token, result.refresh_token)
    setUser(result.user)
    setStatus('authenticated')
  }, [])

  const logout = useCallback(async () => {
    try {
      await logoutRequest()
    } catch {
      // Logout is best-effort; the local session is cleared regardless.
    } finally {
      clearTokens()
      setUser(null)
      setStatus('anonymous')
    }
  }, [])

  const hasRole = useCallback(
    (...roles: Role[]) => {
      return user !== null && roles.length > 0 && roles.includes(user.role)
    },
    [user],
  )

  const canManageAccounting = user !== null && (user.role === 'admin' || user.role === 'accountant')
  const isAdmin = user !== null && user.role === 'admin'

  const value = useMemo<AuthContextValue>(
    () => ({ status, user, login, logout, hasRole, canManageAccounting, isAdmin }),
    [status, user, login, logout, hasRole, canManageAccounting, isAdmin],
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext)
  if (context === undefined) {
    throw new Error('useAuth باید داخل AuthProvider استفاده شود.')
  }
  return context
}

export default AuthProvider
