import { describe, it, expect, beforeEach } from 'vitest'
import { readCart, normalizeQuantity, cartTotalCents, formatMoney, orderItems, MAX_QUANTITY, addToCart, cartCount, orderKeyFor, clearOrderKey, reconcileCart } from './cartUtils'

describe('normalizeQuantity', () => {
  it('keeps whole numbers in range', () => {
    expect(normalizeQuantity(3)).toBe(3)
    expect(normalizeQuantity('7')).toBe(7)
  })
  it('never allows zero, negatives, decimals or empty input', () => {
    expect(normalizeQuantity(0)).toBe(1)
    expect(normalizeQuantity(-5)).toBe(1)
    expect(normalizeQuantity('')).toBe(1)
    expect(normalizeQuantity('abc')).toBe(1)
    expect(normalizeQuantity(2.7)).toBe(2)
  })
  it('caps at the server limit', () => {
    expect(normalizeQuantity(99999)).toBe(MAX_QUANTITY)
  })
})

describe('totals', () => {
  it('adds money exactly', () => {
    const items = [
      { id: '1', name: 'a', price: 0.1, quantity: 1 },
      { id: '2', name: 'b', price: 0.2, quantity: 1 },
      { id: '3', name: 'c', price: 19.99, quantity: 3 },
    ]
    expect(formatMoney(cartTotalCents(items))).toBe('60.27')
  })
})

describe('readCart', () => {
  beforeEach(() => localStorage.clear())

  it('survives corrupted storage', () => {
    localStorage.setItem('cart_x', '{not json')
    expect(readCart('cart_x')).toEqual([])
    localStorage.setItem('cart_x', '"a string"')
    expect(readCart('cart_x')).toEqual([])
  })

  it('drops malformed items and fixes bad quantities', () => {
    localStorage.setItem('cart_x', JSON.stringify([
      { id: '1', name: 'Mug', price: 12.5, quantity: -3 },
      { id: '2', name: 'Bad price', price: 'free', quantity: 1 },
      null,
    ]))
    expect(readCart('cart_x')).toEqual([{ id: '1', name: 'Mug', price: 12.5, quantity: 1 }])
  })
})

describe('orderItems', () => {
  it('sends only product IDs and valid quantities', () => {
    expect(orderItems([{ id: '9', name: 'x', price: 1, quantity: 0 }])).toEqual([{ productId: '9', quantity: 1 }])
  })
})

describe('addToCart', () => {
  const mug = { id: '7', name: 'Mug', price: 12.5, imageUrl: null, stockQuantity: 3 }
  beforeEach(() => localStorage.clear())

  it('never puts more in the cart than is in stock, counting what is already there', () => {
    expect(addToCart('cart_s', mug, 2)).toEqual({ added: 2, inCart: 2 })
    expect(addToCart('cart_s', mug, 2)).toEqual({ added: 1, inCart: 3 })
    expect(addToCart('cart_s', mug, 1)).toEqual({ added: 0, inCart: 3 })
    expect(cartCount('cart_s')).toBe(3)
  })

  it('adds nothing when out of stock', () => {
    expect(addToCart('cart_s', { ...mug, stockQuantity: 0 }, 1)).toEqual({ added: 0, inCart: 0 })
    expect(localStorage.getItem('cart_s')).toBeNull()
  })

  it('replaces a damaged saved cart instead of crashing', () => {
    localStorage.setItem('cart_s', '{not json')
    expect(cartCount('cart_s')).toBe(0)
    expect(addToCart('cart_s', mug, 1)).toEqual({ added: 1, inCart: 1 })
  })
})

describe('orderKeyFor', () => {
  const a = { id: '1', name: 'A', price: 1, quantity: 2 }
  const b = { id: '2', name: 'B', price: 1, quantity: 1 }
  beforeEach(() => sessionStorage.clear())

  it('reuses the key for the same cart, in any order', () => {
    const k = orderKeyFor('cart_s', [a, b])
    expect(orderKeyFor('cart_s', [b, a])).toBe(k)
  })

  it('gives a changed cart a new key', () => {
    const k = orderKeyFor('cart_s', [a, b])
    expect(orderKeyFor('cart_s', [{ ...a, quantity: 3 }, b])).not.toBe(k)
  })

  it('starts fresh after an order is placed', () => {
    const k = orderKeyFor('cart_s', [a])
    clearOrderKey('cart_s')
    expect(orderKeyFor('cart_s', [a])).not.toBe(k)
  })
})

describe('reconcileCart', () => {
  const cart = [
    { id: '1', name: 'Mug', price: 10, quantity: 2 },
    { id: '2', name: 'Plate', price: 5, quantity: 1 },
    { id: '3', name: 'Bowl', price: 7, quantity: 1 },
  ]

  it('keeps an unchanged cart as it is, with no notes', () => {
    const fresh = cart.map((i) => ({ id: i.id, name: i.name, price: i.price, stockQuantity: 9 }))
    expect(reconcileCart(cart, fresh)).toEqual({ items: cart, notes: [] })
  })

  it('updates prices, caps quantities and removes what is gone or sold out', () => {
    const { items, notes } = reconcileCart(cart, [
      { id: '1', name: 'Mug', price: 12.5, stockQuantity: 1 },
      { id: '3', name: 'Bowl', price: 7, stockQuantity: 0 },
    ])
    expect(items).toEqual([{ id: '1', name: 'Mug', price: 12.5, quantity: 1 }])
    expect(notes).toEqual([
      'Only 1 of Mug left: your quantity was lowered to 1.',
      'The price of Mug changed from $10.00 to $12.50.',
      'Plate is no longer for sale and was removed from your cart.',
      'Bowl is sold out and was removed from your cart.',
    ])
  })
})

describe('randomId', () => {
  it('makes a v4 UUID even where crypto.randomUUID is missing (plain HTTP pages)', async () => {
    const { randomId } = await import('./cartUtils')
    const original = crypto.randomUUID
    try {
      Object.defineProperty(crypto, 'randomUUID', { value: undefined, configurable: true })
      const a = randomId()
      const b = randomId()
      expect(a).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
      expect(a).not.toBe(b)
    } finally {
      Object.defineProperty(crypto, 'randomUUID', { value: original, configurable: true })
    }
  })
})
