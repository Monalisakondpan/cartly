export function validatePassword(password: string): string | null {
  if (password.length < 8) return 'Password must be at least 8 characters.'
  // The server hashes with bcrypt, which only uses the first 72 bytes.
  if (new TextEncoder().encode(password).length > 72) return 'Password must be 72 characters or fewer.'
  if (!/[A-Z]/.test(password)) return 'Password must contain an uppercase letter.'
  if (!/[a-z]/.test(password)) return 'Password must contain a lowercase letter.'
  if (!/[0-9]/.test(password)) return 'Password must contain a number.'
  if (!/[^A-Za-z0-9]/.test(password)) return 'Password must contain a special character.'
  return null
}
/** Same rule as the server: lowercase letters, numbers and single hyphens. */
export const SLUG_HINT = 'Lowercase letters, numbers and single hyphens, e.g. summer-sale'

/** Props for every slug input, so the browser checks the rule before sending. */
export const slugInputProps = {
  pattern: '[a-z0-9]+(-[a-z0-9]+)*',
  maxLength: 100,
  title: SLUG_HINT,
  autoCapitalize: 'none',
  spellCheck: false,
} as const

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
