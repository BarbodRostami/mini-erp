import { apiFetch } from '@/lib/api'

export type Role = 'admin' | 'accountant' | 'viewer'

export interface User {
  id: string
  username: string
  display_name: string
  role: Role
  is_active?: boolean
}

export interface AuthResult {
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
  user: User
}

export async function login(username: string, password: string): Promise<AuthResult> {
  return apiFetch<AuthResult>('/v1/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username, password }),
  })
}

export async function refresh(refreshToken: string): Promise<AuthResult> {
  return apiFetch<AuthResult>('/v1/auth/refresh', {
    method: 'POST',
    body: JSON.stringify({ refresh_token: refreshToken }),
  })
}

export async function logout(): Promise<{ status: string }> {
  return apiFetch<{ status: string }>('/v1/auth/logout', { method: 'POST' })
}

export async function getMe(): Promise<User> {
  return apiFetch<User>('/v1/me')
}
