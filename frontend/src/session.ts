import { API_URL } from './config'

export type TokenSet = {
  tokenKey: string
  /** localStorage key that marks "this role has a refresh cookie". */
  refreshKey: string
  role: 'owner' | 'customer' | 'admin'
}

export const OWNER_SESSION: TokenSet = { tokenKey: 'token', refreshKey: 'refreshToken', role: 'owner' }
export const CUSTOMER_SESSION: TokenSet = { tokenKey: 'customerToken', refreshKey: 'customerRefreshToken', role: 'customer' }
export const ADMIN_SESSION: TokenSet = { tokenKey: 'adminToken', refreshKey: 'adminRefreshToken', role: 'admin' }

/**
 * The refresh token itself lives in an httpOnly cookie the server sets, so
 * no script on the page (including an injected one) can read it. localStorage
 * only keeps this marker, to know whether a refresh is worth trying.
 */
export const COOKIE_SESSION = 'cookie'

/** Header that tells the API this is the website, which uses cookies. */
export const CLIENT_HEADERS = { 'X-Cartly-Client': 'web' } as const

/** Call after a successful login: the server has set the refresh cookie. */
export function startSession(set: TokenSet, accessToken: string) {
  localStorage.setItem(set.tokenKey, accessToken)
  localStorage.setItem(set.refreshKey, COOKIE_SESSION)
}
export const TOKEN_SETS: TokenSet[] = [OWNER_SESSION, CUSTOMER_SESSION, ADMIN_SESSION]

/** Fired on window when a session ends (logout, or the server refused a refresh). detail: the role. */
export const SESSION_ENDED_EVENT = 'cartly:session-ended'

/** The role a token was issued for, read from its payload. Not verified here: the server does that. */
export function roleOfToken(token: string): TokenSet['role'] | null {
  try {
    const part = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const role = JSON.parse(atob(part)).role
    return role === 'owner' || role === 'customer' || role === 'admin' ? role : null
  } catch {
    return null
  }
}

/**
 * The session a token belongs to, found by its role rather than by comparing
 * it with the stored token: after a refresh, a page may still hold the old
 * token, and it must still be sent with the current one.
 */
export function sessionForToken(token: string): TokenSet | null {
  const role = roleOfToken(token)
  return TOKEN_SETS.find((s) => s.role === role) ?? null
}

async function graphql(query: string, variables: Record<string, unknown>) {
  const res = await fetch(`${API_URL}/query`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...CLIENT_HEADERS },
    body: JSON.stringify({ query, variables }),
    // Sends the httpOnly refresh cookie.
    credentials: 'include',
    // Lets a logout request finish even if the page navigates away.
    keepalive: true,
  })
  return res.json()
}

// One refresh at a time per session. Refresh tokens are single-use: if two
// requests refreshed with the same token at once, the second would look like
// a stolen token and the server would end every session of the account.
const inFlight = new Map<string, Promise<string | null>>()

/**
 * Whether a refresh answer means the session is really over. Only the
 * server saying the token is invalid, revoked or the account suspended
 * ends it; a busy server, a rate limit or an internal error does not, so
 * the user stays logged in and the next request tries again.
 */
export function sessionIsOver(errors: unknown): boolean {
  if (!Array.isArray(errors)) return false
  return errors.some((e) => {
    const code = (e as { extensions?: { code?: unknown } })?.extensions?.code
    return code === 'UNAUTHENTICATED' || code === 'FORBIDDEN'
  })
}


/** True when a token expires within 30 seconds (or can't be read). */
export function expiresSoon(token: string, now = Date.now()): boolean {
  try {
    const part = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const exp = JSON.parse(atob(part)).exp
    return typeof exp !== 'number' || now + 30_000 >= exp * 1000
  } catch {
    return true
  }
}

/**
 * Runs fn while holding a lock shared by every tab of this site, so two tabs
 * never refresh the same session at once (the server would see the second
 * use of the token as theft). Browsers without the Web Locks API just run fn.
 */
function withTabLock<T>(name: string, fn: () => Promise<T>): Promise<T> {
  const locks = typeof navigator !== 'undefined' ? navigator.locks : undefined
  return locks ? locks.request(name, fn) : fn()
}

/**
 * Exchanges the stored refresh token for a new access token and a new refresh
 * token (rotation). Returns the new access token, or null if the session is
 * over, in which case both tokens are removed.
 */
export function refreshSession(set: TokenSet): Promise<string | null> {
  const pending = inFlight.get(set.refreshKey)
  if (pending) return pending
  const before = localStorage.getItem(set.tokenKey)

  const run = withTabLock(`cartly-refresh-${set.role}`, async () => {
    // Another tab may have refreshed while this one waited for the lock:
    // the new access token is then already in the shared localStorage.
    const latest = localStorage.getItem(set.tokenKey)
    if (latest && latest !== before && !expiresSoon(latest)) return latest
    const marker = localStorage.getItem(set.refreshKey)
    if (!marker) return null
    // A session from before the cookie change still has the real token in
    // localStorage: send it once, and the server moves it into a cookie.
    const legacy = marker !== COOKIE_SESSION ? marker : null
    try {
      const json = await graphql(
        `mutation RefreshToken($refreshToken: String, $role: String) {
          refreshToken(refreshToken: $refreshToken, role: $role) { token }
        }`,
        { refreshToken: legacy, role: set.role },
      )
      const data = json.data?.refreshToken
      if (!data?.token) {
        // Only end the session when the server rejected the token; a
        // temporary problem keeps it for the next try.
        if (sessionIsOver(json.errors)) clearSession(set)
        return null
      }
      startSession(set, data.token)
      return data.token as string
    } catch {
      // Network problem: keep the tokens and try again on the next request.
      return null
    }
  })

  inFlight.set(set.refreshKey, run)
  run.finally(() => inFlight.delete(set.refreshKey))
  return run
}

export function clearSession(set: TokenSet) {
  localStorage.removeItem(set.tokenKey)
  localStorage.removeItem(set.refreshKey)
  window.dispatchEvent(new CustomEvent(SESSION_ENDED_EVENT, { detail: set.role }))
}

/**
 * Logs out on this device: tells the server to revoke the refresh token, then
 * removes both tokens locally. Local tokens are removed even if the server
 * can't be reached, so the user is never left half logged in.
 */
export async function logoutSession(set: TokenSet): Promise<void> {
  const marker = localStorage.getItem(set.refreshKey)
  clearSession(set)
  if (!marker) return
  try {
    // The server revokes the cookie's token and deletes the cookie.
    await graphql(
      `mutation Logout($refreshToken: String, $role: String) { logout(refreshToken: $refreshToken, role: $role) }`,
      { refreshToken: marker !== COOKIE_SESSION ? marker : null, role: set.role },
    )
  } catch {
    // Best effort: the token still expires on its own.
  }
}
