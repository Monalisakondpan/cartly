// Form checks matching the server's rules, so mistakes are explained before
// anything is sent (a price like "abc" used to be sent as NaN).

export const SLUG_HINT = 'Lowercase letters, numbers and single hyphens, e.g. summer-sale'
const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/

/** Turns a name into a slug suggestion: "Summer Sale!" -> "summer-sale". */
export function slugify(text: string): string {
  return text
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 100)
    .replace(/-+$/, '')
}

export function slugError(slug: string): string | null {
  return slug.length >= 1 && slug.length <= 100 && SLUG_RE.test(slug) ? null : `Slug: ${SLUG_HINT}`
}

export function nameError(name: string, label = 'Name', max = 255): string | null {
  const n = name.trim()
  if (!n) return `${label} is required`
  if ([...n].length > max) return `${label} must be ${max} characters or fewer`
  return null
}

/** Above 0, at most 2 decimals. */
export function priceError(text: string): string | null {
  if (!/^\d+(\.\d{1,2})?$/.test(text.trim())) return 'Price must be a number with at most 2 decimals, e.g. 19.99'
  const value = Number(text)
  if (value <= 0) return 'Price must be greater than 0'
  if (value > 99999999.99) return 'Price is too large'
  return null
}

/** A whole number from 0 to 1,000,000. */
export function stockError(text: string): string | null {
  if (!/^\d+$/.test(text.trim())) return 'Stock must be a whole number (0 or more)'
  if (Number(text) > 1_000_000) return 'Stock must be at most 1,000,000'
  return null
}

/** Optional; a whole number of grams if given. */
export function weightError(text: string): string | null {
  if (!text.trim()) return null
  if (!/^\d+$/.test(text.trim()) || Number(text) < 1 || Number(text) > 1_000_000) return 'Weight must be a whole number of grams'
  return null
}

export type ProductFields = { name: string; slug: string; price: string; stockQuantity: string; weightGrams: string; description: string }

/** The first problem with the product form, or null when it can be saved. */
export function productFormError(f: ProductFields): string | null {
  return (
    nameError(f.name) ??
    slugError(f.slug) ??
    (f.description.length > 1000 ? 'Description must be 1000 characters or fewer' : null) ??
    priceError(f.price) ??
    stockError(f.stockQuantity) ??
    weightError(f.weightGrams)
  )
}

/** Same password policy as the server and the website. */
export function passwordError(password: string): string | null {
  if (password.length < 8) return 'Password must be at least 8 characters.'
  // The server hashes with bcrypt, which only uses the first 72 bytes.
  if (new TextEncoder().encode(password).length > 72) return 'Password must be 72 characters or fewer.'
  if (!/[A-Z]/.test(password)) return 'Password must contain an uppercase letter.'
  if (!/[a-z]/.test(password)) return 'Password must contain a lowercase letter.'
  if (!/[0-9]/.test(password)) return 'Password must contain a number.'
  if (!/[^A-Za-z0-9]/.test(password)) return 'Password must contain a special character.'
  return null
}

/** The first problem with a change-password form, or null when it can be sent. */
export function changePasswordError(current: string, next: string, confirm: string): string | null {
  if (current === '') return 'Enter your current password.'
  return passwordError(next) ?? (next !== confirm ? 'The new passwords do not match.' : null)
}
