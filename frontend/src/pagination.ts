/** Rows per page in long lists (admin lists, store list, seller orders). */
export const PAGE_SIZE = 20

/**
 * Lists ask the API for one row more than a page. The extra row is not
 * shown; it only tells us there is a next page.
 */
export function splitPage<T>(rows: T[] | undefined, size = PAGE_SIZE): { items: T[]; hasNext: boolean } {
  const all = rows ?? []
  return { items: all.slice(0, size), hasNext: all.length > size }
}

/** Orders per page on the customer's My Orders page. */
export const ORDERS_PAGE_SIZE = 10
