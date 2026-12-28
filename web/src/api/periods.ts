import { apiFetch } from '@/lib/api'

export interface PeriodLock {
  period: string
  locked_at: string
}

export interface ListPeriodLocksResponse {
  items: PeriodLock[]
}

export function listPeriodLocks(): Promise<ListPeriodLocksResponse> {
  return apiFetch<ListPeriodLocksResponse>('/v1/period-locks')
}

export function lockPeriod(period: string): Promise<PeriodLock> {
  return apiFetch<PeriodLock>('/v1/period-locks', {
    method: 'POST',
    body: JSON.stringify({ period }),
  })
}
