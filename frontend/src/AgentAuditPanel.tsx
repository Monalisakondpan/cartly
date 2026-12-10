import { useState } from 'react'
import { useQuery, useMutation } from '@apollo/client/react'
import { gql as gqlCore } from '@apollo/client'

export const AGENT_PROPOSALS_QUERY = gqlCore`
  query AgentProposals($status: String) {
    agentProposals(status: $status) {
      id
      productId
      productName
      actionType
      reasoning
      proposedPayload
      status
      createdAt
    }
  }
`

export const RUN_AUDIT_MUTATION = gqlCore`
  mutation RunStoreAuditAgent {
    runStoreAuditAgent {
      id
    }
  }
`

export const REVIEW_PROPOSAL_MUTATION = gqlCore`
  mutation ReviewAgentProposal($proposalId: ID!, $approve: Boolean!) {
    reviewAgentProposal(proposalId: $proposalId, approve: $approve) {
      id
      status
    }
  }
`

export type AgentProposal = {
  id: string
  productId: string | null
  productName: string | null
  actionType: string
  reasoning: string
  proposedPayload: string
  status: string
  createdAt: string
}

const ACTION_LABELS: Record<string, string> = {
  RESTOCK_ALERT: 'Restock',
  UPDATE_DESCRIPTION: 'New description',
  PRICE_ADJUSTMENT: 'Set price',
}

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
      return `Add ${p.recommended_add_stock} units to stock`
    case 'UPDATE_DESCRIPTION':
      return `Set description to: "${p.description}"`
    case 'PRICE_ADJUSTMENT':
      return `Set price to ${Number(p.price).toFixed(2)}`
    default:
      return 'Unknown change'
  }
}

function AgentAuditPanel() {
  const { data, loading, error, refetch } = useQuery<{ agentProposals: AgentProposal[] }>(
    AGENT_PROPOSALS_QUERY,
    { variables: { status: 'PENDING' }, fetchPolicy: 'network-only' },
  )
  const [runAudit, { loading: running }] = useMutation<{ runStoreAuditAgent: { id: string }[] }>(RUN_AUDIT_MUTATION)
  const [review] = useMutation(REVIEW_PROPOSAL_MUTATION)
  const [message, setMessage] = useState<string | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)

  const proposals = data?.agentProposals ?? []

  const handleRun = async () => {
    setMessage(null)
    try {
      const res = await runAudit()
      const n = res.data?.runStoreAuditAgent.length ?? 0
      setMessage(n === 0 ? 'Audit finished: no new suggestions.' : `Audit finished: ${n} new suggestion${n === 1 ? '' : 's'} to review.`)
      await refetch()
    } catch (e) {
      setMessage(e instanceof Error ? e.message : 'Audit failed')
    }
  }

  const handleReview = async (id: string, approve: boolean) => {
    setBusyId(id)
    setMessage(null)
    try {
      // Approving changes a product, so refresh the product list too.
      await review({
        variables: { proposalId: id, approve },
        refetchQueries: approve ? ['Products'] : [],
      })
      await refetch()
    } catch (e) {
      setMessage(e instanceof Error ? e.message : 'Review failed')
    } finally {
      setBusyId(null)
    }
  }

  return (
    <div className="card">
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
        <div>
          <h2 style={{ marginBottom: '4px' }}>AI Store Audit</h2>
          <p style={{ fontSize: '13px', color: 'var(--color-muted)', margin: 0 }}>
            The agent checks your catalog for low stock, missing descriptions and invalid prices.
            Nothing changes until you approve it.
          </p>
        </div>
        <button onClick={handleRun} disabled={running}>
          {running ? 'Auditing...' : 'Run Audit'}
        </button>
      </div>

      {message && (
        <p role="status" style={{ marginTop: '12px', fontSize: '14px' }}>
          {message}
        </p>
      )}

      {loading && <p>Loading suggestions...</p>}
      {error && <p style={{ color: 'var(--color-error)' }}>Error: {error.message}</p>}

      {!loading && !error && proposals.length === 0 && (
        <p style={{ marginTop: '12px', color: 'var(--color-muted)' }}>No suggestions waiting for review.</p>
      )}

      {proposals.map((p) => (
        <div
          key={p.id}
          style={{ marginTop: '12px', padding: '12px', border: '1px solid var(--color-border)', borderRadius: '8px' }}
        >
          <p style={{ margin: '0 0 4px' }}>
            <strong>{ACTION_LABELS[p.actionType] ?? p.actionType}</strong>
            {' · '}
            {p.productName ?? 'Deleted product'}
          </p>
          <p style={{ margin: '0 0 4px' }}>{describeChange(p.actionType, p.proposedPayload)}</p>
          <p style={{ margin: '0 0 10px', fontSize: '13px', color: 'var(--color-muted)' }}>Why: {p.reasoning}</p>
          <div style={{ display: 'flex', gap: '8px' }}>
            <button onClick={() => handleReview(p.id, true)} disabled={busyId === p.id}>
              Approve
            </button>
            <button className="secondary" onClick={() => handleReview(p.id, false)} disabled={busyId === p.id}>
              Reject
            </button>
          </div>
        </div>
      ))}
    </div>
  )
}

export default AgentAuditPanel
