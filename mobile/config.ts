import Constants from 'expo-constants'
import { resolveApiBaseUrl, resolveImageUrl } from './apiUrl'

// Set EXPO_PUBLIC_API_URL in mobile/.env (see .env.example) or leave it
// empty in development to use the computer running `npx expo start`.
export const API_BASE_URL = resolveApiBaseUrl({
  envUrl: process.env.EXPO_PUBLIC_API_URL,
  hostUri: Constants.expoConfig?.hostUri,
  isDev: __DEV__,
  apiPort: process.env.EXPO_PUBLIC_API_PORT,
})

if (!__DEV__ && !API_BASE_URL.startsWith('https://')) {
  // Release builds block plain HTTP on Android and iOS, and tokens must not
  // travel unencrypted.
  console.warn(`Cartly API address ${API_BASE_URL} is not HTTPS`)
}

export const GRAPHQL_URL = `${API_BASE_URL}/query`
export const UPLOAD_URL = `${API_BASE_URL}/upload`

/** Use for every product image shown in the app. */
export const imageUri = (url: string | null | undefined) => resolveImageUrl(url, API_BASE_URL, __DEV__)
