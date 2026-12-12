import { API_URL } from './config'

export type TokenSet = {
  tokenKey: string
  refreshKey: string
}

export const OWNER_SESSION: TokenSet = { tokenKey: 'token', refreshKey: 'refreshToken' }
export const CUSTOMER_SESSION: TokenSet = { tokenKey: 'customerToken', refreshKey: 'customerRefreshToken' }
export const ADMIN_SESSION: TokenSet = { tokenKey: 'adminToken', refreshKey: 'adminRefreshToken' }
export const TOKEN_SETS: TokenSet[] = [OWNER_SESSION, CUSTOMER_SESSION, ADMIN_SESSION]

async function graphql(query: string, variables: Record<string, unknown>) {
  const res = await fetch(`${API_URL}/query`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ query, variables }),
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
 * Exchanges the stored refresh token for a new access token and a new refresh
 * token (rotation). Returns the new access token, or null if the session is
 * over, in which case both tokens are removed.
 */
export function refreshSession(set: TokenSet): Promise<string | null> {
  const pending = inFlight.get(set.refreshKey)
  if (pending) return pending

  const run = (async () => {
    const refreshValue = localStorage.getItem(set.refreshKey)
    if (!refreshValue) return null
    try {
      const json = await graphql(
        `mutation RefreshToken($refreshToken: String!) {
          refreshToken(refreshToken: $refreshToken) { token refreshToken }
        }`,
        { refreshToken: refreshValue },
      )
      const data = json.data?.refreshToken
      if (json.errors || !data?.token || !data?.refreshToken) {
        // The server rejected the token: this session is over.
        clearSession(set)
        return null
      }
      localStorage.setItem(set.tokenKey, data.token)
      localStorage.setItem(set.refreshKey, data.refreshToken)
      return data.token as string
    } catch {
      // Network problem: keep the tokens and try again on the next request.
      return null
    }
  })()

  inFlight.set(set.refreshKey, run)
  run.finally(() => inFlight.delete(set.refreshKey))
  return run
}

export function clearSession(set: TokenSet) {
  localStorage.removeItem(set.tokenKey)
  localStorage.removeItem(set.refreshKey)
}

/**
 * Logs out on this device: tells the server to revoke the refresh token, then
 * removes both tokens locally. Local tokens are removed even if the server
 * can't be reached, so the user is never left half logged in.
 */
export async function logoutSession(set: TokenSet): Promise<void> {
  const refreshValue = localStorage.getItem(set.refreshKey)
  clearSession(set)
  if (!refreshValue) return
  try {
    await graphql(
      `mutation Logout($refreshToken: String!) { logout(refreshToken: $refreshToken) }`,
      { refreshToken: refreshValue },
    )
  } catch {
    // Best effort: the token still expires on its own.
  }
}
