import { describe, it, expect } from 'vitest'
import { resolveApiBaseUrl, resolveImageUrl } from '../apiUrl'

describe('API address', () => {
  it('uses EXPO_PUBLIC_API_URL first', () => {
    expect(resolveApiBaseUrl({ envUrl: 'https://api.cartly.dev/', hostUri: '10.0.0.2:8081', isDev: true })).toBe('https://api.cartly.dev')
  })
  it('in development, uses the computer running Expo', () => {
    expect(resolveApiBaseUrl({ hostUri: '192.168.1.5:8081', isDev: true })).toBe('http://192.168.1.5:8080')
    expect(resolveApiBaseUrl({ hostUri: '192.168.1.5:8081/--/x', isDev: true, apiPort: '8090' })).toBe('http://192.168.1.5:8090')
  })
  it('refuses to guess in a release build', () => {
    expect(() => resolveApiBaseUrl({ hostUri: '192.168.1.5:8081', isDev: false })).toThrow(/EXPO_PUBLIC_API_URL/)
  })
})

describe('image links', () => {
  const api = 'http://192.168.1.5:8080'
  it('points localhost images at the API in development', () => {
    expect(resolveImageUrl('http://localhost:8080/uploads/a.png', api, true)).toBe('http://192.168.1.5:8080/uploads/a.png')
    expect(resolveImageUrl('http://127.0.0.1/uploads/a.png', api, true)).toBe('http://192.168.1.5:8080/uploads/a.png')
  })
  it('leaves other links and release builds alone', () => {
    expect(resolveImageUrl('https://cdn.cartly.dev/uploads/a.png', api, true)).toBe('https://cdn.cartly.dev/uploads/a.png')
    expect(resolveImageUrl('http://localhost:8080/uploads/a.png', api, false)).toBe('http://localhost:8080/uploads/a.png')
    expect(resolveImageUrl(null, api, true)).toBeUndefined()
    expect(resolveImageUrl('http://localhost.evil.com/uploads/a.png', api, true)).toBe('http://localhost.evil.com/uploads/a.png')
  })
})
