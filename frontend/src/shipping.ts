// Delivery address: the same rules the server applies (graph/shipping.go),
// so the buyer sees a mistake before the order is sent.

export type ShippingAddress = {
  fullName: string
  phone: string
  line1: string
  line2?: string | null
  city: string
  postalCode: string
  country: string
}

export const emptyAddress = (): ShippingAddress => ({
  fullName: '',
  phone: '',
  line1: '',
  line2: '',
  city: '',
  postalCode: '',
  country: '',
})

const PHONE = /^\+?[0-9][0-9 ()-]{5,18}[0-9]$/
const POSTAL = /^[A-Za-z0-9][A-Za-z0-9 -]{1,10}[A-Za-z0-9]$/

/** Trimmed copy of the address, ready to send. Blank line 2 becomes null. */
export function cleanAddress(a: ShippingAddress): ShippingAddress {
  const line2 = (a.line2 ?? '').trim()
  return {
    fullName: a.fullName.trim(),
    phone: a.phone.trim(),
    line1: a.line1.trim(),
    line2: line2 === '' ? null : line2,
    city: a.city.trim(),
    postalCode: a.postalCode.trim().toUpperCase(),
    country: a.country.trim(),
  }
}

/** The first problem with the address, or null when it can be sent. */
export function addressError(a: ShippingAddress): string | null {
  const c = cleanAddress(a)
  const required: [string, string, number][] = [
    ['Recipient name', c.fullName, 100],
    ['Address line 1', c.line1, 200],
    ['City', c.city, 100],
    ['Country', c.country, 100],
  ]
  for (const [label, value, max] of required) {
    if (value === '') return `${label} is required`
    if ([...value].length > max) return `${label} must be ${max} characters or fewer`
  }
  if (c.line2 && [...c.line2].length > 200) return 'Address line 2 must be 200 characters or fewer'
  if (!PHONE.test(c.phone)) return 'Enter a phone number of 7-20 digits, e.g. +91 98765 43210'
  if (!POSTAL.test(c.postalCode)) return 'Postal code must be 3-12 letters, digits, spaces or hyphens'
  return null
}

/** The address as display lines, e.g. for an order card. */
export function addressLines(a: ShippingAddress): string[] {
  return [
    a.fullName,
    a.line1,
    a.line2 ?? '',
    `${a.city} ${a.postalCode}`,
    a.country,
    `Phone: ${a.phone}`,
  ].filter((l) => l.trim() !== '')
}
