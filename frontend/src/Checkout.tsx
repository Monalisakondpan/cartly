import { useState } from 'react'
import type { FormEvent } from 'react'
import { useParams, Link, useNavigate } from 'react-router-dom'
import { useApolloClient, useMutation, useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { ShippingForm } from './ShippingForm'
import { addressError, cleanAddress, emptyAddress, type ShippingAddress } from './shipping'
import BackButton from './BackButton'
import SessionIndicator from './SessionIndicator'
import { CUSTOMER_SESSION, logoutSession } from './session'
import { readCart, cartTotalCents, formatMoney, orderItems, toCents, orderKeyFor, clearOrderKey, reconcileCart } from './cartUtils'
import type { CartItem, FreshProduct } from './cartUtils'
import { COOKIE_SESSION } from './session'
import type { AuthResult } from './apiTypes'

const REGISTER_CUSTOMER_MUTATION = gql`
  mutation RegisterCustomer($email: String!, $password: String!, $fullName: String!) {
    registerCustomer(input: { email: $email, password: $password, fullName: $fullName }) {
      token
      customer {
        id
        email
      }
    }
  }
`

const LOGIN_CUSTOMER_MUTATION = gql`
  mutation LoginCustomer($email: String!, $password: String!) {
    loginCustomer(input: { email: $email, password: $password }) {
      token
      customer {
        id
        email
      }
    }
  }
`

const CREATE_ORDER_MUTATION = gql`
  mutation CreateOrder(
    $storeId: ID!
    $items: [OrderItemInput!]!
    $idempotencyKey: String
    $shipping: ShippingAddressInput!
    $expectedTotal: Float
  ) {
    createOrder(
      input: { storeId: $storeId, items: $items, idempotencyKey: $idempotencyKey, shipping: $shipping, expectedTotal: $expectedTotal }
    ) {
      id
      status
      total
    }
  }
`

// The store's current prices for what is in the cart, so the total shown is
// the total charged.
const CART_PRICES_QUERY = gql`
  query CartPrices($slug: String!, $ids: [ID!]!) {
    cartProducts(storeSlug: $slug, ids: $ids) {
      id
      name
      price
      stockQuantity
    }
  }
`

const STORE_ID_QUERY = gql`
  query StoreId($slug: String!) {
    storeBySlug(slug: $slug) {
      id
    }
  }
`

type PlacedOrder = { id: string; status: string; total: number }

function Checkout() {
  const { slug } = useParams<{ slug: string }>()
  const navigate = useNavigate()
  const ownerToken = localStorage.getItem('token')
  const isOwnerLoggedIn = !!ownerToken

  const [items, setItems] = useState<CartItem[]>(() => readCart(`cart_${slug}`))
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [fullName, setFullName] = useState('')
  const [customerToken, setCustomerToken] = useState<string | null>(
    localStorage.getItem('customerToken')
  )
  const [orderResult, setOrderResult] = useState<PlacedOrder | null>(null)
  const [errorMsg, setErrorMsg] = useState('')
  const [shipping, setShipping] = useState<ShippingAddress>(emptyAddress)

  const cartKey = `cart_${slug}`

  // Reload the saved cart when the store changes (React's "adjust state
  // while rendering" pattern, instead of copying it in an effect).
  const [loadedKey, setLoadedKey] = useState(cartKey)
  if (loadedKey !== cartKey) {
    setLoadedKey(cartKey)
    setItems(readCart(cartKey))
  }

  const [registerCustomer, { loading: registering }] = useMutation<{ registerCustomer: AuthResult }>(REGISTER_CUSTOMER_MUTATION)
  const [loginCustomer, { loading: loggingIn }] = useMutation<{ loginCustomer: AuthResult }>(LOGIN_CUSTOMER_MUTATION)
  const [createOrder, { loading: ordering }] = useMutation<{ createOrder: PlacedOrder }>(CREATE_ORDER_MUTATION)
  const client = useApolloClient()

  // Check the cart against the store's current prices and stock, and say
  // what changed, so the total shown is the total charged.
  const ids = items.map((i) => i.id)
  const prices = useQuery<{ cartProducts: FreshProduct[] }>(CART_PRICES_QUERY, {
    variables: { slug, ids },
    skip: !slug || ids.length === 0,
    fetchPolicy: 'network-only',
  })
  const [priceNotes, setPriceNotes] = useState<string[]>([])
  const [checkedPrices, setCheckedPrices] = useState<FreshProduct[] | undefined>(undefined)
  const fresh = prices.data?.cartProducts
  if (fresh && fresh !== checkedPrices) {
    setCheckedPrices(fresh)
    const result = reconcileCart(items, fresh)
    if (result.notes.length > 0) {
      setPriceNotes(result.notes)
      setItems(result.items)
      localStorage.setItem(cartKey, JSON.stringify(result.items))
    }
  }

  const totalCents = cartTotalCents(items)

  const handleAuth = async (e: FormEvent) => {
    e.preventDefault()
    setErrorMsg('')
    try {
      if (mode === 'register') {
        const result = await registerCustomer({
          variables: { email, password, fullName },
        })
        const token = result.data?.registerCustomer.token
        if (!token) return
        localStorage.setItem('customerToken', token)
        localStorage.setItem('customerRefreshToken', COOKIE_SESSION) // refresh token is in an httpOnly cookie
        setCustomerToken(token)
      } else {
        const result = await loginCustomer({
          variables: { email, password },
        })
        const token = result.data?.loginCustomer.token
        if (!token) return
        localStorage.setItem('customerToken', token)
        localStorage.setItem('customerRefreshToken', COOKIE_SESSION) // refresh token is in an httpOnly cookie
        setCustomerToken(token)
      }
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Something went wrong, please try again.')
    }
  }

  const handlePlaceOrder = async (e: FormEvent) => {
    e.preventDefault()
    setErrorMsg('')
    const problem = addressError(shipping)
    if (problem) {
      setErrorMsg(problem)
      return
    }
    try {
      const idempotencyKey = orderKeyFor(cartKey, items)
      // The slug comes from the URL, so it is sent as a variable, never
      // pasted into the query text.
      const storeRes = await client.query<{ storeBySlug: { id: string } | null }>({
        query: STORE_ID_QUERY,
        variables: { slug },
        fetchPolicy: 'network-only',
      })
      const storeId = storeRes.data?.storeBySlug?.id
      if (!storeId) {
        setErrorMsg('This store no longer exists.')
        return
      }

      const result = await createOrder({
        variables: {
          storeId,
          items: orderItems(items),
          idempotencyKey,
          shipping: cleanAddress(shipping),
          expectedTotal: totalCents / 100,
        },
        context: {
          headers: {
            authorization: `Bearer ${customerToken}`,
          },
        },
      })
      setOrderResult(result.data?.createOrder ?? null)
      localStorage.removeItem(cartKey)
      clearOrderKey(cartKey)
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Something went wrong, please try again.')
      // Prices or stock may have changed: show the cart as it is now.
      prices.refetch?.()
    }
  }

  const handleCustomerLogout = async () => {
    await logoutSession(CUSTOMER_SESSION)
    navigate('/explore')
  }

  if (orderResult) {
    return (
      <div style={{ maxWidth: '500px', margin: '80px auto', textAlign: 'center' }}>
        <div className="card">
          <h2>Order Placed!</h2>
          <p>Order #{orderResult.id}</p>
          <p>Total: ${formatMoney(toCents(Number(orderResult.total)))}</p>
          <p>Status: {orderResult.status}</p>
          <div style={{ display: 'flex', gap: '10px', justifyContent: 'center' }}>
            <Link to={`/store/${slug}`}>
              <button>Back to Store</button>
            </Link>
            <Link to="/my-orders">
              <button className="secondary">View My Orders</button>
            </Link>
          </div>
        </div>
      </div>
    )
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
          {customerToken && <SessionIndicator token={customerToken} />}
          {isOwnerLoggedIn && !customerToken && ownerToken && <SessionIndicator token={ownerToken} />}
          <BackButton to={`/store/${slug}/cart`} label="Back to cart" />
          <BackButton to="/explore" label="Explore Stores" />
          {isOwnerLoggedIn && !customerToken && <BackButton to="/dashboard" label="Back to Dashboard" />}
          {customerToken && (
            <button className="secondary" onClick={handleCustomerLogout}>
              Logout
            </button>
          )}
        </div>
      </nav>

      <div style={{ maxWidth: '600px', margin: '0 auto', padding: '40px 20px' }}>
        <h1>Checkout</h1>

        {priceNotes.length > 0 && (
          <div className="card" role="status" style={{ borderColor: 'var(--color-warning, #b45309)' }}>
            <strong>Your cart was updated</strong>
            <ul style={{ margin: '8px 0 0', paddingLeft: '20px' }}>
              {priceNotes.map((n) => (
                <li key={n}>{n}</li>
              ))}
            </ul>
          </div>
        )}

        <div className="card">
          <h3>Order Summary</h3>
          {items.map((item) => (
            <div key={item.id} style={{ display: 'flex', alignItems: 'center', gap: '12px', padding: '8px 0', borderBottom: '1px solid var(--color-border)' }}>
              {item.imageUrl ? (
                <img src={item.imageUrl} alt={item.name} width="44" height="44" style={{ borderRadius: '6px', objectFit: 'cover' }} />
              ) : (
                <div style={{ width: '44px', height: '44px', borderRadius: '6px', background: 'var(--color-border)' }} />
              )}
              <span style={{ flex: 1 }}>{item.name} x {item.quantity}</span>
              <span>${formatMoney(toCents(item.price) * item.quantity)}</span>
            </div>
          ))}
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              paddingTop: '10px',
              fontWeight: 700,
              marginTop: '10px',
            }}
          >
            <span>Total</span>
            <span>${formatMoney(totalCents)}</span>
          </div>
        </div>

        {!customerToken ? (
          <div className="card">
            <h3>{mode === 'login' ? 'Log In' : 'Create Your Customer Account'}</h3>
            {mode === 'register' && (
              <p style={{ fontSize: '13px', color: 'var(--color-muted)', marginTop: '-8px', marginBottom: '12px' }}>
                You're creating a customer account to complete this purchase
              </p>
            )}
            <form onSubmit={handleAuth} autoComplete="off">
              {mode === 'register' && (
                <div style={{ marginBottom: '12px' }}>
                  <label htmlFor="checkout-full-name">Full Name</label>
                  <br />
                  <input
                    id="checkout-full-name"
                    value={fullName}
                    onChange={(e) => setFullName(e.target.value)}
                    required
                    autoComplete="off"
                    style={{ width: '100%' }}
                  />
                </div>
              )}
              <div style={{ marginBottom: '12px' }}>
                <label htmlFor="checkout-email">Email</label>
                <br />
                <input
                  id="checkout-email"
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  required
                  autoComplete="off"
                  style={{ width: '100%' }}
                />
              </div>
              <div style={{ marginBottom: '16px' }}>
                <label htmlFor="checkout-password">Password</label>
                <br />
                <div style={{ position: 'relative' }}>
                  <input
                    id="checkout-password"
                    type={showPassword ? 'text' : 'password'}
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    required
                    autoComplete="new-password"
                    style={{ width: '100%', paddingRight: '36px' }}
                  />
                  <span
                    onClick={() => setShowPassword(!showPassword)}
                    style={{
                      position: 'absolute',
                      right: '10px',
                      top: '50%',
                      transform: 'translateY(-50%)',
                      cursor: 'pointer',
                      fontSize: '16px',
                    }}
                  >
                    {showPassword ? '🙈' : '👁️'}
                  </span>
                </div>
              </div>
              <button type="submit" disabled={registering || loggingIn} style={{ width: '100%' }}>
                {mode === 'login' ? 'Log In' : 'Create Account'}
              </button>
            </form>
            <p style={{ marginTop: '12px', fontSize: '14px' }}>
              {mode === 'login' ? 'No account yet? ' : 'Already have an account? '}
              <button
                type="button"
                className="secondary"
                onClick={() => setMode(mode === 'login' ? 'register' : 'login')}
                style={{ padding: '2px 10px', fontSize: '13px' }}
              >
                {mode === 'login' ? 'Create one' : 'Log in'}
              </button>
            </p>
          </div>
        ) : (
          <div className="card">
            <p style={{ fontSize: '13px', color: 'var(--color-muted)', marginBottom: '10px' }}>
              Logged in as <strong>{email || 'customer'}</strong>
            </p>
            <form onSubmit={handlePlaceOrder} noValidate>
              <ShippingForm value={shipping} onChange={setShipping} />
              <button type="submit" disabled={ordering} style={{ width: '100%' }}>
                {ordering ? 'Placing order...' : 'Place Order'}
              </button>
            </form>
          </div>
        )}

        {errorMsg && (
          <p role="alert" style={{ color: 'var(--color-error)', marginTop: '12px' }}>{errorMsg}</p>
        )}
      </div>
    </div>
  )
}

export default Checkout