// Cart helpers shared by the cart and checkout pages. Amounts are added up
// in whole cents so totals match the server exactly (0.1 + 0.2 in floats
// is 0.30000000000000004).

export type CartItem = {
  id: string
  name: string
  price: number
  quantity: number
  imageUrl?: string | null
}

// Same limit as the server (MaxLineQuantity).
export const MAX_QUANTITY = 1000

/** Reads a cart from localStorage, dropping anything malformed instead of
 *  crashing the page when the stored value was edited or corrupted. */
export function readCart(key: string): CartItem[] {
  let raw: unknown
  try {
    raw = JSON.parse(localStorage.getItem(key) || '[]')
  } catch {
    return []
  }
  if (!Array.isArray(raw)) return []
  return raw
    .filter(
      (i): i is CartItem =>
        i && typeof i.id === 'string' && typeof i.name === 'string' &&
        typeof i.price === 'number' && Number.isFinite(i.price) && i.price >= 0,
    )
    .map((i) => ({ ...i, quantity: normalizeQuantity(i.quantity) }))
}

/** Whole number between 1 and MAX_QUANTITY; empty or invalid input becomes 1. */
export function normalizeQuantity(value: unknown): number {
  const n = Math.floor(Number(value))
  if (!Number.isFinite(n) || n < 1) return 1
  return Math.min(n, MAX_QUANTITY)
}

export function toCents(amount: number): number {
  return Math.round(amount * 100)
}

export function cartTotalCents(items: CartItem[]): number {
  return items.reduce((sum, i) => sum + toCents(i.price) * i.quantity, 0)
}

export function formatMoney(cents: number): string {
  return (cents / 100).toFixed(2)
}

export function orderItems(items: CartItem[]) {
  return items.map((i) => ({ productId: i.id, quantity: normalizeQuantity(i.quantity) }))
}

/** Checks a price typed into the product form. Returns an error message,
 *  or null when it is valid. Matches the server: above 0, at most 2 decimals. */
export function priceError(text: string): string | null {
  if (!/^\d+(\.\d{1,2})?$/.test(text.trim())) return 'Price must be a number with at most 2 decimals, e.g. 19.99'
  const value = Number(text)
  if (value <= 0) return 'Price must be greater than 0'
  if (value > 99999999.99) return 'Price is too large'
  return null
}

/** Checks a stock quantity: a whole number from 0 to 1,000,000. */
export function stockError(text: string): string | null {
  if (!/^\d+$/.test(text.trim())) return 'Stock must be a whole number (0 or more)'
  if (Number(text) > 1_000_000) return 'Stock must be at most 1,000,000'
  return null
}
