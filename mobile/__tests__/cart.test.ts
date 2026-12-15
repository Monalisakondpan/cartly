import { describe, it, expect } from 'vitest'
import { addToCart, cartTotalCents, formatAmount, formatMoney, MAX_QUANTITY, normalizeQuantity, parseCart, reconcileCart } from '../cart'

const mug = { id: '5', name: 'Mug', price: 19.99, stock: 3 }

describe('cart', () => {
  it('formats server totals with two decimals', () => {
    expect(formatAmount(75.9)).toBe('$75.90')
    expect(formatAmount('12')).toBe('$12.00')
    expect(formatAmount(0.1 + 0.2)).toBe('$0.30')
    expect(formatAmount('abc')).toBe('—')
  })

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

describe('reconcileCart', () => {
  it('updates prices, caps quantities and removes what is gone or sold out', () => {
    const cart = [
      { id: '1', name: 'Mug', price: 10, quantity: 2 },
      { id: '2', name: 'Plate', price: 5, quantity: 1 },
      { id: '3', name: 'Bowl', price: 7, quantity: 1 },
    ]
    const { items, notes } = reconcileCart(cart, [
      { id: '1', name: 'Mug', price: 12.5, stockQuantity: 1 },
      { id: '3', name: 'Bowl', price: 7, stockQuantity: 0 },
    ])
    expect(items).toEqual([{ id: '1', name: 'Mug', price: 12.5, quantity: 1, stock: 1 }])
    expect(notes).toEqual([
      'Only 1 of Mug left: your quantity was lowered to 1.',
      'The price of Mug changed from $10.00 to $12.50.',
      'Plate is no longer for sale and was removed from your cart.',
      'Bowl is sold out and was removed from your cart.',
    ])
  })

  it('leaves an up-to-date cart unchanged', () => {
    const cart = [{ id: '1', name: 'Mug', price: 10, quantity: 2 }]
    expect(reconcileCart(cart, [{ id: '1', name: 'Mug', price: 10, stockQuantity: 9 }]).notes).toEqual([])
  })
})
