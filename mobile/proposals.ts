/** Turns an AI proposal into the sentence shown to the seller (same as the website). */
export function describeProposal(actionType: string, payload: string): string {
  let p: Record<string, unknown>
  try {
    p = JSON.parse(payload)
  } catch {
    return 'Unreadable suggestion'
  }
  switch (actionType) {
    case 'RESTOCK_ALERT':
      return `Reorder ${Number(p.recommended_add_stock)} units (update the stock when they arrive)`
    case 'UPDATE_DESCRIPTION':
      return `Set description to: "${String(p.description ?? '')}"`
    case 'PRICE_ADJUSTMENT':
      return `Set price to ${Number(p.price).toFixed(2)}`
    default:
      return 'Unknown change'
  }
}
