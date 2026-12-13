import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

vi.mock('./SessionIndicator', () => ({ default: () => null }))
vi.mock('@apollo/client/react', () => ({
  useMutation: vi.fn(),
  useApolloClient: vi.fn(),
}))

import { useApolloClient, useMutation } from '@apollo/client/react'
import Checkout from './Checkout'
import { fake, operationName } from './test/fakes'
import type { DocumentNode } from 'graphql'

const createOrder = vi.fn()
const query = vi.fn()

function renderCheckout(slug = 'demo') {
  return render(
    <MemoryRouter initialEntries={[`/store/${slug}/checkout`]}>
      <Routes>
        <Route path="/store/:slug/checkout" element={<Checkout />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Checkout', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    sessionStorage.clear()
    localStorage.setItem('customerToken', 'customer-token')
    localStorage.setItem('cart_demo', JSON.stringify([{ id: '5', name: 'Mug', price: 19.99, quantity: 3 }]))
    vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => {
      const name = operationName(doc)
      return [name === 'CreateOrder' ? createOrder : vi.fn(), { loading: false }]
    }))
    vi.mocked(useApolloClient).mockReturnValue(fake({ query }))
    query.mockResolvedValue({ data: { storeBySlug: { id: '42' } } })
  })

  it('places the order with the cart items and the store from the URL', async () => {
    createOrder.mockResolvedValue({ data: { createOrder: { id: '100', status: 'pending', total: 59.97 } } })
    renderCheckout()
    expect(screen.getAllByText('$59.97')).toHaveLength(2) // line total and order total
    await userEvent.click(screen.getByText('Place Order'))

    await screen.findByText('Order Placed!')
    expect(query).toHaveBeenCalledWith(expect.objectContaining({ variables: { slug: 'demo' } }))
    const vars = createOrder.mock.calls[0][0].variables
    expect(vars.storeId).toBe('42')
    expect(vars.items).toEqual([{ productId: '5', quantity: 3 }])
    expect(vars.idempotencyKey).toBeTruthy()
    expect(localStorage.getItem('cart_demo')).toBeNull()
  })

  it('reuses the same idempotency key when retrying after an error', async () => {
    createOrder
      .mockRejectedValueOnce(new Error('insufficient stock for product 5: requested 3, available 1'))
      .mockResolvedValueOnce({ data: { createOrder: { id: '101', status: 'pending', total: 59.97 } } })
    renderCheckout()

    await userEvent.click(screen.getByText('Place Order'))
    expect(await screen.findByText(/insufficient stock/)).toBeInTheDocument()
    await userEvent.click(screen.getByText('Place Order'))
    await screen.findByText('Order Placed!')

    const [first, second] = createOrder.mock.calls.map((c) => c[0].variables.idempotencyKey)
    expect(first).toBe(second)
  })

  it('sends a hostile slug as a variable, never inside the query text', async () => {
    const hostile = 'x") { id } __schema { types { name } } #'
    localStorage.setItem(`cart_${hostile}`, JSON.stringify([{ id: '5', name: 'Mug', price: 1, quantity: 1 }]))
    createOrder.mockResolvedValue({ data: { createOrder: { id: '1', status: 'pending', total: 1 } } })
    renderCheckout(encodeURIComponent(hostile))
    await userEvent.click(screen.getByText('Place Order'))
    await waitFor(() => expect(query).toHaveBeenCalled())
    const call = query.mock.calls[0][0]
    expect(call.variables.slug).toBe(hostile)
    expect(call.query.loc.source.body).not.toContain(hostile)
  })

  it('tells the user when the store is gone', async () => {
    query.mockResolvedValue({ data: { storeBySlug: null } })
    renderCheckout()
    await userEvent.click(screen.getByText('Place Order'))
    expect(await screen.findByText('This store no longer exists.')).toBeInTheDocument()
    expect(createOrder).not.toHaveBeenCalled()
  })
})
