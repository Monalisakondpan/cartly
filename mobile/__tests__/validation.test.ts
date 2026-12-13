import { describe, it, expect } from 'vitest'
import { priceError, productFormError, slugError, slugify, stockError, weightError, changePasswordError } from '../validation'

const ok = { name: 'Mug', slug: 'mug', price: '19.99', stockQuantity: '5', weightGrams: '', description: '' }

describe('product form checks', () => {
  it('accepts a valid product', () => expect(productFormError(ok)).toBeNull())
  it('catches what used to be sent as NaN', () => {
    expect(priceError('abc')).toMatch(/number/)
    expect(priceError('19.999')).toMatch(/2 decimals/)
    expect(priceError('0')).toMatch(/greater than 0/)
    expect(stockError('-1')).toMatch(/whole number/)
    expect(stockError('2.5')).toMatch(/whole number/)
    expect(weightError('heavy')).toMatch(/grams/)
    expect(weightError('')).toBeNull()
  })
  it('checks name and slug like the server', () => {
    expect(productFormError({ ...ok, name: '   ' })).toMatch(/Name is required/)
    expect(slugError('My Mug')).toMatch(/Lowercase/)
    expect(slugError('a--b')).not.toBeNull()
    expect(slugify('Summer Sale!')).toBe('summer-sale')
    expect(slugify('Café & Tea')).toBe('cafe-tea')
  })
})

describe('changePasswordError', () => {
  it('needs the current password, a strong new one and a matching confirmation', () => {
    expect(changePasswordError('', 'New#Pass2026', 'New#Pass2026')).toBe('Enter your current password.')
    expect(changePasswordError('Old#Pass1', 'short', 'short')).toBe('Password must be at least 8 characters.')
    expect(changePasswordError('Old#Pass1', 'newpass#2026', 'newpass#2026')).toBe('Password must contain an uppercase letter.')
    expect(changePasswordError('Old#Pass1', 'New#Pass2026', 'New#Pass2027')).toBe('The new passwords do not match.')
    expect(changePasswordError('Old#Pass1', 'New#Pass2026', 'New#Pass2026')).toBeNull()
  })
})
