import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useMutation, useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import BackButton from './BackButton'
import { DeliveryDetails } from './ShippingForm'
import type { ShippingAddress } from './shipping'
import { ORDERS_PAGE_SIZE } from './pagination'

const CUSTOMER_ORDERS_QUERY = gql`
  query CustomerOrders($limit: Int, $offset: Int) {
    customerOrders(limit: $limit, offset: $offset) {
      id
      storeName
      createdAt
      status
      total
      shipping {
        fullName
        phone
        line1
        line2
        city
        postalCode
        country
      }
      items {
        id
        productName
        quantity
        priceAtPurchase
      }
    }
  }
`

export type CustomerOrder = {
  id: string
  storeName: string | null
  createdAt: string | null
  status: string
  total: number
  items: { id: string; productName: string | null; quantity: number; priceAtPurchase: number }[]
  shipping?: ShippingAddress | null
}

const CANCEL_ORDER_MUTATION = gql`
  mutation CancelMyOrder($orderId: ID!) {
    cancelMyOrder(orderId: $orderId) {
      id
      status
    }
  }
`

const STATUS_LABELS: Record<string, string> = {
  pending: 'Pending',
  paid: 'Paid',
  shipped: 'Shipped',
  delivered: 'Delivered',
  cancelled: 'Cancelled',
}

function formatDate(iso: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
}

/** The logged-in customer's order history, newest first, 10 per page. */
function CustomerOrders() {
  const token = localStorage.getItem('customerToken')
  const [page, setPage] = useState(0)
  // Ask for one extra row to know whether there is a next page.
  const { data, loading, error } = useQuery<{ customerOrders: CustomerOrder[] }>(CUSTOMER_ORDERS_QUERY, {
    variables: { limit: ORDERS_PAGE_SIZE + 1, offset: page * ORDERS_PAGE_SIZE },
    context: { headers: { authorization: `Bearer ${token}` } },
    skip: !token,
    fetchPolicy: 'network-only',
  })

  const [cancelOrder, { loading: cancelling }] = useMutation(CANCEL_ORDER_MUTATION)
  const [cancelError, setCancelError] = useState<string | null>(null)

  const handleCancel = async (orderId: string) => {
    if (!window.confirm(`Cancel order #${orderId}? This can't be undone.`)) return
    setCancelError(null)
    try {
      await cancelOrder({ variables: { orderId }, context: { headers: { authorization: `Bearer ${token}` } } })
    } catch (err) {
      setCancelError(err instanceof Error ? err.message : 'Could not cancel the order, please try again.')
    }
  }

  if (!token) {
    return (
      <div style={{ maxWidth: '600px', margin: '80px auto', textAlign: 'center' }}>
        <div className="card">
          <h2>My Orders</h2>
          <p>Log in as a customer to see your orders.</p>
          <Link to="/login">
            <button>Log in</button>
          </Link>
        </div>
      </div>
    )
  }

  const rows = data?.customerOrders ?? []
  const orders = rows.slice(0, ORDERS_PAGE_SIZE)
  const hasNext = rows.length > ORDERS_PAGE_SIZE

  return (
    <div style={{ maxWidth: '800px', margin: '0 auto', padding: '40px 20px' }}>
      <BackButton to="/explore" label="Back to stores" />
      <h1 style={{ marginTop: '16px' }}>My Orders</h1>
      {cancelError && (
        <p role="alert" style={{ color: 'var(--color-error)' }}>
          {cancelError}
        </p>
      )}
      {loading ? (
        <p>Loading your orders...</p>
      ) : error ? (
        <p role="alert" style={{ color: 'var(--color-error)' }}>Could not load your orders: {error.message}</p>
      ) : orders.length === 0 && page === 0 ? (
        <p style={{ color: 'var(--color-muted)' }}>
          You haven't placed any orders yet. <Link to="/explore">Explore stores</Link>
        </p>
      ) : (
        <>
          <ul style={{ listStyle: 'none', padding: 0 }}>
            {orders.map((o) => (
              <li key={o.id} className="card" style={{ marginBottom: '16px' }} aria-label={`Order ${o.id}`}>
                <div style={{ display: 'flex', justifyContent: 'space-between', flexWrap: 'wrap', gap: '8px' }}>
                  <strong>
                    Order #{o.id}
                    {o.storeName ? ` · ${o.storeName}` : ''}
                  </strong>
                  <span className="tag">{STATUS_LABELS[o.status] ?? o.status}</span>
                </div>
                {o.createdAt && <p style={{ color: 'var(--color-muted)', margin: '4px 0 8px' }}>{formatDate(o.createdAt)}</p>}
                <ul style={{ paddingLeft: '18px', margin: '8px 0' }}>
                  {o.items.map((it) => (
                    <li key={it.id}>
                      {it.productName ?? 'Product'} × {it.quantity} — ${Number(it.priceAtPurchase).toFixed(2)} each
                    </li>
                  ))}
                </ul>
                <DeliveryDetails shipping={o.shipping} />
                <p style={{ margin: 0 }}>
                  <strong>Total: ${Number(o.total).toFixed(2)}</strong>
                </p>
                {o.status === 'pending' && (
                  <button
                    className="secondary"
                    style={{ marginTop: '10px' }}
                    disabled={cancelling}
                    onClick={() => handleCancel(o.id)}
                    aria-label={`Cancel order ${o.id}`}
                  >
                    Cancel order
                  </button>
                )}
              </li>
            ))}
          </ul>
          <nav aria-label="Order pages" style={{ display: 'flex', gap: '10px', alignItems: 'center' }}>
            <button className="secondary" disabled={page === 0} onClick={() => setPage((p) => p - 1)}>
              Previous
            </button>
            <span>Page {page + 1}</span>
            <button className="secondary" disabled={!hasNext} onClick={() => setPage((p) => p + 1)}>
              Next
            </button>
          </nav>
        </>
      )}
    </div>
  )
}

export default CustomerOrders
