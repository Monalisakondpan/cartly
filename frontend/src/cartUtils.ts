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

/** Number of items in a saved cart (0 if it is missing or damaged). */
export function cartCount(key: string): number {
  return readCart(key).reduce((sum, i) => sum + i.quantity, 0)
}

type CartProduct = { id: string; name: string; price: number; imageUrl?: string | null; stockQuantity: number }

/**
 * Adds a product to a saved cart without going over what is in stock (or the
 * server's per-line limit), counting what is already in the cart.
 * Returns how many were actually added and how many are now in the cart.
 */
export function addToCart(key: string, product: CartProduct, quantity: number): { added: number; inCart: number } {
  const cart = readCart(key)
  const limit = Math.max(0, Math.min(Math.floor(product.stockQuantity), MAX_QUANTITY))
  const line = cart.find((i) => i.id === product.id)
  const already = line?.quantity ?? 0
  const added = Math.max(0, Math.min(normalizeQuantity(quantity), limit - already))
  if (added > 0) {
    if (line) line.quantity = already + added
    else cart.push({ id: product.id, name: product.name, price: product.price, imageUrl: product.imageUrl, quantity: added })
    localStorage.setItem(key, JSON.stringify(cart))
  }
  return { added, inCart: already + added }
}

/** Identifies a cart's contents: the same items and quantities give the same text. */
export function cartFingerprint(items: CartItem[]): string {
  return items
    .map((i) => `${i.id}:${normalizeQuantity(i.quantity)}`)
    .sort()
    .join(',')
}

/**
 * The idempotency key for ordering this exact cart. Retrying the same cart
 * reuses the key, so a lost response can't create a second order; a changed
 * cart gets a new key, so it can never be answered with an earlier order.
 */
/**
 * A random UUID (v4). crypto.randomUUID only exists on secure pages (HTTPS or
 * localhost), so a page opened over plain HTTP, e.g. at a LAN address, builds
 * one from crypto.getRandomValues, which works everywhere.
 */
export function randomId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const h = [...b].map((x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}

export function orderKeyFor(cartKey: string, items: CartItem[]): string {
  const storageKey = `idempotency_${cartKey}`
  const fingerprint = cartFingerprint(items)
  try {
    const saved = JSON.parse(sessionStorage.getItem(storageKey) || 'null')
    if (saved && saved.fingerprint === fingerprint && typeof saved.key === 'string') return saved.key
  } catch {
    // Damaged value: replaced below.
  }
  const key = randomId()
  sessionStorage.setItem(storageKey, JSON.stringify({ fingerprint, key }))
  return key
}

export function clearOrderKey(cartKey: string) {
  sessionStorage.removeItem(`idempotency_${cartKey}`)
}

export function toCents(amount: number): number {
  return Math.round(amount * 100)
}

export function cartTotalCents(items: CartItem[]): number {
  return items.reduce((sum, i) => sum + toCents(i.price) * i.quantity, 0)
}

/** A price or total from the API (number or decimal string) as "12.50". */
export function formatPrice(value: number | string): string {
  const n = Number(value)
  return Number.isFinite(n) ? n.toFixed(2) : String(value)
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
    if (toCents(p.price) !== toCents(item.price)) {
      notes.push(`The price of ${p.name} changed from $${formatMoney(toCents(item.price))} to $${formatMoney(toCents(p.price))}.`)
    }
    out.push({ ...item, name: p.name, price: p.price, quantity })
  }
  return { items: out, notes }
}
