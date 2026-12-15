// describeChange turns a proposal payload into the sentence shown to the owner.
export function describeChange(actionType: string, payload: string): string {
  let p: Record<string, unknown>
  try {
    p = JSON.parse(payload)
  } catch {
    return 'Unreadable proposal'
  }
  switch (actionType) {
    case 'RESTOCK_ALERT':
      return `Reorder ${p.recommended_add_stock} units (update the stock when they arrive)`
    case 'UPDATE_DESCRIPTION':
      return `Set description to: "${p.description}"`
    case 'PRICE_ADJUSTMENT':
      return `Set price to ${Number(p.price).toFixed(2)}`
    default:
      return 'Unknown change'
  }
}
