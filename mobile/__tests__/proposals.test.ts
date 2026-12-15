import { describe, it, expect } from 'vitest'
import { describeProposal } from '../proposals'

describe('describeProposal', () => {
  it('describes each allowed action', () => {
    expect(describeProposal('RESTOCK_ALERT', '{"recommended_add_stock":20}')).toBe('Reorder 20 units (update the stock when they arrive)')
    expect(describeProposal('UPDATE_DESCRIPTION', '{"description":"A sturdy mug"}')).toBe('Set description to: "A sturdy mug"')
    expect(describeProposal('PRICE_ADJUSTMENT', '{"price":12.5}')).toBe('Set price to 12.50')
  })
  it('never crashes on bad data', () => {
    expect(describeProposal('RESTOCK_ALERT', 'not json')).toBe('Unreadable suggestion')
    expect(describeProposal('DELETE_EVERYTHING', '{}')).toBe('Unknown change')
  })
})
