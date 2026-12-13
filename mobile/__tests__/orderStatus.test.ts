import { describe, it, expect } from 'vitest'
import { canMoveTo, statusChoices } from '../orderStatus'

describe('order status choices', () => {
  it('offers only moves the server accepts', () => {
    expect(statusChoices('pending')).toEqual(['pending', 'paid', 'cancelled'])
    expect(statusChoices('paid')).toEqual(['paid', 'shipped', 'cancelled'])
    expect(statusChoices('shipped')).toEqual(['shipped'])
    expect(statusChoices('cancelled')).toEqual(['cancelled'])
  })
  it('never goes backwards or cancels a shipped order', () => {
    expect(canMoveTo('shipped', 'pending')).toBe(false)
    expect(canMoveTo('shipped', 'cancelled')).toBe(false)
    expect(canMoveTo('paid', 'pending')).toBe(false)
    expect(canMoveTo('pending', 'paid')).toBe(true)
  })
})
