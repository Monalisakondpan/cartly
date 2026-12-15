import { lazy, Suspense, useEffect, useState } from 'react'
import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom'
import { client } from './main'
import LandingPage from './LandingPage'
import BackButton from './BackButton'
import SessionIndicator from './SessionIndicator'
import { ADMIN_SESSION, OWNER_SESSION, SESSION_ENDED_EVENT, logoutSession } from './session'

// Each page is its own file, downloaded the first time it is opened, so the
// landing page loads without the code for the dashboards, admin and checkout.
const Login = lazy(() => import('./Login'))
const Register = lazy(() => import('./Register'))
const StoreDashboard = lazy(() => import('./StoreDashboard'))
const Storefront = lazy(() => import('./Storefront'))
const ProductDetail = lazy(() => import('./ProductDetail'))
const Cart = lazy(() => import('./Cart'))
const Checkout = lazy(() => import('./Checkout'))
const Terms = lazy(() => import('./Terms'))
const Privacy = lazy(() => import('./Privacy'))
const AdminLogin = lazy(() => import('./AdminLogin'))
const AdminDashboard = lazy(() => import('./AdminDashboard'))
const ExploreStores = lazy(() => import('./ExploreStores'))
const ForgotPassword = lazy(() => import('./ForgotPassword'))
const ResetPassword = lazy(() => import('./ResetPassword'))
const VerifyEmail = lazy(() => import('./VerifyEmail'))
const CustomerOrders = lazy(() => import('./CustomerOrders'))
const Account = lazy(() => import('./Account'))
const NotFound = lazy(() => import('./NotFound'))

function PageLoading() {
  return (
    <p role="status" style={{ textAlign: 'center', marginTop: '60px' }}>
      Loading…
    </p>
  )
}

function App() {
  const [token, setToken] = useState<string | null>(localStorage.getItem('token'))
  const [adminToken, setAdminToken] = useState<string | null>(localStorage.getItem('adminToken'))

  // When a session ends (the server refused to refresh it, or another tab
  // logged out), drop it here too, so the dashboard sends you to login
  // instead of staying on screen with every action failing.
  useEffect(() => {
    const sync = () => {
      setToken(localStorage.getItem('token'))
      setAdminToken(localStorage.getItem('adminToken'))
    }
    const onStorage = (e: StorageEvent) => {
      if (e.key === null || e.key === 'token' || e.key === 'adminToken') sync()
    }
    window.addEventListener(SESSION_ENDED_EVENT, sync)
    window.addEventListener('storage', onStorage)
    return () => {
      window.removeEventListener(SESSION_ENDED_EVENT, sync)
      window.removeEventListener('storage', onStorage)
    }
  }, [])

  const handleLoginSuccess = (newToken: string) => {
    localStorage.setItem('token', newToken)
    setToken(newToken)
    client.clearStore()
  }

  const handleLogout = async () => {
    // Revoke the refresh token on the server, not just in this browser.
    await logoutSession(OWNER_SESSION)
    setToken(null)
    client.clearStore()
  }

  const handleAdminLoginSuccess = (newToken: string) => {
    localStorage.setItem('adminToken', newToken)
    setAdminToken(newToken)
    client.clearStore()
  }

  const handleAdminLogout = async () => {
    await logoutSession(ADMIN_SESSION)
    setAdminToken(null)
    client.clearStore()
  }

  return (
    <BrowserRouter>
      <Suspense fallback={<PageLoading />}>
        <Routes>
          <Route path="/" element={<LandingPage />} />
          <Route path="/explore" element={<ExploreStores />} />
          <Route path="/store/:slug" element={<Storefront />} />
          <Route path="/store/:slug/product/:productSlug" element={<ProductDetail />} />
          <Route path="/store/:slug/cart" element={<Cart />} />
          <Route path="/store/:slug/checkout" element={<Checkout />} />
          <Route path="/my-orders" element={<CustomerOrders />} />
          <Route path="/account/:role" element={<Account />} />
          <Route path="/login" element={<Login onLoginSuccess={handleLoginSuccess} />} />
          <Route path="/register" element={<Register onLoginSuccess={handleLoginSuccess} />} />
          <Route path="/forgot-password" element={<ForgotPassword />} />
          <Route path="/reset-password" element={<ResetPassword />} />
          <Route path="/verify-email" element={<VerifyEmail />} />
          <Route path="/terms" element={<Terms />} />
          <Route path="/privacy" element={<Privacy />} />
          <Route path="/admin/login" element={<AdminLogin onLoginSuccess={handleAdminLoginSuccess} />} />
          <Route
            path="/admin"
            element={adminToken ? <AdminDashboard onLogout={handleAdminLogout} /> : <Navigate to="/admin/login" />}
          />
          <Route
            path="/dashboard"
            element={
              token ? (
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
                    <h1
                      style={{
                        color: 'white',
                        margin: 0,
                        fontSize: '22px',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px',
                      }}
                    >
                      <img src="/logo.jpg" alt="Cartly" style={{ height: '36px', borderRadius: '4px' }} />
                      Cartly
                    </h1>
                    <div
                      style={{
                        display: 'flex',
                        gap: '12px',
                        alignItems: 'center',
                      }}
                    >
                      <SessionIndicator token={token} />
                      <BackButton to="/" label="Home" />
                      <button className="secondary" onClick={handleLogout}>
                        Logout
                      </button>
                    </div>
                  </header>
                  <div
                    className="fade-in"
                    style={{
                      maxWidth: '900px',
                      margin: '0 auto',
                      padding: '32px 20px',
                    }}
                  >
                    <StoreDashboard />
                  </div>
                </div>
              ) : (
                <Navigate to="/login" />
              )
            }
          />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </Suspense>
    </BrowserRouter>
  )
}

export default App
