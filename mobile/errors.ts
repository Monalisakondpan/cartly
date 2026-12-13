/**
 * A message a person can act on, for any error from Apollo or fetch.
 * GraphQL errors from the API are written for users (it never sends
 * internals), so they are shown as they are; a network failure becomes a
 * plain "can't reach Cartly".
 */
export function errorMessage(err: unknown, fallback = 'Something went wrong. Please try again.'): string {
  if (!err) return fallback
  const e = err as { message?: string; errors?: { message?: string }[]; name?: string }
  const first = e.errors?.find((x) => x?.message)?.message
  if (first) return first
  const msg = e.message ?? ''
  if (/network request failed|failed to fetch|networkerror|timed? ?out/i.test(msg)) {
    return "Can't reach Cartly. Check your connection and try again."
  }
  return msg || fallback
}
