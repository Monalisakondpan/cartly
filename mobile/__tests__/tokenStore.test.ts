import { describe, it, expect, vi, beforeEach } from 'vitest'

const plain = new Map<string, string>()
const keychain = new Map<string, string>()
vi.mock('react-native', () => ({ Platform: { OS: 'ios' } }))
vi.mock('@react-native-async-storage/async-storage', () => ({
  default: {
    getItem: async (k: string) => plain.get(k) ?? null,
    setItem: async (k: string, v: string) => void plain.set(k, v),
    removeItem: async (k: string) => void plain.delete(k),
  },
}))
vi.mock('expo-secure-store', () => ({
  getItemAsync: async (k: string) => keychain.get(k) ?? null,
  setItemAsync: async (k: string, v: string) => void keychain.set(k, v),
  deleteItemAsync: async (k: string) => void keychain.delete(k),
}))

import { tokenStore } from '../tokenStore'

describe('tokenStore on a phone', () => {
  beforeEach(() => {
    plain.clear()
    keychain.clear()
  })

  it('keeps tokens in the keychain, never in plain storage', async () => {
    await tokenStore.set('refreshToken', 'secret')
    expect(keychain.get('refreshToken')).toBe('secret')
    expect(plain.size).toBe(0)
    expect(await tokenStore.get('refreshToken')).toBe('secret')
  })

  it('moves a token saved by an older app version into the keychain', async () => {
    plain.set('token', 'old')
    expect(await tokenStore.get('token')).toBe('old')
    expect(keychain.get('token')).toBe('old')
    expect(plain.has('token')).toBe(false)
  })

  it('remove deletes both copies', async () => {
    plain.set('token', 'a')
    keychain.set('token', 'b')
    await tokenStore.remove('token')
    expect(plain.size + keychain.size).toBe(0)
  })
})
