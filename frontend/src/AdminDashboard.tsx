import { useState } from 'react'
import { useQuery, useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import type { PlatformStats, AdminStoreRow, AdminOwnerRow, AdminCustomerRow, AdminOrderRow } from './apiTypes'
import { useNavigate } from 'react-router-dom'
import BackButton from './BackButton'
import SessionIndicator from './SessionIndicator'
import Pager from './Pager'
import { PAGE_SIZE, splitPage } from './pagination'
import { formatPrice } from './cartUtils'

const PLATFORM_DATA_QUERY = gql`
  query PlatformData($limit: Int, $storesOffset: Int, $ownersOffset: Int, $customersOffset: Int, $ordersOffset: Int) {
    platformStats {
      totalStores
      totalOwners
      totalCustomers
      totalOrders
    }
    allStores(limit: $limit, offset: $storesOffset) {
      id
      name
      slug
      ownerEmail
      ownerName
      productCount
      orderCount
    }
    allOwners(limit: $limit, offset: $ownersOffset) {
      id
      email
      firstName
      lastName
      country
      suspended
    }
    allCustomers(limit: $limit, offset: $customersOffset) {
      id
      email
      fullName
      suspended
    }
    allOrders(limit: $limit, offset: $ordersOffset) {
      id
      storeName
      customerEmail
      status
      total
    }
  }
`

const ADMIN_DELETE_STORE_MUTATION = gql`
  mutation AdminDeleteStore($storeId: ID!) {
    adminDeleteStore(storeId: $storeId)
  }
`

const SET_SUSPENDED_MUTATION = gql`
  mutation AdminSetAccountSuspended($role: String!, $id: ID!, $suspended: Boolean!) {
    adminSetAccountSuspended(role: $role, id: $id, suspended: $suspended)
  }
`

type AdminDashboardProps = {
  onLogout: () => void
}

type ActiveView = 'stores' | 'owners' | 'customers' | 'orders' | null

function AdminDashboard({ onLogout }: AdminDashboardProps) {
  const adminToken = localStorage.getItem('adminToken')
  const navigate = useNavigate()
  const [activeView, setActiveView] = useState<ActiveView>('stores')
  const [pages, setPages] = useState({ stores: 0, owners: 0, customers: 0, orders: 0 })
  const setPage = (list: keyof typeof pages) => (page: number) => setPages((p) => ({ ...p, [list]: page }))

  const { data, loading, error, refetch } = useQuery<{
    platformStats: PlatformStats
    allStores: AdminStoreRow[]
    allOwners: AdminOwnerRow[]
    allCustomers: AdminCustomerRow[]
    allOrders: AdminOrderRow[]
  }>(PLATFORM_DATA_QUERY, {
    variables: {
      limit: PAGE_SIZE + 1,
      storesOffset: pages.stores * PAGE_SIZE,
      ownersOffset: pages.owners * PAGE_SIZE,
      customersOffset: pages.customers * PAGE_SIZE,
      ordersOffset: pages.orders * PAGE_SIZE,
    },
    context: {
      headers: {
        authorization: `Bearer ${adminToken}`,
      },
    },
  })

  const [adminDeleteStore] = useMutation(ADMIN_DELETE_STORE_MUTATION, {
    context: {
      headers: {
        authorization: `Bearer ${adminToken}`,
      },
    },
  })

  const [deletingId, setDeletingId] = useState<string | null>(null)
  const [setSuspended] = useMutation(SET_SUSPENDED_MUTATION, {
    context: { headers: { authorization: `Bearer ${adminToken}` } },
  })
  const [suspendingKey, setSuspendingKey] = useState<string | null>(null)

  const handleSuspend = async (role: 'owner' | 'customer', id: string, email: string, suspend: boolean) => {
    const what = role === 'owner' ? 'seller' : 'customer'
    const message = suspend
      ? `Suspend the ${what} ${email}? They are logged out within 15 minutes and can't log in again${
          role === 'owner' ? ', and their store is hidden and takes no orders' : ''
        } until you reactivate the account. Nothing is deleted.`
      : `Reactivate the ${what} ${email}? They can log in again${role === 'owner' ? ' and their store reopens' : ''}.`
    if (!window.confirm(message)) return
    setSuspendingKey(`${role}:${id}`)
    try {
      await setSuspended({ variables: { role, id, suspended: suspend } })
      refetch()
    } catch (err) {
      alert(`Could not change the account: ${err instanceof Error ? err.message : 'please try again.'}`)
    } finally {
      setSuspendingKey(null)
    }
  }

  const suspendButton = (role: 'owner' | 'customer', row: { id: string; email: string; suspended: boolean }) => (
    <button
      className={row.suspended ? undefined : 'secondary'}
      onClick={() => handleSuspend(role, row.id, row.email, !row.suspended)}
      disabled={suspendingKey === `${role}:${row.id}`}
      aria-label={`${row.suspended ? 'Reactivate' : 'Suspend'} ${row.email}`}
    >
      {row.suspended ? 'Reactivate' : 'Suspend'}
    </button>
  )

  const handleDeleteStore = async (storeId: string, storeName: string) => {
    const confirmed = window.confirm(
      `Delete "${storeName}"? The store and its products disappear and the seller's account is deleted. Orders that haven't shipped are cancelled; all orders are kept for the customers and the records. This cannot be undone.`
    )
    if (!confirmed) return

    setDeletingId(storeId)
    try {
      await adminDeleteStore({ variables: { storeId } })
      refetch()
    } catch (err) {
      alert(`Could not delete the store: ${err instanceof Error ? err.message : 'please try again.'}`)
    } finally {
      setDeletingId(null)
    }
  }

  const handleLogout = () => {
    onLogout()
    navigate('/')
  }

  if (loading) return <p style={{ textAlign: 'center', marginTop: '60px' }}>Loading platform data...</p>
  if (error) return <p style={{ color: 'red', textAlign: 'center', marginTop: '60px' }}>Error: {error.message}</p>

  const stats = data?.platformStats
  const { items: stores, hasNext: moreStores } = splitPage(data?.allStores)
  const { items: owners, hasNext: moreOwners } = splitPage(data?.allOwners)
  const { items: customers, hasNext: moreCustomers } = splitPage(data?.allCustomers)
  const { items: orders, hasNext: moreOrders } = splitPage(data?.allOrders)

  const cardStyle = (view: ActiveView) => ({
    textAlign: 'center' as const,
    cursor: 'pointer',
    border: activeView === view ? '2px solid var(--color-primary)' : '1px solid var(--color-border)',
  })

  return (
    <div>
      <header
        style={{
          background: 'var(--color-nav)',
          color: 'white',
          padding: '16px 32px',
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
        }}
      >
        <h1 style={{ color: 'white', margin: 0, fontSize: '22px', display: 'flex', alignItems: 'center', gap: '8px' }}>
          <img src="/logo.jpg" alt="Cartly" style={{ height: '36px', borderRadius: '4px' }} />
          Cartly Admin
        </h1>
        <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
          {adminToken && <SessionIndicator token={adminToken} />}
          <BackButton to="/" label="Home" />
          <button className="secondary" onClick={handleLogout}>
            Logout
          </button>
        </div>
      </header>

      <div style={{ maxWidth: '1000px', margin: '0 auto', padding: '32px 20px' }}>
        <h2 style={{ marginBottom: '16px' }}>Platform Overview</h2>
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(4, 1fr)',
            gap: '16px',
            marginBottom: '32px',
          }}
        >
          <div className="card" style={cardStyle('stores')} onClick={() => setActiveView(activeView === 'stores' ? null : 'stores')}>
            <p style={{ fontSize: '32px', fontWeight: 700, margin: 0, color: 'var(--color-primary)' }}>
              {stats?.totalStores}
            </p>
            <p style={{ fontSize: '13px', color: 'var(--color-muted)', margin: 0 }}>Stores</p>
          </div>
          <div className="card" style={cardStyle('owners')} onClick={() => setActiveView(activeView === 'owners' ? null : 'owners')}>
            <p style={{ fontSize: '32px', fontWeight: 700, margin: 0, color: 'var(--color-primary)' }}>
              {stats?.totalOwners}
            </p>
            <p style={{ fontSize: '13px', color: 'var(--color-muted)', margin: 0 }}>Owners</p>
          </div>
          <div className="card" style={cardStyle('customers')} onClick={() => setActiveView(activeView === 'customers' ? null : 'customers')}>
            <p style={{ fontSize: '32px', fontWeight: 700, margin: 0, color: 'var(--color-primary)' }}>
              {stats?.totalCustomers}
            </p>
            <p style={{ fontSize: '13px', color: 'var(--color-muted)', margin: 0 }}>Customers</p>
          </div>
          <div className="card" style={cardStyle('orders')} onClick={() => setActiveView(activeView === 'orders' ? null : 'orders')}>
            <p style={{ fontSize: '32px', fontWeight: 700, margin: 0, color: 'var(--color-primary)' }}>
              {stats?.totalOrders}
            </p>
            <p style={{ fontSize: '13px', color: 'var(--color-muted)', margin: 0 }}>Orders</p>
          </div>
        </div>

        {activeView === 'stores' && (
          <>
            <h2 style={{ marginBottom: '16px' }}>All Stores</h2>
            <div className="card">
              {stores.length === 0 ? (
                <p style={{ color: 'var(--color-muted)' }}>No stores yet.</p>
              ) : (
                stores.map((store) => (
                  <div
                    key={store.id}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      padding: '14px 0',
                      borderBottom: '1px solid var(--color-border)',
                    }}
                  >
                    <div>
                      <strong>{store.name}</strong>
                      <div style={{ fontSize: '13px', color: 'var(--color-muted)' }}>
                        /{store.slug} · Owner: {store.ownerEmail} ({store.ownerName.trim() || 'No name set'})
                      </div>
                      <div style={{ fontSize: '13px', color: 'var(--color-muted)' }}>
                        {store.productCount} products · {store.orderCount} orders
                      </div>
                    </div>
                    <button
                      onClick={() => handleDeleteStore(store.id, store.name)}
                      disabled={deletingId === store.id}
                      style={{ background: 'var(--color-error)' }}
                    >
                      {deletingId === store.id ? 'Deleting...' : 'Delete'}
                    </button>
                  </div>
                ))
              )}
            </div>
            <Pager page={pages.stores} hasNext={moreStores} onChange={setPage('stores')} label="Store pages" />
          </>
        )}

        {activeView === 'owners' && (
          <>
            <h2 style={{ marginBottom: '16px' }}>All Owners</h2>
            <div className="card">
              {owners.length === 0 ? (
                <p style={{ color: 'var(--color-muted)' }}>No owners yet.</p>
              ) : (
                owners.map((owner) => (
                  <div
                    key={owner.id}
                    style={{
                      padding: '14px 0',
                      borderBottom: '1px solid var(--color-border)',
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      gap: '12px',
                    }}
                  >
                    <div>
                      <strong>{owner.email}</strong>
                      {owner.suspended && <span className="tag" style={{ marginLeft: '8px' }}>Suspended</span>}
                      <div style={{ fontSize: '13px', color: 'var(--color-muted)' }}>
                        {(owner.firstName || owner.lastName)
                          ? `${owner.firstName || ''} ${owner.lastName || ''}`.trim()
                          : 'No name set'}
                        {owner.country && ` · ${owner.country}`}
                      </div>
                    </div>
                    {suspendButton('owner', owner)}
                  </div>
                ))
              )}
            </div>
            <Pager page={pages.owners} hasNext={moreOwners} onChange={setPage('owners')} label="Owner pages" />
          </>
        )}

        {activeView === 'customers' && (
          <>
            <h2 style={{ marginBottom: '16px' }}>All Customers</h2>
            <div className="card">
              {customers.length === 0 ? (
                <p style={{ color: 'var(--color-muted)' }}>No customers yet.</p>
              ) : (
                customers.map((customer) => (
                  <div
                    key={customer.id}
                    style={{
                      padding: '14px 0',
                      borderBottom: '1px solid var(--color-border)',
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      gap: '12px',
                    }}
                  >
                    <div>
                      <strong>{customer.email}</strong>
                      {customer.suspended && <span className="tag" style={{ marginLeft: '8px' }}>Suspended</span>}
                      <div style={{ fontSize: '13px', color: 'var(--color-muted)' }}>{customer.fullName}</div>
                    </div>
                    {suspendButton('customer', customer)}
                  </div>
                ))
              )}
            </div>
            <Pager page={pages.customers} hasNext={moreCustomers} onChange={setPage('customers')} label="Customer pages" />
          </>
        )}

        {activeView === 'orders' && (
          <>
            <h2 style={{ marginBottom: '16px' }}>All Orders</h2>
            <div className="card">
              {orders.length === 0 ? (
                <p style={{ color: 'var(--color-muted)' }}>No orders yet.</p>
              ) : (
                orders.map((order) => (
                  <div
                    key={order.id}
                    style={{
                      display: 'flex',
                      justifyContent: 'space-between',
                      alignItems: 'center',
                      padding: '14px 0',
                      borderBottom: '1px solid var(--color-border)',
                    }}
                  >
                    <div>
                      <strong>Order #{order.id}</strong>
                      <div style={{ fontSize: '13px', color: 'var(--color-muted)' }}>
                        {order.storeName} · {order.customerEmail}
                      </div>
                    </div>
                    <div style={{ textAlign: 'right' }}>
                      <div style={{ fontWeight: 700 }}>${formatPrice(order.total)}</div>
                      <span className="tag">{order.status}</span>
                    </div>
                  </div>
                ))
              )}
            </div>
            <Pager page={pages.orders} hasNext={moreOrders} onChange={setPage('orders')} label="Order pages" />
          </>
        )}
      </div>
    </div>
  )
}

export default AdminDashboard