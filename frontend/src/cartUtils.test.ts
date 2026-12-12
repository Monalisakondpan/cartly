import { describe, it, expect, beforeEach } from 'vitest'
import { readCart, normalizeQuantity, cartTotalCents, formatMoney, orderItems, MAX_QUANTITY } from './cartUtils'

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
