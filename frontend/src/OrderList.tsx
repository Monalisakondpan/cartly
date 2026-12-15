import { useState } from 'react'
import { useQuery, useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import type { Order } from './apiTypes'
import Pager from './Pager'
import { DeliveryDetails } from './ShippingForm'
import { PAGE_SIZE, splitPage } from './pagination'
import { formatPrice } from './cartUtils'

const MY_ORDERS_QUERY = gql`
  query MyOrders($limit: Int, $offset: Int) {
    myOrders(limit: $limit, offset: $offset) {
      id
      status
      total
      customerEmail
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
        productId
        productName
        quantity
        priceAtPurchase
      }
    }
  }
`

const UPDATE_ORDER_STATUS_MUTATION = gql`
  mutation UpdateOrderStatus($orderId: ID!, $status: String!) {
    updateOrderStatus(orderId: $orderId, input: { status: $status }) {
      id
      status
    }
  }
`

// Same moves the server allows: forward only, cancel before shipping,
// delivered after shipped.
const NEXT_STATUSES: Record<string, string[]> = {
  pending: ['paid', 'cancelled'],
  paid: ['shipped', 'cancelled'],
  shipped: ['delivered'],
  delivered: [],
  cancelled: [],
}

function OrderList() {
  const [page, setPage] = useState(0)
  const { data, loading, error, refetch } = useQuery<{ myOrders: Order[] }>(MY_ORDERS_QUERY, {
    variables: { limit: PAGE_SIZE + 1, offset: page * PAGE_SIZE },
  })
  const [updateOrderStatus] = useMutation(UPDATE_ORDER_STATUS_MUTATION)
  const [statusError, setStatusError] = useState<string | null>(null)

  if (loading) return <p>Loading orders...</p>
  if (error) return <p style={{ color: 'red' }}>Error: {error.message}</p>

  const { items: orders, hasNext } = splitPage(data?.myOrders)

  const handleStatusChange = async (orderId: string, status: string) => {
    setStatusError(null)
    if (status === 'cancelled' && !window.confirm(`Cancel order #${orderId}? Its items go back into stock.`)) return
    try {
      await updateOrderStatus({ variables: { orderId, status } })
    } catch (err) {
      setStatusError(err instanceof Error ? err.message : 'Could not change the status')
    }
    refetch()
  }

  return (
    <div className="card">
      <h2>Orders</h2>
      {statusError && <p role="alert" style={{ color: 'var(--color-error)' }}>{statusError}</p>}

      {orders.length === 0 && page === 0 ? (
        <p style={{ color: 'var(--color-muted)' }}>No orders yet.</p>
      ) : (
        orders.map((order) => (
          <div
            key={order.id}
            style={{
              padding: '16px 0',
              borderBottom: '1px solid var(--color-border)',
            }}
          >
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                marginBottom: '10px',
              }}
            >
              <strong>Order #{order.id}</strong>
              <select
                aria-label={`Status of order ${order.id}`}
                value={order.status}
                disabled={(NEXT_STATUSES[order.status] ?? []).length === 0}
                onChange={(e) => handleStatusChange(order.id, e.target.value)}
              >
                {[order.status, ...(NEXT_STATUSES[order.status] ?? [])].map((status) => (
                  <option key={status} value={status}>
                    {status}
                  </option>
                ))}
              </select>
            </div>

            <DeliveryDetails shipping={order.shipping} email={order.customerEmail} />

            {order.items.map((item, i) => (
              <div
                key={i}
                style={{
                  display: 'flex',
                  justifyContent: 'space-between',
                  fontSize: '14px',
                  color: 'var(--color-muted)',
                  padding: '2px 0',
                }}
              >
                <span>
                  {item.productName ?? `Product #${item.productId}`} × {item.quantity}
                </span>
                <span>${(item.priceAtPurchase * item.quantity).toFixed(2)}</span>
              </div>
            ))}

            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                fontWeight: 700,
                marginTop: '8px',
              }}
            >
              <span>Total</span>
              <span>${formatPrice(order.total)}</span>
            </div>
          </div>
        ))
      )}
      <Pager page={page} hasNext={hasNext} onChange={setPage} label="Order pages" />
    </div>
  )
}

export default OrderList