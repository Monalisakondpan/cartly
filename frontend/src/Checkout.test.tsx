import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

vi.mock('./SessionIndicator', () => ({ default: () => null }))
vi.mock('@apollo/client/react', () => ({
  useMutation: vi.fn(),
  useApolloClient: vi.fn(),
  useQuery: vi.fn(),
}))

import { useApolloClient, useMutation, useQuery } from '@apollo/client/react'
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

async function fillAddress() {
  await userEvent.type(screen.getByLabelText('Recipient name'), 'Asha Rao')
  await userEvent.type(screen.getByLabelText('Phone'), '+91 98765 43210')
  await userEvent.type(screen.getByLabelText('Address line 1'), ' 12 MG Road ')
  await userEvent.type(screen.getByLabelText('City'), 'Bengaluru')
  await userEvent.type(screen.getByLabelText('Postal code'), '560001')
  await userEvent.type(screen.getByLabelText('Country'), 'India')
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
    // The store's current prices match the cart unless a test says otherwise.
    const currentPrices = [{ id: '5', name: 'Mug', price: 19.99, stockQuantity: 10 }]
    vi.mocked(useQuery).mockReturnValue(fake({ data: { cartProducts: currentPrices }, refetch: vi.fn() }))
  })

  it('shows the current price before paying and sends the total the customer saw', async () => {
    const currentPrices = [{ id: '5', name: 'Mug', price: 21, stockQuantity: 2 }]
    vi.mocked(useQuery).mockReturnValue(fake({ data: { cartProducts: currentPrices }, refetch: vi.fn() }))
    createOrder.mockResolvedValue({ data: { createOrder: { id: '101', status: 'pending', total: 42 } } })
    renderCheckout()

    expect(screen.getByRole('status')).toHaveTextContent('The price of Mug changed from $19.99 to $21.00.')
    expect(screen.getByRole('status')).toHaveTextContent('Only 2 of Mug left')
    expect(screen.getAllByText('$42.00')).toHaveLength(2)
    expect(JSON.parse(localStorage.getItem('cart_demo')!)[0]).toMatchObject({ price: 21, quantity: 2 })

    await fillAddress()
    await userEvent.click(screen.getByText('Place Order'))
    await waitFor(() => expect(createOrder).toHaveBeenCalled())
    expect(createOrder.mock.calls[0][0].variables.expectedTotal).toBe(42)
  })

  it('places the order with the cart items and the store from the URL', async () => {
    createOrder.mockResolvedValue({ data: { createOrder: { id: '100', status: 'pending', total: 59.97 } } })
    renderCheckout()
    expect(screen.getAllByText('$59.97')).toHaveLength(2) // line total and order total
    await fillAddress()
    await userEvent.click(screen.getByText('Place Order'))

    await screen.findByText('Order Placed!')
    expect(query).toHaveBeenCalledWith(expect.objectContaining({ variables: { slug: 'demo' } }))
    const vars = createOrder.mock.calls[0][0].variables
    expect(vars.storeId).toBe('42')
    expect(vars.items).toEqual([{ productId: '5', quantity: 3 }])
    expect(vars.idempotencyKey).toBeTruthy()
    expect(vars.shipping).toEqual({
      fullName: 'Asha Rao',
      phone: '+91 98765 43210',
      line1: '12 MG Road',
      line2: null,
      city: 'Bengaluru',
      postalCode: '560001',
      country: 'India',
    })
    expect(localStorage.getItem('cart_demo')).toBeNull()
  })

  it('reuses the same idempotency key when retrying after an error', async () => {
    createOrder
      .mockRejectedValueOnce(new Error('insufficient stock for product 5: requested 3, available 1'))
      .mockResolvedValueOnce({ data: { createOrder: { id: '101', status: 'pending', total: 59.97 } } })
    renderCheckout()

    await fillAddress()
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
    await fillAddress()
    await userEvent.click(screen.getByText('Place Order'))
    await waitFor(() => expect(query).toHaveBeenCalled())
    const call = query.mock.calls[0][0]
    expect(call.variables.slug).toBe(hostile)
    expect(call.query.loc.source.body).not.toContain(hostile)
  })

  it('tells the user when the store is gone', async () => {
    query.mockResolvedValue({ data: { storeBySlug: null } })
    renderCheckout()
    await fillAddress()
    await userEvent.click(screen.getByText('Place Order'))
    expect(await screen.findByText('This store no longer exists.')).toBeInTheDocument()
    expect(createOrder).not.toHaveBeenCalled()
  })

  it('asks for a delivery address before sending the order', async () => {
    renderCheckout()
    await userEvent.click(screen.getByText('Place Order'))
    expect(await screen.findByText('Recipient name is required')).toBeInTheDocument()
    await fillAddress()
    await userEvent.clear(screen.getByLabelText('Phone'))
    await userEvent.type(screen.getByLabelText('Phone'), 'call me')
    await userEvent.click(screen.getByText('Place Order'))
    expect(await screen.findByText(/Enter a phone number/)).toBeInTheDocument()
    expect(query).not.toHaveBeenCalled()
    expect(createOrder).not.toHaveBeenCalled()
  })
})
