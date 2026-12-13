import AsyncStorage from '@react-native-async-storage/async-storage'
import * as SecureStore from 'expo-secure-store'
import { Platform } from 'react-native'

/**
 * Where login tokens are kept. On phones they go into the encrypted system
 * keychain (iOS Keychain / Android Keystore) through expo-secure-store.
 * AsyncStorage is plain, unencrypted storage: a 30-day refresh token kept
 * there could be read from a rooted phone or a device backup.
 * The web build has no keychain and keeps using AsyncStorage.
 */
const secure = Platform.OS !== 'web'

export const tokenStore = {
  async get(key: string): Promise<string | null> {
    if (!secure) return AsyncStorage.getItem(key)
    const value = await SecureStore.getItemAsync(key)
    if (value !== null) return value
    // Tokens saved by an older version of the app: move them into the
    // keychain and delete the plain copy.
    const legacy = await AsyncStorage.getItem(key)
    if (legacy !== null) {
      await SecureStore.setItemAsync(key, legacy)
      await AsyncStorage.removeItem(key)
    }
    return legacy
  },
  async set(key: string, value: string): Promise<void> {
    if (!secure) return AsyncStorage.setItem(key, value)
    await SecureStore.setItemAsync(key, value)
  },
  async remove(key: string): Promise<void> {
    await AsyncStorage.removeItem(key)
    if (secure) await SecureStore.deleteItemAsync(key)
  },
}
