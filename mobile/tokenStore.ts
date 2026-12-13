import AsyncStorage from '@react-native-async-storage/async-storage'

/** Where login tokens are kept on the device. */
export const tokenStore = {
  get: (key: string) => AsyncStorage.getItem(key),
  set: (key: string, value: string) => AsyncStorage.setItem(key, value),
  remove: (key: string) => AsyncStorage.removeItem(key),
}
