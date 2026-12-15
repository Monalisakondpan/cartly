import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import Pager from './Pager'
import { PAGE_SIZE, splitPage } from './pagination'
import { useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import type { Store } from './apiTypes'
import BackButton from './BackButton'
import { CUSTOMER_SESSION, logoutSession } from './session'

const STORES_QUERY = gql`
  query Stores($limit: Int, $offset: Int) {
    stores(limit: $limit, offset: $offset) {
      id
      name
      slug
      description
    }
  }
`

function ExploreStores() {
  const [page, setPage] = useState(0)
  const { data, loading, error } = useQuery<{ stores: Store[] }>(STORES_QUERY, {
    variables: { limit: PAGE_SIZE + 1, offset: page * PAGE_SIZE },
  })
  const { items: stores, hasNext } = splitPage(data?.stores)
  const navigate = useNavigate()
  const isCustomerLoggedIn = !!localStorage.getItem('customerToken')
  const isOwnerLoggedIn = !!localStorage.getItem('token')

  const handleCustomerLogout = async () => {
    await logoutSession(CUSTOMER_SESSION)
    navigate('/explore')
  }

  return (
    <div>
      <nav
        style={{
          background: 'var(--color-nav)',
          padding: '16px 32px',
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '16px' }}>
          <h1 style={{ color: 'white', margin: 0, fontSize: '22px', display: 'flex', alignItems: 'center', gap: '8px' }}>
            <img src="/logo.jpg" alt="Cartly" style={{ height: '36px', borderRadius: '4px' }} />
            Cartly
          </h1>
        </div>
        <div style={{ display: 'flex', gap: '10px', alignItems: 'center' }}>
          <BackButton to="/" label="Home" />
          {isOwnerLoggedIn && !isCustomerLoggedIn && <BackButton to="/dashboard" label="Back to Dashboard" />}
          {isCustomerLoggedIn && (
            <Link to="/my-orders">
              <button className="secondary">My Orders</button>
            </Link>
          )}
          {isCustomerLoggedIn && (
            <button className="secondary" onClick={handleCustomerLogout}>
              Logout
            </button>
          )}
        </div>
      </nav>
      <div style={{ maxWidth: '1000px', margin: '0 auto', padding: '40px 20px' }}>
        <h1 style={{ marginBottom: '8px' }}>Explore Stores</h1>
        <p style={{ color: 'var(--color-muted)', marginBottom: '32px' }}>
          Browse stores built on Cartly and find something you like.
        </p>
        {loading ? (
          <p>Loading stores...</p>
        ) : error ? (
          <p role="alert" style={{ color: 'var(--color-error)' }}>Error: {error.message}</p>
        ) : stores.length === 0 && page === 0 ? (
          <p style={{ color: 'var(--color-muted)' }}>No stores yet. Check back soon!</p>
        ) : (
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))',
              gap: '20px',
            }}
          >
            {stores.map((store) => (
              <Link
                key={store.id}
                to={`/store/${store.slug}`}
                style={{ textDecoration: 'none', color: 'inherit' }}
              >
                <div className="card">
                  <h3 style={{ marginBottom: '8px' }}>{store.name}</h3>
                  {store.description && (
                    <p style={{ color: 'var(--color-muted)', fontSize: '14px' }}>
                      {store.description}
                    </p>
                  )}
                  <p style={{ color: 'var(--color-primary)', fontSize: '13px', fontWeight: 700, marginTop: '10px' }}>
                    Visit Store →
                  </p>
                </div>
              </Link>
            ))}
          </div>
        )}
        <Pager page={page} hasNext={hasNext} onChange={setPage} label="Store pages" />
      </div>
    </div>
  )
}

export default ExploreStores