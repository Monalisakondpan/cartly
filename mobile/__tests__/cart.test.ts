import { describe, it, expect } from 'vitest'
import { addToCart, cartTotalCents, formatMoney, MAX_QUANTITY, normalizeQuantity, parseCart } from '../cart'

const mug = { id: '5', name: 'Mug', price: 19.99, stock: 3 }

describe('cart', () => {
  it('turns typed quantities into whole numbers from 1 to the limit', () => {
    expect(normalizeQuantity('-5')).toBe(1)
    expect(normalizeQuantity('0')).toBe(1)
    expect(normalizeQuantity('2.7')).toBe(2)
    expect(normalizeQuantity('abc')).toBe(1)
    expect(normalizeQuantity('99999')).toBe(MAX_QUANTITY)
    expect(normalizeQuantity('10', 3)).toBe(3)
  })

  it('never adds more than is in stock', () => {
    let cart = addToCart([], mug, 2)
    cart = addToCart(cart, mug, 2)
    expect(cart).toHaveLength(1)
    expect(cart[0].quantity).toBe(3)
  })

  it('totals in exact cents', () => {
    expect(formatMoney(cartTotalCents([{ ...mug, quantity: 3 }]))).toBe('$59.97')
  })

  it('survives a corrupted saved cart', () => {
    expect(parseCart('not json')).toEqual([])
    expect(parseCart('{"a":1}')).toEqual([])
    expect(parseCart(JSON.stringify([{ id: '1', price: 2, quantity: -4 }, { bad: true }]))).toEqual([
      { id: '1', price: 2, quantity: 1 },
    ])
  })
})
