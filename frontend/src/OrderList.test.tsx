import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

vi.mock('@apollo/client/react', () => ({ useQuery: vi.fn(), useMutation: vi.fn() }))
import { useQuery, useMutation } from '@apollo/client/react'
import OrderList from './OrderList'
import { fake } from './test/fakes'

const update = vi.fn()
const refetch = vi.fn()
const order = (id: string, status: string) => ({ id, status, total: 10, items: [{ productId: '1', quantity: 1, priceAtPurchase: 10 }] })

describe('OrderList', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useMutation).mockReturnValue(fake([update, { loading: false }]))
  })

  it('offers only the allowed next statuses', () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { myOrders: [order('1', 'paid'), order('2', 'shipped'), order('3', 'delivered')] },
      loading: false,
      refetch,
    }))
    render(<OrderList />)
    const paid = screen.getByLabelText('Status of order 1')
    expect(within(paid).getAllByRole('option').map((o) => o.textContent)).toEqual(['paid', 'shipped', 'cancelled'])
    const shipped = screen.getByLabelText('Status of order 2')
    expect(within(shipped).getAllByRole('option').map((o) => o.textContent)).toEqual(['shipped', 'delivered'])
    expect(screen.getByLabelText('Status of order 3')).toBeDisabled()
  })

  it('shows the server reason when a change is refused', async () => {
    update.mockRejectedValue(new Error("an order that is paid can't be changed to shipped"))
    vi.mocked(useQuery).mockReturnValue(fake({ data: { myOrders: [order('1', 'paid')] }, loading: false, refetch }))
    render(<OrderList />)
    await userEvent.selectOptions(screen.getByLabelText('Status of order 1'), 'shipped')
    expect(await screen.findByRole('alert')).toHaveTextContent("can't be changed")
  })

  it('asks before cancelling', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    vi.mocked(useQuery).mockReturnValue(fake({ data: { myOrders: [order('1', 'pending')] }, loading: false, refetch }))
    render(<OrderList />)
    await userEvent.selectOptions(screen.getByLabelText('Status of order 1'), 'cancelled')
    expect(update).not.toHaveBeenCalled()
  })

  it('shows where to ship each order and how to reach the buyer', () => {
    const withAddress = {
      ...order('1', 'paid'),
      customerEmail: 'asha@example.com',
      shipping: { fullName: 'Asha Rao', phone: '+91 98765 43210', line1: '12 MG Road', line2: null, city: 'Bengaluru', postalCode: '560001', country: 'India' },
    }
    vi.mocked(useQuery).mockReturnValue(fake({ data: { myOrders: [withAddress, order('2', 'shipped')] }, loading: false, refetch }))
    render(<OrderList />)
    expect(screen.getByText('Asha Rao')).toBeInTheDocument()
    expect(screen.getByText('Bengaluru 560001')).toBeInTheDocument()
    expect(screen.getByText('Phone: +91 98765 43210')).toBeInTheDocument()
    expect(screen.getByText('Email: asha@example.com')).toBeInTheDocument()
    expect(screen.getByText(/No address \(placed before/)).toBeInTheDocument()
  })
})
