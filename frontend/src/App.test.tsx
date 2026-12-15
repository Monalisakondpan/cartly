import { describe, it, expect, beforeEach, vi } from 'vitest'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

// Every page is replaced by a stub naming it: these tests check routing and
// the login guards, not the pages (they have their own tests).
vi.mock('./main', () => ({ client: { clearStore: vi.fn() } }))
vi.mock('./SessionIndicator', () => ({ default: () => null }))
vi.mock('./LandingPage', () => ({ default: () => <p>Landing page</p> }))
vi.mock('./StoreDashboard', () => ({ default: () => <p>Store dashboard</p> }))
vi.mock('./AdminDashboard', () => ({ default: () => <p>Admin dashboard</p> }))
vi.mock('./ExploreStores', () => ({ default: () => <p>Explore page</p> }))
vi.mock('./NotFound', () => ({ default: () => <p>Not found page</p> }))
vi.mock('./Storefront', () => ({ default: () => <p>Storefront page</p> }))
vi.mock('./Login', () => ({
  default: ({ onLoginSuccess }: { onLoginSuccess: (t: string) => void }) => (
    <button onClick={() => onLoginSuccess('fresh-token')}>Fake login</button>
  ),
}))
vi.mock('./AdminLogin', () => ({ default: () => <p>Admin login page</p> }))
vi.mock('./session', async (importOriginal) => ({
  ...(await importOriginal<typeof import('./session')>()),
  logoutSession: vi.fn(async () => {
    localStorage.removeItem('token')
  }),
}))
import App from './App'
import { SESSION_ENDED_EVENT } from './session'

function renderAt(path: string) {
  window.history.pushState({}, '', path)
  return render(<App />)
}

describe('App routes', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('opens public pages without a login', async () => {
    renderAt('/explore')
    expect(await screen.findByText('Explore page')).toBeInTheDocument()
  })

  it('opens a store page from its link', async () => {
    renderAt('/store/tea')
    expect(await screen.findByText('Storefront page')).toBeInTheDocument()
  })

  it('shows "not found" for an unknown address', async () => {
    renderAt('/no/such/page')
    expect(await screen.findByText('Not found page')).toBeInTheDocument()
  })

  it('sends a logged-out seller from the dashboard to login', async () => {
    renderAt('/dashboard')
    expect(await screen.findByRole('button', { name: 'Fake login' })).toBeInTheDocument()
    expect(window.location.pathname).toBe('/login')
  })

  it('sends a logged-out admin to the admin login', async () => {
    renderAt('/admin')
    expect(await screen.findByText('Admin login page')).toBeInTheDocument()
    expect(window.location.pathname).toBe('/admin/login')
  })

  it('shows the dashboard to a logged-in seller and logs out', async () => {
    localStorage.setItem('token', 'seller-token')
    renderAt('/dashboard')
    expect(await screen.findByText('Store dashboard')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Logout' }))
    expect(await screen.findByRole('button', { name: 'Fake login' })).toBeInTheDocument()
  })

  it('opens the dashboard right after logging in', async () => {
    renderAt('/login')
    await userEvent.click(await screen.findByRole('button', { name: 'Fake login' }))
    expect(localStorage.getItem('token')).toBe('fresh-token')
    act(() => window.history.pushState({}, '', '/dashboard'))
    act(() => window.dispatchEvent(new PopStateEvent('popstate')))
    expect(await screen.findByText('Store dashboard')).toBeInTheDocument()
  })

  it('leaves the dashboard when the session ends in the background', async () => {
    localStorage.setItem('token', 'seller-token')
    renderAt('/dashboard')
    expect(await screen.findByText('Store dashboard')).toBeInTheDocument()
    localStorage.removeItem('token')
    act(() => {
      window.dispatchEvent(new Event(SESSION_ENDED_EVENT))
    })
    expect(await screen.findByRole('button', { name: 'Fake login' })).toBeInTheDocument()
  })
})
