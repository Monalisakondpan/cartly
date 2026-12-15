import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import AgentAuditPanel from './AgentAuditPanel'
import { describeChange } from './describeChange'

vi.mock('@apollo/client/react', () => ({
  useQuery: vi.fn(),
  useMutation: vi.fn(),
}))

import { useQuery, useMutation } from '@apollo/client/react'
import { fake, operationName } from './test/fakes'
import type { DocumentNode } from 'graphql'

const proposal = {
  id: '7',
  productId: '3',
  productName: 'Ceramic Mug',
  actionType: 'RESTOCK_ALERT',
  reasoning: 'Only 2 units left',
  proposedPayload: '{"recommended_add_stock":20}',
  status: 'PENDING',
  createdAt: '2026-12-10T10:00:00Z',
}

describe('describeChange', () => {
  it('describes each action type', () => {
    expect(describeChange('RESTOCK_ALERT', '{"recommended_add_stock":20}')).toBe('Reorder 20 units (update the stock when they arrive)')
    expect(describeChange('PRICE_ADJUSTMENT', '{"price":9.5}')).toBe('Set price to 9.50')
    expect(describeChange('UPDATE_DESCRIPTION', '{"description":"Nice mug."}')).toBe('Set description to: "Nice mug."')
  })

  it('handles malformed payloads safely', () => {
    expect(describeChange('RESTOCK_ALERT', 'not json')).toBe('Unreadable proposal')
    expect(describeChange('DELETE_PRODUCT', '{}')).toBe('Unknown change')
  })
})

describe('AgentAuditPanel', () => {
  const review = vi.fn().mockResolvedValue({})
  const runAudit = vi.fn().mockResolvedValue({ data: { runStoreAuditAgent: [{ id: '7' }] } })
  const refetch = vi.fn().mockResolvedValue({})

  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => {
      const name = operationName(doc)
      return name === 'RunStoreAuditAgent' ? [runAudit, { loading: false }] : [review, { loading: false }]
    }))
  })

  it('shows an empty state when nothing is pending', () => {
    vi.mocked(useQuery).mockReturnValue(fake({ data: { agentProposals: [] }, loading: false, refetch }))
    render(<AgentAuditPanel />)
    expect(screen.getByText('No suggestions waiting for review.')).toBeInTheDocument()
  })

  it('renders a pending proposal with its reasoning', () => {
    vi.mocked(useQuery).mockReturnValue(fake({ data: { agentProposals: [proposal] }, loading: false, refetch }))
    render(<AgentAuditPanel />)
    expect(screen.getByText(/Ceramic Mug/)).toBeInTheDocument()
    expect(screen.getByText('Reorder 20 units (update the stock when they arrive)')).toBeInTheDocument()
    expect(screen.getByText('Why: Only 2 units left')).toBeInTheDocument()
  })

  it('approving sends the decision and refreshes products', async () => {
    vi.mocked(useQuery).mockReturnValue(fake({ data: { agentProposals: [proposal] }, loading: false, refetch }))
    render(<AgentAuditPanel />)
    await userEvent.click(screen.getByText('Approve'))
    expect(review).toHaveBeenCalledWith({ variables: { proposalId: '7', approve: true }, refetchQueries: ['Products'] })
    expect(refetch).toHaveBeenCalled()
  })

  it('rejecting does not refresh products', async () => {
    vi.mocked(useQuery).mockReturnValue(fake({ data: { agentProposals: [proposal] }, loading: false, refetch }))
    render(<AgentAuditPanel />)
    await userEvent.click(screen.getByText('Reject'))
    expect(review).toHaveBeenCalledWith({ variables: { proposalId: '7', approve: false }, refetchQueries: [] })
  })

  it('running the audit reports how many suggestions were created', async () => {
    vi.mocked(useQuery).mockReturnValue(fake({ data: { agentProposals: [] }, loading: false, refetch }))
    render(<AgentAuditPanel />)
    await userEvent.click(screen.getByText('Run Audit'))
    expect(runAudit).toHaveBeenCalled()
    expect(await screen.findByText('Audit finished: 1 new suggestion to review.')).toBeInTheDocument()
  })

  it('shows the server error when the audit fails', async () => {
    runAudit.mockRejectedValueOnce(new Error('the AI agent could not complete the audit, please try again later'))
    vi.mocked(useQuery).mockReturnValue(fake({ data: { agentProposals: [] }, loading: false, refetch }))
    render(<AgentAuditPanel />)
    await userEvent.click(screen.getByText('Run Audit'))
    expect(await screen.findByText(/could not complete the audit/)).toBeInTheDocument()
  })
})
