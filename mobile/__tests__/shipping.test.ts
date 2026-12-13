import { describe, it, expect } from 'vitest'
import { addressError, addressLines, cleanAddress, emptyAddress } from '../shipping'

const valid = {
  fullName: ' Asha Rao ',
  phone: '+91 98765 43210',
  line1: '12 MG Road',
  line2: '  ',
  city: 'Bengaluru',
  postalCode: ' sw1a 1aa ',
  country: 'India',
}

describe('shipping address', () => {
  it('accepts a complete address and cleans it for sending', () => {
    expect(addressError(valid)).toBeNull()
    expect(cleanAddress(valid)).toMatchObject({ fullName: 'Asha Rao', line2: null, postalCode: 'SW1A 1AA' })
  })

  it('names the first missing or invalid field, like the server does', () => {
    expect(addressError(emptyAddress())).toBe('Recipient name is required')
    expect(addressError({ ...valid, city: ' ' })).toBe('City is required')
    expect(addressError({ ...valid, phone: '123' })).toMatch(/phone number/)
    expect(addressError({ ...valid, phone: 'call me' })).toMatch(/phone number/)
    expect(addressError({ ...valid, postalCode: '<b>' })).toMatch(/Postal code/)
    expect(addressError({ ...valid, line1: 'x'.repeat(201) })).toBe('Address line 1 must be 200 characters or fewer')
  })

  it('formats the address for order cards without blank lines', () => {
    expect(addressLines(cleanAddress(valid))).toEqual([
      'Asha Rao',
      '12 MG Road',
      'Bengaluru SW1A 1AA',
      'India',
      'Phone: +91 98765 43210',
    ])
  })
})
