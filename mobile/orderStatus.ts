/** Same moves the server allows: forward only, cancel before shipping. */
export const NEXT_STATUSES: Record<string, string[]> = {
  pending: ['paid', 'cancelled'],
  paid: ['shipped', 'cancelled'],
  shipped: [],
  cancelled: [],
}

/** The buttons to show for an order: its status, then the allowed moves. */
export function statusChoices(current: string): string[] {
  return [current, ...(NEXT_STATUSES[current] ?? [])]
}

export function canMoveTo(current: string, next: string): boolean {
  return (NEXT_STATUSES[current] ?? []).includes(next)
}
