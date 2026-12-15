import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { OWNER_SESSION, CUSTOMER_SESSION, ADMIN_SESSION, COOKIE_SESSION, SESSION_ENDED_EVENT, refreshSession, logoutSession, startSession, sessionForToken } from './session'

function jsonResponse(body: unknown) {
  return Promise.resolve({ json: () => Promise.resolve(body) } as Response)
}

describe('session', () => {
  let fetchMock: ReturnType<typeof vi.fn>

  beforeEach(() => {
    localStorage.clear()
    fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
  })
  afterEach(() => vi.unstubAllGlobals())

  it('never keeps the refresh token in localStorage after login', () => {
    startSession(OWNER_SESSION, 'access')
    expect(localStorage.getItem('token')).toBe('access')
    expect(localStorage.getItem('refreshToken')).toBe(COOKIE_SESSION)
  })

  it('refreshes with the httpOnly cookie: sends only the role, with credentials', async () => {
    startSession(CUSTOMER_SESSION, 'old-access')
    fetchMock.mockReturnValue(jsonResponse({ data: { refreshToken: { token: 'new-access' } } }))

    await expect(refreshSession(CUSTOMER_SESSION)).resolves.toBe('new-access')
    const [, init] = fetchMock.mock.calls[0]
    const body = JSON.parse(init.body)
    expect(init.credentials).toBe('include')
    expect(init.headers['X-Cartly-Client']).toBe('web')
    expect(body.variables).toEqual({ refreshToken: null, role: 'customer' })
    expect(body.query).not.toMatch(/\{ token refreshToken \}/)
    expect(localStorage.getItem('customerToken')).toBe('new-access')
    expect(localStorage.getItem('customerRefreshToken')).toBe(COOKIE_SESSION)
  })

  it('moves a session from before the cookie change into a cookie', async () => {
    localStorage.setItem('token', 'old-access')
    localStorage.setItem('refreshToken', 'legacy-refresh')
    fetchMock.mockReturnValue(jsonResponse({ data: { refreshToken: { token: 'new-access' } } }))

    await refreshSession(OWNER_SESSION)
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).variables.refreshToken).toBe('legacy-refresh')
    // The real token is gone from localStorage; only the marker is left.
    expect(localStorage.getItem('refreshToken')).toBe(COOKIE_SESSION)
  })

  it('does not call the server when there is no session', async () => {
    await expect(refreshSession(OWNER_SESSION)).resolves.toBeNull()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('sends only one refresh request when many happen at once', async () => {
    startSession(OWNER_SESSION, 'old')
    let resolve!: (v: Response) => void
    fetchMock.mockReturnValue(new Promise<Response>((r) => (resolve = r)))

    const all = Promise.all([refreshSession(OWNER_SESSION), refreshSession(OWNER_SESSION), refreshSession(OWNER_SESSION)])
    resolve({ json: () => Promise.resolve({ data: { refreshToken: { token: 'a' } } }) } as Response)

    expect(await all).toEqual(['a', 'a', 'a'])
    // Two calls with the same single-use token would trigger reuse detection.
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('clears the session when the server rejects the refresh cookie', async () => {
    startSession(OWNER_SESSION, 'old-access')
    fetchMock.mockReturnValue(jsonResponse({ errors: [{ message: 'invalid or expired session', extensions: { code: 'UNAUTHENTICATED' } }] }))

    await expect(refreshSession(OWNER_SESSION)).resolves.toBeNull()
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })

  it.each(['RATE_LIMITED', 'SERVICE_UNAVAILABLE', 'INTERNAL_SERVER_ERROR'])(
    'keeps the session when the server answers %s (a temporary problem)',
    async (code) => {
      startSession(OWNER_SESSION, 'old-access')
      fetchMock.mockReturnValue(jsonResponse({ errors: [{ message: 'busy', extensions: { code } }] }))

      await expect(refreshSession(OWNER_SESSION)).resolves.toBeNull()
      expect(localStorage.getItem('token')).toBe('old-access')
      expect(localStorage.getItem('refreshToken')).toBe(COOKIE_SESSION)
    },
  )

  it('keeps the session on a network error so it can retry later', async () => {
    startSession(OWNER_SESSION, 'old-access')
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    await expect(refreshSession(OWNER_SESSION)).resolves.toBeNull()
    expect(localStorage.getItem('refreshToken')).toBe(COOKIE_SESSION)
  })

  it('logout asks the server to revoke the cookie and clears local state', async () => {
    startSession(OWNER_SESSION, 'access')
    fetchMock.mockReturnValue(jsonResponse({ data: { logout: true } }))

    await logoutSession(OWNER_SESSION)
    const [, init] = fetchMock.mock.calls[0]
    const body = JSON.parse(init.body)
    expect(init.credentials).toBe('include')
    expect(body.query).toContain('logout(refreshToken: $refreshToken, role: $role)')
    expect(body.variables).toEqual({ refreshToken: null, role: 'owner' })
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })

  it('logout still clears local state when the server is unreachable', async () => {
    startSession(OWNER_SESSION, 'access')
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    await logoutSession(OWNER_SESSION)
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })
})

// A JWT-shaped token whose payload carries the given claims (signature not checked client-side).
function fakeJwt(claims: Record<string, unknown>) {
  const b64 = (v: unknown) => btoa(JSON.stringify(v)).replace(/=+$/, '').replace(/\+/g, '-').replace(/\//g, '_')
  return `${b64({ alg: 'HS256' })}.${b64(claims)}.sig`
}

// A fake JWT whose exp is secondsFromNow away.
function jwtExpiringIn(secondsFromNow: number) {
  const payload = btoa(JSON.stringify({ role: 'owner', exp: Math.floor(Date.now() / 1000) + secondsFromNow }))
  return `h.${payload}.s`
}

describe('refresh across tabs', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => vi.unstubAllGlobals())

  it('waits for the shared lock, then uses the token another tab just got', async () => {
    startSession(OWNER_SESSION, jwtExpiringIn(5))
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    const fresh = jwtExpiringIn(900)
    // While this tab waits for the lock, the other tab refreshes.
    vi.stubGlobal('navigator', {
      locks: {
        request: async (_name: string, fn: () => Promise<unknown>) => {
          localStorage.setItem('token', fresh)
          return fn()
        },
      },
    })
    await expect(refreshSession(OWNER_SESSION)).resolves.toBe(fresh)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('refreshes under a lock named after the role', async () => {
    startSession(OWNER_SESSION, jwtExpiringIn(5))
    vi.stubGlobal('fetch', vi.fn(() => jsonResponse({ data: { refreshToken: { token: 'new-access' } } })))
    const names: string[] = []
    vi.stubGlobal('navigator', {
      locks: { request: (name: string, fn: () => Promise<unknown>) => { names.push(name); return fn() } },
    })
    await expect(refreshSession(OWNER_SESSION)).resolves.toBe('new-access')
    expect(names).toEqual(['cartly-refresh-owner'])
  })
})

describe('sessionForToken', () => {
  it('finds the session by the role in the token, even for an old token', () => {
    expect(sessionForToken(fakeJwt({ role: 'owner', userId: '1' }))).toBe(OWNER_SESSION)
    expect(sessionForToken(fakeJwt({ role: 'customer' }))).toBe(CUSTOMER_SESSION)
    expect(sessionForToken(fakeJwt({ role: 'admin' }))).toBe(ADMIN_SESSION)
  })

  it('ignores tokens it cannot read or with an unknown role', () => {
    expect(sessionForToken('null')).toBeNull()
    expect(sessionForToken('a.b.c')).toBeNull()
    expect(sessionForToken(fakeJwt({ role: 'superadmin' }))).toBeNull()
  })
})

describe('session ended event', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.stubGlobal('fetch', vi.fn().mockReturnValue(jsonResponse({ errors: [{ message: 'revoked', extensions: { code: 'UNAUTHENTICATED' } }] })))
  })
  afterEach(() => vi.unstubAllGlobals())

  it('is fired with the role when the server refuses a refresh', async () => {
    startSession(OWNER_SESSION, 'old-access')
    const seen: string[] = []
    const listener = (e: Event) => seen.push((e as CustomEvent).detail)
    window.addEventListener(SESSION_ENDED_EVENT, listener)
    await refreshSession(OWNER_SESSION)
    window.removeEventListener(SESSION_ENDED_EVENT, listener)
    expect(seen).toEqual(['owner'])
    expect(localStorage.getItem('token')).toBeNull()
  })
})
