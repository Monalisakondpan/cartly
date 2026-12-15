import { GRAPHQL_URL } from './config'
import { tokenStore } from './tokenStore'

export type Role = 'owner' | 'customer' | 'admin'

/** Storage keys of each role's access and refresh token. */
export const SESSION_KEYS: Record<Role, { token: string; refresh: string }> = {
  owner: { token: 'token', refresh: 'refreshToken' },
  customer: { token: 'customerToken', refresh: 'customerRefreshToken' },
  admin: { token: 'adminToken', refresh: 'adminRefreshToken' },
}

// Refresh this long before the access token expires, so a request never
// leaves with a token that dies on the way.
const EXPIRY_BUFFER_MS = 60 * 1000

function decodePayload(jwt: string): Record<string, unknown> | null {
  try {
    const part = jwt.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const padded = part + '='.repeat((4 - (part.length % 4)) % 4)
    return JSON.parse(atob(padded))
  } catch {
    return null
  }
}

/** The role a token was issued for, read from its (unverified) payload. */
export function roleOfToken(jwt: string): Role | null {
  const role = decodePayload(jwt)?.role
  return role === 'owner' || role === 'customer' || role === 'admin' ? role : null
}

export function isExpiringSoon(jwt: string, now = Date.now()): boolean {
  const exp = decodePayload(jwt)?.exp
  if (typeof exp !== 'number') return true
  return now + EXPIRY_BUFFER_MS >= exp * 1000
}

async function graphql(query: string, variables: Record<string, unknown>) {
  const res = await fetch(GRAPHQL_URL, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ query, variables }),
  })
  return res.json()
}

/** Saves both tokens after a login or registration. */
export async function saveSession(role: Role, token: string, refreshToken: string) {
  await tokenStore.set(SESSION_KEYS[role].token, token)
  await tokenStore.set(SESSION_KEYS[role].refresh, refreshToken)
}

export async function clearSession(role: Role) {
  await tokenStore.remove(SESSION_KEYS[role].token)
  await tokenStore.remove(SESSION_KEYS[role].refresh)
}

// One refresh at a time per role: refresh tokens are single-use, and a
// second refresh with the same token would look like theft to the server
// and end every session of the account.
const inFlight = new Map<Role, Promise<string | null>>()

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


/**
 * Trades the refresh token for a new access token and a new refresh token.
 * Returns the new access token, or null when the session is over (both
 * tokens are then removed). A network error keeps the tokens.
 */
export function refreshSession(role: Role): Promise<string | null> {
  const pending = inFlight.get(role)
  if (pending) return pending
  const run = (async () => {
    const refreshToken = await tokenStore.get(SESSION_KEYS[role].refresh)
    if (!refreshToken) return null
    try {
      const json = await graphql(
        `mutation RefreshToken($refreshToken: String) {
          refreshToken(refreshToken: $refreshToken) { token refreshToken }
        }`,
        { refreshToken },
      )
      const data = json.data?.refreshToken
      if (!data?.token || !data?.refreshToken) {
        // Only end the session when the server rejected the token; a
        // temporary problem (busy, rate limited) keeps it for the next try.
        if (sessionIsOver(json.errors)) await clearSession(role)
        return null
      }
      await saveSession(role, data.token, data.refreshToken)
      return data.token as string
    } catch {
      return null
    }
  })()
  inFlight.set(role, run)
  run.finally(() => inFlight.delete(role))
  return run
}

/** The role's access token, refreshed first if it is about to expire. */
export async function getValidToken(role: Role): Promise<string | null> {
  const token = await tokenStore.get(SESSION_KEYS[role].token)
  if (!token) return null
  if (!isExpiringSoon(token)) return token
  return (await refreshSession(role)) ?? (await tokenStore.get(SESSION_KEYS[role].token))
}

/**
 * Logs out on this device: removes both tokens, then asks the server to
 * revoke the refresh token. Local tokens go even if the server can't be
 * reached, so the user is never left half logged in.
 */
export async function logoutSession(role: Role): Promise<void> {
  const refreshToken = await tokenStore.get(SESSION_KEYS[role].refresh)
  await clearSession(role)
  if (!refreshToken) return
  try {
    await graphql('mutation Logout($refreshToken: String) { logout(refreshToken: $refreshToken) }', { refreshToken })
  } catch {
    // Best effort: the token still expires on its own.
  }
}
