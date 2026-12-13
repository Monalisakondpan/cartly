import { describe, it, expect, vi, beforeEach } from 'vitest'

const mem = new Map<string, string>()
vi.mock('@react-native-async-storage/async-storage', () => ({
  default: {
    getItem: async (k: string) => mem.get(k) ?? null,
    setItem: async (k: string, v: string) => void mem.set(k, v),
    removeItem: async (k: string) => void mem.delete(k),
  },
}))

import { cartFingerprint, clearOrderKey, orderKeyFor } from '../checkoutKey'

describe('checkout idempotency key', () => {
  beforeEach(() => mem.clear())

  it('gives the same cart the same key on every tap and retry', async () => {
    const cart = [{ id: '5', quantity: 2 }]
    const a = await orderKeyFor('demo', cart)
    const b = await orderKeyFor('demo', [{ id: '5', quantity: 2 }])
    expect(a).toBe(b)
  })

  it('makes a new key when the cart changes or after an order', async () => {
    const first = await orderKeyFor('demo', [{ id: '5', quantity: 2 }])
    expect(await orderKeyFor('demo', [{ id: '5', quantity: 3 }])).not.toBe(first)
    const current = await orderKeyFor('demo', [{ id: '5', quantity: 3 }])
    await clearOrderKey('demo')
    expect(await orderKeyFor('demo', [{ id: '5', quantity: 3 }])).not.toBe(current)
  })

  it('ignores item order and keeps stores separate', async () => {
    expect(cartFingerprint([{ id: '2', quantity: 1 }, { id: '1', quantity: 4 }])).toBe(
      cartFingerprint([{ id: '1', quantity: 4 }, { id: '2', quantity: 1 }]),
    )
    const cart = [{ id: '1', quantity: 1 }]
    expect(await orderKeyFor('a', cart)).not.toBe(await orderKeyFor('b', cart))
  })
})
