import AsyncStorage from '@react-native-async-storage/async-storage'
import { GRAPHQL_URL } from './config'

/**
 * Logs out on this device: revokes the refresh token on the server, then
 * removes both tokens. Local tokens are removed even if the server can't be
 * reached, so the user is never left half logged in.
 */
export async function logoutSession(tokenKey: string, refreshKey: string): Promise<void> {
  const refreshToken = await AsyncStorage.getItem(refreshKey)
  await AsyncStorage.multiRemove([tokenKey, refreshKey])
  if (!refreshToken) return
  try {
    await fetch(GRAPHQL_URL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        query: 'mutation Logout($refreshToken: String!) { logout(refreshToken: $refreshToken) }',
        variables: { refreshToken },
      }),
    })
  } catch {
    // Best effort: the token still expires on its own.
  }
}
