import { vi } from 'vitest'

export interface MockResponseOptions {
  status?: number
  body?: unknown
  headers?: Record<string, string>
}

export function mockResponse({ status = 200, body, headers = {} }: MockResponseOptions = {}): Response {
  const text =
    body === undefined
      ? ''
      : typeof body === 'string'
        ? body
        : (JSON.stringify(body) ?? '')
  const headerMap = new Map(
    Object.entries(headers).map(([key, value]) => [key.toLowerCase(), value]),
  )

  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get: (name: string) => headerMap.get(name.toLowerCase()) ?? null,
    },
    text: vi.fn(async () => text),
    json: vi.fn(async () => (text === '' ? undefined : JSON.parse(text))),
  } as unknown as Response
}
