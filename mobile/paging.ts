/** Rows shown per page in the app's lists. */
export const PAGE_SIZE = 20

/**
 * The server is asked for one row more than a page. If that extra row arrives,
 * there is a next page; it is never shown.
 */
export function pageOf<T>(rows: readonly T[] | undefined, size = PAGE_SIZE): { items: T[]; hasNext: boolean } {
  const all = rows ?? []
  return { items: all.slice(0, size), hasNext: all.length > size }
}
