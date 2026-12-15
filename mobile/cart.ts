// Cart rules shared by the product, cart and checkout screens. Quantities
// match what the server accepts (whole numbers 1-1000, and not more than
// is in stock), so a typo can't produce a rejected order.

export const MAX_QUANTITY = 1000

export type CartItem = {
  id: string
  name: string
  price: number
  imageUrl?: string | null
  quantity: number
  /** Stock when the item was added; used to cap the quantity. */
  stock?: number
}

/** The highest quantity allowed for an item. */
export function maxQuantity(item: { stock?: number }): number {
  return typeof item.stock === 'number' && item.stock >= 1 ? Math.min(item.stock, MAX_QUANTITY) : MAX_QUANTITY
}

/** Turns typed text into a valid quantity: a whole number from 1 to max. */
export function normalizeQuantity(text: string | number, max = MAX_QUANTITY): number {
  const n = Math.floor(Number(String(text).trim()))
  if (!Number.isFinite(n) || n < 1) return 1
  return Math.min(n, max)
}

/** Reads a saved cart, dropping anything malformed. */
export function parseCart(raw: string | null): CartItem[] {
  if (!raw) return []
  try {
    const data = JSON.parse(raw)
    if (!Array.isArray(data)) return []
    return data
      .filter((i) => i && typeof i.id === 'string' && typeof i.price === 'number' && i.price > 0)
      .map((i) => ({ ...i, quantity: normalizeQuantity(i.quantity, maxQuantity(i)) }))
  } catch {
    return []
  }
}

/** Adds a product, merging with an existing line and capping at stock. */
export function addToCart(cart: CartItem[], product: Omit<CartItem, 'quantity'>, quantity: number): CartItem[] {
  const existing = cart.find((i) => i.id === product.id)
  if (existing) {
    const merged = { ...existing, ...product }
    return cart.map((i) =>
      i.id === product.id ? { ...merged, quantity: normalizeQuantity(existing.quantity + quantity, maxQuantity(merged)) } : i,
    )
  }
  return [...cart, { ...product, quantity: normalizeQuantity(quantity, maxQuantity(product)) }]
}

/** Total in whole cents, so 3 x 19.99 is exactly 59.97. */
export function cartTotalCents(cart: CartItem[]): number {
  return cart.reduce((sum, i) => sum + Math.round(i.price * 100) * i.quantity, 0)
}

export function formatMoney(cents: number): string {
  return `$${(cents / 100).toFixed(2)}`
}

/** Formats an amount the server sends as a number of dollars (75.9 -> $75.90). */
export function formatAmount(amount: number | string): string {
  const n = Number(amount)
  return Number.isFinite(n) ? formatMoney(Math.round(n * 100)) : '—'
}

/** Current price, stock and name of a product in the cart, from the server. */
export type FreshProduct = { id: string; name: string; price: number; stockQuantity: number }

/**
 * Brings a saved cart up to date with the store: new prices, products that
 * are no longer for sale or sold out removed, quantities capped at stock.
 * notes says what changed, so the customer sees it before paying.
 */
export function reconcileCart(items: CartItem[], fresh: FreshProduct[]): { items: CartItem[]; notes: string[] } {
  const byId = new Map(fresh.map((p) => [p.id, p]))
  const notes: string[] = []
  const out: CartItem[] = []
  for (const item of items) {
    const p = byId.get(item.id)
    if (!p) {
      notes.push(`${item.name} is no longer for sale and was removed from your cart.`)
      continue
    }
    if (p.stockQuantity < 1) {
      notes.push(`${p.name} is sold out and was removed from your cart.`)
      continue
    }
    let quantity = item.quantity
    if (quantity > p.stockQuantity) {
      quantity = p.stockQuantity
      notes.push(`Only ${p.stockQuantity} of ${p.name} left: your quantity was lowered to ${quantity}.`)
    }
    const oldCents = Math.round(item.price * 100)
    const newCents = Math.round(p.price * 100)
    if (oldCents !== newCents) {
      notes.push(`The price of ${p.name} changed from ${formatMoney(oldCents)} to ${formatMoney(newCents)}.`)
    }
    out.push({ ...item, name: p.name, price: p.price, quantity, stock: p.stockQuantity })
  }
  return { items: out, notes }
}
