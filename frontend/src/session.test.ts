import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { OWNER_SESSION, refreshSession, logoutSession } from './session'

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

  it('stores both the new access token and the rotated refresh token', async () => {
    localStorage.setItem('token', 'old-access')
    localStorage.setItem('refreshToken', 'old-refresh')
    fetchMock.mockReturnValue(jsonResponse({ data: { refreshToken: { token: 'new-access', refreshToken: 'new-refresh' } } }))

    await expect(refreshSession(OWNER_SESSION)).resolves.toBe('new-access')
    expect(localStorage.getItem('token')).toBe('new-access')
    expect(localStorage.getItem('refreshToken')).toBe('new-refresh')
    expect(JSON.parse(fetchMock.mock.calls[0][1].body).variables.refreshToken).toBe('old-refresh')
  })

  it('sends only one refresh request when many happen at once', async () => {
    localStorage.setItem('refreshToken', 'old-refresh')
    let resolve!: (v: Response) => void
    fetchMock.mockReturnValue(new Promise<Response>((r) => (resolve = r)))

    const all = Promise.all([refreshSession(OWNER_SESSION), refreshSession(OWNER_SESSION), refreshSession(OWNER_SESSION)])
    resolve({ json: () => Promise.resolve({ data: { refreshToken: { token: 'a', refreshToken: 'r' } } }) } as Response)

    expect(await all).toEqual(['a', 'a', 'a'])
    // Two calls with the same single-use token would trigger reuse detection.
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('clears the session when the server rejects the refresh token', async () => {
    localStorage.setItem('token', 'old-access')
    localStorage.setItem('refreshToken', 'revoked')
    fetchMock.mockReturnValue(jsonResponse({ errors: [{ message: 'invalid or expired session' }] }))

    await expect(refreshSession(OWNER_SESSION)).resolves.toBeNull()
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })

  it('keeps the session on a network error so it can retry later', async () => {
    localStorage.setItem('token', 'old-access')
    localStorage.setItem('refreshToken', 'still-valid')
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    await expect(refreshSession(OWNER_SESSION)).resolves.toBeNull()
    expect(localStorage.getItem('refreshToken')).toBe('still-valid')
  })

  it('logout revokes the refresh token on the server and clears both tokens', async () => {
    localStorage.setItem('token', 'access')
    localStorage.setItem('refreshToken', 'refresh-to-revoke')
    fetchMock.mockReturnValue(jsonResponse({ data: { logout: true } }))

    await logoutSession(OWNER_SESSION)
    const body = JSON.parse(fetchMock.mock.calls[0][1].body)
    expect(body.query).toContain('logout(refreshToken: $refreshToken)')
    expect(body.variables.refreshToken).toBe('refresh-to-revoke')
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })

  it('logout still clears local tokens when the server is unreachable', async () => {
    localStorage.setItem('token', 'access')
    localStorage.setItem('refreshToken', 'refresh')
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))

    await logoutSession(OWNER_SESSION)
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })
})
