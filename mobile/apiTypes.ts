/** Shapes of the API results the screens read. */

/** What every login and sign-up mutation returns. */
export type AuthPayload = { token: string; refreshToken: string }

/** Throws a readable error when a mutation returned no data. */
export function required<T>(value: T | null | undefined, what: string): T {
  if (value == null) throw new Error(`${what} failed, please try again.`)
  return value
}
