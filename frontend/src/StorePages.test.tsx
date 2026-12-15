import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import type { DocumentNode } from 'graphql'

vi.mock('@apollo/client/react', () => ({ useQuery: vi.fn(), useMutation: vi.fn() }))
// The dashboard's sub-panels have their own tests.
vi.mock('./ProductManager', () => ({ default: () => <p>Product manager</p> }))
vi.mock('./OrderList', () => ({ default: () => <p>Order list</p> }))
vi.mock('./AgentAuditPanel', () => ({ default: () => <p>Audit panel</p> }))
vi.mock('./SessionIndicator', () => ({ default: () => null }))
import { useMutation, useQuery } from '@apollo/client/react'
import ProductDetail from './ProductDetail'
import StoreDashboard from './StoreDashboard'
import ExploreStores from './ExploreStores'
import { fake, operationName, type QueryOptions } from './test/fakes'

type QueryResult = { data?: unknown; loading?: boolean; error?: Error; refetch?: () => void }
const queries: Record<string, QueryResult> = {}
const queryCalls: Record<string, QueryOptions[]> = {}
const mutations: Record<string, ReturnType<typeof vi.fn>> = {}

function mutation(name: string) {
  mutations[name] ??= vi.fn()
  return mutations[name]
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  for (const o of [queries, queryCalls, mutations]) for (const k of Object.keys(o)) delete o[k]
  vi.mocked(useQuery).mockImplementation(fake((doc: DocumentNode, options: QueryOptions) => {
    const name = operationName(doc) ?? ''
    ;(queryCalls[name] ??= []).push(options)
    return { loading: false, refetch: vi.fn(), ...queries[name] }
  }))
  vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => [mutation(operationName(doc) ?? ''), { loading: false }]))
  vi.spyOn(window, 'alert').mockImplementation(() => {})
  vi.spyOn(window, 'confirm').mockReturnValue(true)
})

function renderRoutes(path: string, routes: Record<string, React.ReactElement>) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        {Object.entries(routes).map(([p, el]) => <Route key={p} path={p} element={el} />)}
      </Routes>
    </MemoryRouter>,
  )
}

describe('ProductDetail', () => {
  const store = { id: 's1', name: 'Mugs & Co', slug: 'mugs' }
  const product = { id: 'p1', name: 'Blue Mug', slug: 'blue-mug', description: 'Holds tea.', price: 9.9, stockQuantity: 3, imageUrl: null }

  function renderProduct() {
    return renderRoutes('/store/mugs/product/blue-mug', {
      '/store/:slug/product/:productSlug': <ProductDetail />,
      '/store/:slug/checkout': <p>Checkout page</p>,
    })
  }

  it('shows the product with a formatted price and stock', () => {
    queries.StoreBySlug = { data: { storeBySlug: store } }
    queries.ProductBySlug = { data: { productBySlug: product } }
    renderProduct()
    expect(screen.getByText('Blue Mug', { selector: 'h1, h2' })).toBeInTheDocument()
    expect(screen.getByText('$9.90')).toBeInTheDocument()
    expect(screen.getByText('3 in stock')).toBeInTheDocument()
    expect(queryCalls.ProductBySlug.at(-1)?.variables).toEqual({ storeId: 's1', slug: 'blue-mug' })
  })

  it('never lets the quantity go above the stock or below 1', async () => {
    queries.StoreBySlug = { data: { storeBySlug: store } }
    queries.ProductBySlug = { data: { productBySlug: product } }
    renderProduct()
    await userEvent.click(screen.getByLabelText('Decrease quantity'))
    expect(screen.getByLabelText('Quantity 1')).toBeInTheDocument()
    for (let i = 0; i < 5; i++) await userEvent.click(screen.getByLabelText('Increase quantity'))
    expect(screen.getByLabelText('Quantity 3')).toBeInTheDocument()
  })

  it('adds to the cart only what is still in stock', async () => {
    queries.StoreBySlug = { data: { storeBySlug: store } }
    queries.ProductBySlug = { data: { productBySlug: product } }
    localStorage.setItem('cart_mugs', JSON.stringify([{ ...product, quantity: 2 }]))
    renderProduct()
    await userEvent.click(screen.getByLabelText('Increase quantity'))
    await userEvent.click(screen.getByRole('button', { name: 'Add to Cart' }))
    expect(window.alert).toHaveBeenCalledWith(expect.stringContaining('Added 1 × Blue Mug'))
    const cart = JSON.parse(localStorage.getItem('cart_mugs') ?? '[]')
    expect(cart[0].quantity).toBe(3)
  })

  it('Buy Now adds the item and opens checkout', async () => {
    queries.StoreBySlug = { data: { storeBySlug: store } }
    queries.ProductBySlug = { data: { productBySlug: product } }
    renderProduct()
    await userEvent.click(screen.getByRole('button', { name: 'Buy Now' }))
    expect(await screen.findByText('Checkout page')).toBeInTheDocument()
    expect(JSON.parse(localStorage.getItem('cart_mugs') ?? '[]')).toHaveLength(1)
  })

  it('hides the buttons when the product is out of stock', () => {
    queries.StoreBySlug = { data: { storeBySlug: store } }
    queries.ProductBySlug = { data: { productBySlug: { ...product, stockQuantity: 0 } } }
    renderProduct()
    expect(screen.getByText('Out of stock')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Add to Cart' })).not.toBeInTheDocument()
  })

  it('shows "page not found" for an unknown product', () => {
    queries.StoreBySlug = { data: { storeBySlug: store } }
    queries.ProductBySlug = { data: { productBySlug: null } }
    renderProduct()
    expect(screen.getByText('Page not found')).toBeInTheDocument()
  })
})

describe('StoreDashboard', () => {
  function renderDashboard() {
    return renderRoutes('/dashboard', { '/dashboard': <StoreDashboard />, '/': <p>Home page</p> })
  }

  it('offers to create a store, suggesting a slug from the name', async () => {
    const refetch = vi.fn()
    queries.MyStore = { data: { myStore: null }, refetch }
    mutation('CreateStore').mockResolvedValue({ data: {} })
    renderDashboard()
    await userEvent.type(screen.getByLabelText('Name:'), 'Tea Time Shop')
    expect(screen.getByLabelText('Slug:')).toHaveValue('tea-time-shop')
    await userEvent.click(screen.getByRole('button', { name: 'Create Store' }))
    expect(mutation('CreateStore')).toHaveBeenCalledWith({
      variables: { name: 'Tea Time Shop', slug: 'tea-time-shop', description: '' },
    })
    expect(refetch).toHaveBeenCalled()
  })

  it('shows why creating the store failed', async () => {
    queries.MyStore = { data: { myStore: null } }
    mutation('CreateStore').mockRejectedValue(new Error('please confirm your email address first'))
    renderDashboard()
    await userEvent.type(screen.getByLabelText('Name:'), 'Tea')
    await userEvent.click(screen.getByRole('button', { name: 'Create Store' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('confirm your email')
  })

  it('does not offer to create a store when loading it failed', async () => {
    const refetch = vi.fn()
    queries.MyStore = { error: new Error('Failed to fetch'), refetch }
    renderDashboard()
    expect(screen.queryByRole('button', { name: 'Create Store' })).not.toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('Could not load your store: Failed to fetch')
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(refetch).toHaveBeenCalled()
  })

  it('fills the edit form with the saved store and saves changes', async () => {
    queries.MyStore = { data: { myStore: { id: 's1', name: 'Tea', slug: 'tea', description: 'Leaves' } } }
    mutation('UpdateStore').mockResolvedValue({ data: {} })
    renderDashboard()
    expect(screen.getByText('Product manager')).toBeInTheDocument()
    const name = screen.getAllByLabelText('Name:')[0]
    expect(name).toHaveValue('Tea')
    await userEvent.clear(name)
    await userEvent.type(name, 'Tea House')
    await userEvent.click(screen.getByRole('button', { name: 'Save Changes' }))
    expect(mutation('UpdateStore')).toHaveBeenCalledWith({
      variables: { name: 'Tea House', slug: 'tea', description: 'Leaves' },
    })
  })

  it('closes the store only after confirming, and shows a failure', async () => {
    queries.MyStore = { data: { myStore: { id: 's1', name: 'Tea', slug: 'tea', description: '' } } }
    vi.mocked(window.confirm).mockReturnValueOnce(false)
    renderDashboard()
    await userEvent.click(screen.getByRole('button', { name: 'Close Store' }))
    expect(mutation('DeleteStore')).not.toHaveBeenCalled()

    mutation('DeleteStore').mockRejectedValueOnce(new Error('server busy'))
    await userEvent.click(screen.getByRole('button', { name: 'Close Store' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('server busy')

    mutation('DeleteStore').mockResolvedValueOnce({ data: { deleteStore: true } })
    await userEvent.click(screen.getByRole('button', { name: 'Close Store' }))
    expect(await screen.findByText('Home page')).toBeInTheDocument()
  })
})

describe('ExploreStores', () => {
  function renderExplore() {
    return renderRoutes('/explore', { '/explore': <ExploreStores /> })
  }

  it('lists stores with links to them', () => {
    queries.Stores = { data: { stores: [{ id: '1', name: 'Tea', slug: 'tea', description: 'Leaves' }] } }
    renderExplore()
    expect(screen.getByRole('link', { name: /Tea/ })).toHaveAttribute('href', '/store/tea')
    expect(queryCalls.Stores.at(-1)?.variables).toEqual({ limit: 21, offset: 0 })
  })

  it('pages through stores 20 at a time', async () => {
    const many = Array.from({ length: 21 }, (_, i) => ({ id: String(i), name: `Store ${i}`, slug: `s${i}`, description: '' }))
    queries.Stores = { data: { stores: many } }
    renderExplore()
    expect(screen.getAllByRole('link', { name: /Store \d+/ })).toHaveLength(20)
    await userEvent.click(screen.getByRole('button', { name: /next/i }))
    expect(queryCalls.Stores.at(-1)?.variables).toEqual({ limit: 21, offset: 20 })
  })

  it('says when there are no stores, and shows load errors', () => {
    queries.Stores = { data: { stores: [] } }
    const { unmount } = renderExplore()
    expect(screen.getByText('No stores yet. Check back soon!')).toBeInTheDocument()
    unmount()
    queries.Stores = { error: new Error('Failed to fetch') }
    renderExplore()
    expect(screen.getByRole('alert')).toHaveTextContent('Failed to fetch')
  })

  it('shows My Orders and Logout only to a logged-in customer', () => {
    queries.Stores = { data: { stores: [] } }
    localStorage.setItem('customerToken', 'cust')
    renderExplore()
    expect(screen.getByRole('button', { name: 'My Orders' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Logout' })).toBeInTheDocument()
  })
})
