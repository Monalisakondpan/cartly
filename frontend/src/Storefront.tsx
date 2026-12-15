import { cartCount as countCart, formatPrice } from './cartUtils'
import { useParams, Link } from 'react-router-dom'
import { useState, type FormEvent } from 'react'
import { useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import type { Store, Product } from './apiTypes'
import BackButton from './BackButton'
import SessionIndicator from './SessionIndicator'
import NotFound from './NotFound'
import { CUSTOMER_SESSION, logoutSession } from './session'

const STORE_BY_SLUG_QUERY = gql`
  query StoreBySlug($slug: String!) {
    storeBySlug(slug: $slug) {
      id
      name
      slug
      description
    }
  }
`

const PRODUCTS_QUERY = gql`
  query Products($storeId: ID!, $search: String, $categoryId: ID) {
    products(storeId: $storeId, search: $search, categoryId: $categoryId, limit: 100) {
      id
      name
      slug
      description
      price
      stockQuantity
      imageUrl
    }
  }
`

const CATEGORIES_QUERY = gql`
  query StoreCategories($storeId: ID!) {
    categories(storeId: $storeId) {
      id
      name
    }
  }
`

function Storefront() {
  const { slug } = useParams<{ slug: string }>()
  const customerToken = localStorage.getItem('customerToken')
  const ownerToken = localStorage.getItem('token')
  const isCustomerLoggedIn = !!customerToken
  const isOwnerLoggedIn = !!ownerToken

  const { data: storeData, loading: storeLoading, error: storeError } = useQuery<{ storeBySlug: Store | null }>(
    STORE_BY_SLUG_QUERY,
    { variables: { slug } }
  )
  const store = storeData?.storeBySlug

  // The search is sent when the shopper presses Enter or Search, not on
  // every keystroke (each keystroke would be a request).
  const [searchText, setSearchText] = useState('')
  const [search, setSearch] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const { data: productsData, loading: productsLoading } = useQuery<{ products: Product[] }>(PRODUCTS_QUERY, {
    variables: { storeId: store?.id, search: search || null, categoryId: categoryId || null },
    skip: !store,
  })
  const { data: categoryData } = useQuery<{ categories: { id: string; name: string }[] }>(CATEGORIES_QUERY, {
    variables: { storeId: store?.id },
    skip: !store,
  })
  const categories = categoryData?.categories ?? []
  const filtering = search !== '' || categoryId !== ''

  const applySearch = (e: FormEvent) => {
    e.preventDefault()
    setSearch(searchText.trim())
  }
  const clearFilters = () => {
    setSearchText('')
    setSearch('')
    setCategoryId('')
  }


  const cartCount = countCart(`cart_${slug}`)

  if (storeLoading) return <p style={{ textAlign: 'center', marginTop: '60px' }}>Loading store...</p>
  if (storeError)
    return (
      <p role="alert" style={{ textAlign: 'center', marginTop: '60px' }}>
        Could not load this store: {storeError.message}
      </p>
    )
  if (!store) return <NotFound />

  const products = productsData?.products || []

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
          <BackButton to="/" label="Home" />
          <BackButton to="/explore" label="Explore Stores" />
          {isOwnerLoggedIn && !isCustomerLoggedIn && <BackButton to="/dashboard" label="Back to Dashboard" />}
        </div>
        <div style={{ display: 'flex', gap: '16px', alignItems: 'center' }}>
          {isCustomerLoggedIn && customerToken && <SessionIndicator token={customerToken} />}
          {isOwnerLoggedIn && !isCustomerLoggedIn && ownerToken && <SessionIndicator token={ownerToken} />}
          <Link
            to={`/store/${slug}/cart`}
            style={{
              color: 'white',
              textDecoration: 'none',
              display: 'flex',
              alignItems: 'center',
              gap: '6px',
              fontSize: '15px',
            }}
          >
            🛍️ Cart
            {cartCount > 0 && (
              <span
                style={{
                  background: 'white',
                  color: 'var(--color-primary)',
                  borderRadius: '999px',
                  padding: '1px 8px',
                  fontSize: '12px',
                  fontWeight: 700,
                }}
              >
                {cartCount}
              </span>
            )}
          </Link>
          {isCustomerLoggedIn && (
            <button className="secondary" onClick={async () => {
              await logoutSession(CUSTOMER_SESSION)
              window.location.href = '/explore'
            }}>
              Logout
            </button>
          )}
        </div>
      </nav>

      <div style={{ maxWidth: '1000px', margin: '0 auto', padding: '40px 20px' }}>
        <div className="card" style={{ marginBottom: '32px' }}>
          <h1 style={{ marginBottom: '8px' }}>{store.name}</h1>
          {store.description && (
            <p style={{ color: 'var(--color-muted)' }}>{store.description}</p>
          )}
        </div>

        <h2 style={{ marginBottom: '12px' }}>Products</h2>

        <form
          role="search"
          onSubmit={applySearch}
          style={{ display: 'flex', gap: '10px', flexWrap: 'wrap', alignItems: 'flex-end', marginBottom: '20px' }}
        >
          <div style={{ flex: '1 1 220px' }}>
            <label htmlFor="storefront-search">Search products</label>
            <br />
            <input
              id="storefront-search"
              type="search"
              value={searchText}
              onChange={(e) => setSearchText(e.target.value)}
              placeholder="e.g. mug"
              maxLength={100}
              style={{ width: '100%' }}
            />
          </div>
          {categories.length > 0 && (
            <div>
              <label htmlFor="storefront-category">Category</label>
              <br />
              <select id="storefront-category" value={categoryId} onChange={(e) => setCategoryId(e.target.value)}>
                <option value="">All categories</option>
                {categories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </div>
          )}
          <button type="submit">Search</button>
          {filtering && (
            <button type="button" className="secondary" onClick={clearFilters}>
              Clear
            </button>
          )}
        </form>

        {productsLoading ? (
          <p>Loading products...</p>
        ) : products.length === 0 ? (
          <p style={{ color: 'var(--color-muted)' }}>
            {filtering ? 'No products match your search.' : 'No products yet.'}
          </p>
        ) : (
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fill, minmax(220px, 1fr))',
              gap: '20px',
            }}
          >
            {products.map((product) => (
              <Link
                key={product.id}
                to={`/store/${slug}/product/${product.slug}`}
                style={{ textDecoration: 'none', color: 'inherit' }}
              >
                <div className="card" style={{ padding: '0', overflow: 'hidden' }}>
                  <div style={{ position: 'relative' }}>
                    {product.imageUrl ? (
                      <img
                        src={product.imageUrl}
                        alt={product.name}
                        style={{
                          width: '100%',
                          height: '220px',
                          objectFit: 'cover',
                          display: 'block',
                        }}
                      />
                    ) : (
                      <div
                        style={{
                          width: '100%',
                          height: '220px',
                          background: 'var(--color-border)',
                        }}
                      />
                    )}
                    <span
                      style={{
                        position: 'absolute',
                        top: '10px',
                        right: '10px',
                        background: product.stockQuantity > 0 ? 'var(--color-success)' : 'var(--color-error)',
                        color: 'white',
                        fontSize: '11px',
                        fontWeight: 700,
                        padding: '3px 10px',
                        borderRadius: '999px',
                      }}
                    >
                      {product.stockQuantity > 0
                        ? product.stockQuantity <= 5
                          ? 'Low Stock'
                          : 'In Stock'
                        : 'Out of Stock'}
                    </span>
                  </div>
                  <div style={{ padding: '16px' }}>
                    <h3 style={{ margin: '0 0 8px', fontSize: '16px' }}>{product.name}</h3>
                    <p style={{ margin: 0, color: 'var(--color-primary)', fontWeight: 700, fontSize: '20px' }}>
                      ${formatPrice(product.price)}
                    </p>
                  </div>
                </div>
              </Link>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

export default Storefront