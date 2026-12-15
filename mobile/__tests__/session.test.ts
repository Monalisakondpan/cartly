import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

const store = new Map<string, string>()
vi.mock('../tokenStore', () => ({
  tokenStore: {
    get: async (k: string) => store.get(k) ?? null,
    set: async (k: string, v: string) => void store.set(k, v),
    remove: async (k: string) => void store.delete(k),
  },
}))
vi.mock('../config', () => ({ GRAPHQL_URL: 'http://api.test/query' }))

import { getValidToken, isExpiringSoon, logoutSession, refreshSession, roleOfToken, saveSession } from '../session'

function jwt(payload: object) {
  const b64 = (o: object) => btoa(JSON.stringify(o)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
  return `${b64({ alg: 'HS256' })}.${b64(payload)}.sig`
}
const inMinutes = (m: number) => Math.floor(Date.now() / 1000) + m * 60
const reply = (body: unknown) => Promise.resolve({ json: () => Promise.resolve(body) } as Response)

describe('mobile session', () => {
  let fetchMock: ReturnType<typeof vi.fn>
  beforeEach(() => {
    store.clear()
    fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('reads the role and expiry from a token', () => {
    expect(roleOfToken(jwt({ role: 'customer', exp: inMinutes(10) }))).toBe('customer')
    expect(roleOfToken(jwt({ role: 'superadmin' }))).toBeNull()
    expect(roleOfToken('garbage')).toBeNull()
    expect(isExpiringSoon(jwt({ exp: inMinutes(10) }))).toBe(false)
    expect(isExpiringSoon(jwt({ exp: inMinutes(0.5) }))).toBe(true)
    expect(isExpiringSoon(jwt({}))).toBe(true)
  })

  it('uses a fresh token as it is', async () => {
    const fresh = jwt({ role: 'owner', exp: inMinutes(10) })
    await saveSession('owner', fresh, 'r1')
    expect(await getValidToken('owner')).toBe(fresh)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('refreshes an expiring token and stores the rotated refresh token', async () => {
    await saveSession('owner', jwt({ role: 'owner', exp: inMinutes(0.2) }), 'r1')
    const next = jwt({ role: 'owner', exp: inMinutes(15) })
    fetchMock.mockReturnValue(reply({ data: { refreshToken: { token: next, refreshToken: 'r2' } } }))

    expect(await getValidToken('owner')).toBe(next)
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).variables.refreshToken).toBe('r1')
    expect(store.get('refreshToken')).toBe('r2')
  })

  it('sends one refresh even when many requests need one at once', async () => {
    await saveSession('customer', jwt({ role: 'customer', exp: 1 }), 'r1')
    let resolve!: (r: Response) => void
    fetchMock.mockReturnValue(new Promise<Response>((r) => (resolve = r)))
    const all = Promise.all([refreshSession('customer'), refreshSession('customer'), getValidToken('customer')])
    await Promise.resolve()
    resolve({ json: () => Promise.resolve({ data: { refreshToken: { token: 'a', refreshToken: 'r2' } } }) } as Response)
    expect(await all).toEqual(['a', 'a', 'a'])
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('ends the session when the server rejects the refresh token', async () => {
    await saveSession('admin', jwt({ role: 'admin', exp: 1 }), 'revoked')
    fetchMock.mockReturnValue(reply({ errors: [{ message: 'invalid or expired session', extensions: { code: 'UNAUTHENTICATED' } }] }))
    expect(await getValidToken('admin')).toBeNull()
    expect(store.has('adminToken')).toBe(false)
    expect(store.has('adminRefreshToken')).toBe(false)
  })

  it('keeps the session when the server is only busy or rate limiting', async () => {
    await saveSession('owner', jwt({ role: 'owner', exp: 1 }), 'r1')
    fetchMock.mockReturnValue(reply({ errors: [{ message: 'Too many requests', extensions: { code: 'RATE_LIMITED' } }] }))
    await refreshSession('owner')
    expect(store.get('refreshToken')).toBe('r1')
  })

  it('keeps the session on a network error', async () => {
    await saveSession('owner', jwt({ role: 'owner', exp: 1 }), 'r1')
    fetchMock.mockRejectedValue(new TypeError('Network request failed'))
    await refreshSession('owner')
    expect(store.get('refreshToken')).toBe('r1')
  })

  it('logout clears both tokens and revokes on the server', async () => {
    await saveSession('owner', 't', 'r1')
    fetchMock.mockReturnValue(reply({ data: { logout: true } }))
    await logoutSession('owner')
    expect(store.size).toBe(0)
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).variables.refreshToken).toBe('r1')
  })
})
