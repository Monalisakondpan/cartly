import { describe, it, expect } from 'vitest'
import { canMoveTo, statusChoices } from '../orderStatus'
import { orderItemName } from '../orderStatus'

describe('order status choices', () => {
  it('offers only moves the server accepts', () => {
    expect(statusChoices('pending')).toEqual(['pending', 'paid', 'cancelled'])
    expect(statusChoices('paid')).toEqual(['paid', 'shipped', 'cancelled'])
    expect(statusChoices('shipped')).toEqual(['shipped', 'delivered'])
    expect(statusChoices('delivered')).toEqual(['delivered'])
    expect(statusChoices('cancelled')).toEqual(['cancelled'])
  })
  it('never goes backwards or cancels a shipped order', () => {
    expect(canMoveTo('shipped', 'pending')).toBe(false)
    expect(canMoveTo('shipped', 'cancelled')).toBe(false)
    expect(canMoveTo('paid', 'pending')).toBe(false)
    expect(canMoveTo('pending', 'paid')).toBe(true)
  })
})

describe('orderItemName', () => {
  it('shows the product name, or says the product is gone', () => {
    expect(orderItemName({ productId: '12', productName: 'Ceramic Mug' })).toBe('Ceramic Mug')
    expect(orderItemName({ productId: '12', productName: null })).toBe('Product #12 (no longer listed)')
    expect(orderItemName({ productId: '12', productName: '  ' })).toBe('Product #12 (no longer listed)')
  })
})
