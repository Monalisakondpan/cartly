/** Same moves the server allows: forward only, cancel before shipping, delivered after shipped. */
export const NEXT_STATUSES: Record<string, string[]> = {
  pending: ['paid', 'cancelled'],
  paid: ['shipped', 'cancelled'],
  shipped: ['delivered'],
  delivered: [],
  cancelled: [],
}

/** The buttons to show for an order: its status, then the allowed moves. */
export function statusChoices(current: string): string[] {
  return [current, ...(NEXT_STATUSES[current] ?? [])]
}

export function canMoveTo(current: string, next: string): boolean {
  return (NEXT_STATUSES[current] ?? []).includes(next)
}

/** What a seller sees for an ordered item: its name, kept even after the product is removed. */
export function orderItemName(item: { productId: string; productName?: string | null }): string {
  const name = item.productName?.trim()
  return name ? name : `Product #${item.productId} (no longer listed)`
}
