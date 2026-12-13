import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({ useQuery: vi.fn(), useMutation: vi.fn() }))

import { useMutation, useQuery } from '@apollo/client/react'
import CustomerOrders, { type CustomerOrder } from './CustomerOrders'
import { ORDERS_PAGE_SIZE } from './pagination'
import { fake } from './test/fakes'
import type { QueryOptions } from './test/fakes'

function order(id: number): CustomerOrder {
  return {
    id: String(id),
    storeName: 'Demo Home Goods',
    createdAt: '2026-12-01T10:00:00Z',
    status: 'shipped',
    total: 25,
    items: [{ id: `i${id}`, productName: 'Ceramic Mug', quantity: 2, priceAtPurchase: 12.5 }],
  }
}

const cancel = vi.fn()

const renderPage = () => render(<MemoryRouter><CustomerOrders /></MemoryRouter>)

describe('CustomerOrders', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    vi.mocked(useMutation).mockReturnValue(fake([cancel, { loading: false }]))
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  it('asks a visitor who is not logged in to log in, without calling the API', () => {
    vi.mocked(useQuery).mockReturnValue(fake({ loading: false }))
    renderPage()
    expect(screen.getByText(/log in as a customer/i)).toBeInTheDocument()
    expect(vi.mocked(useQuery).mock.calls[0][1]).toMatchObject({ skip: true })
  })

  it('shows store, products, status and total, using the customer token', () => {
    localStorage.setItem('customerToken', 'cust-token')
    vi.mocked(useQuery).mockReturnValue(fake({ loading: false, data: { customerOrders: [order(7)] } }))
    renderPage()
    expect(screen.getByText(/Order #7 · Demo Home Goods/)).toBeInTheDocument()
    expect(screen.getByText(/Ceramic Mug × 2/)).toBeInTheDocument()
    expect(screen.getByText('Shipped')).toBeInTheDocument()
    expect(screen.getByText('Total: $25.00')).toBeInTheDocument()
    const opts = vi.mocked(useQuery).mock.calls[0][1] as QueryOptions
    expect(opts.context?.headers?.authorization).toBe('Bearer cust-token')
    expect(opts.variables).toEqual({ limit: ORDERS_PAGE_SIZE + 1, offset: 0 })
  })

  it('pages through orders', async () => {
    localStorage.setItem('customerToken', 'cust-token')
    const full = Array.from({ length: ORDERS_PAGE_SIZE + 1 }, (_, i) => order(100 - i))
    vi.mocked(useQuery).mockReturnValue(fake({ loading: false, data: { customerOrders: full } }))
    renderPage()
    // The extra row only tells us there is a next page; it is not shown.
    expect(screen.getAllByRole('listitem', { name: /^Order / })).toHaveLength(ORDERS_PAGE_SIZE)
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: 'Next' }))
    const last = vi.mocked(useQuery).mock.calls.at(-1)![1] as QueryOptions
    expect(last.variables?.offset).toBe(ORDERS_PAGE_SIZE)
  })

  it('shows an empty state', () => {
    localStorage.setItem('customerToken', 'cust-token')
    vi.mocked(useQuery).mockReturnValue(fake({ loading: false, data: { customerOrders: [] } }))
    renderPage()
    expect(screen.getByText(/haven't placed any orders/i)).toBeInTheDocument()
  })

  it('lets the customer cancel a pending order, and only a pending one', async () => {
    localStorage.setItem('customerToken', 'cust-token')
    const pending = { ...order(8), status: 'pending' }
    vi.mocked(useQuery).mockReturnValue(fake({ loading: false, data: { customerOrders: [pending, order(9)] } }))
    cancel.mockResolvedValue({ data: { cancelMyOrder: { id: '8', status: 'cancelled' } } })
    renderPage()

    expect(screen.queryByRole('button', { name: 'Cancel order 9' })).toBeNull() // shipped
    await userEvent.click(screen.getByRole('button', { name: 'Cancel order 8' }))
    expect(cancel).toHaveBeenCalledWith({ variables: { orderId: '8' }, context: { headers: { authorization: 'Bearer cust-token' } } })
  })

  it('explains why a cancel was refused', async () => {
    localStorage.setItem('customerToken', 'cust-token')
    vi.mocked(useQuery).mockReturnValue(fake({ loading: false, data: { customerOrders: [{ ...order(8), status: 'pending' }] } }))
    cancel.mockRejectedValue(new Error('an order that is paid can no longer be cancelled; contact the store'))
    renderPage()
    await userEvent.click(screen.getByRole('button', { name: 'Cancel order 8' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('contact the store')
  })
})
