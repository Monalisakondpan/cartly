import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({ useQuery: vi.fn(), useMutation: vi.fn() }))
import { useMutation, useQuery } from '@apollo/client/react'
import AdminDashboard from './AdminDashboard'
import { fake, operationName } from './test/fakes'
import type { DocumentNode } from 'graphql'

const setSuspended = vi.fn()
const refetch = vi.fn()

describe('AdminDashboard account suspension', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    localStorage.setItem('adminToken', 'admin-token')
    vi.mocked(useQuery).mockReturnValue(fake({
      loading: false,
      refetch,
      data: {
        platformStats: { totalStores: 0, totalOwners: 1, totalCustomers: 2, totalOrders: 0 },
        allStores: [],
        allOwners: [{ id: '3', email: 'seller@example.com', firstName: 'Sam', lastName: 'Lee', country: null, suspended: false }],
        allCustomers: [
          { id: '5', email: 'active@example.com', fullName: 'Ann', suspended: false },
          { id: '6', email: 'blocked@example.com', fullName: 'Bob', suspended: true },
        ],
        allOrders: [],
      },
    }))
    vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => [
      operationName(doc) === 'AdminSetAccountSuspended' ? setSuspended : vi.fn(),
      { loading: false },
    ]))
    setSuspended.mockResolvedValue({})
  })

  const renderPage = () => render(<MemoryRouter><AdminDashboard onLogout={vi.fn()} /></MemoryRouter>)

  it('suspends a seller after a warning about their store', async () => {
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(true)
    renderPage()
    await userEvent.click(screen.getByText('Owners'))
    await userEvent.click(screen.getByRole('button', { name: 'Suspend seller@example.com' }))
    expect(confirm.mock.calls[0][0]).toMatch(/store is hidden/)
    expect(setSuspended).toHaveBeenCalledWith({ variables: { role: 'owner', id: '3', suspended: true } })
    expect(refetch).toHaveBeenCalled()
  })

  it('shows suspended customers and can reactivate them', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    renderPage()
    await userEvent.click(screen.getByText('Customers'))
    expect(screen.getByText('Suspended')).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Reactivate blocked@example.com' }))
    expect(setSuspended).toHaveBeenCalledWith({ variables: { role: 'customer', id: '6', suspended: false } })
  })

  it('does nothing when the admin cancels', async () => {
    vi.spyOn(window, 'confirm').mockReturnValue(false)
    renderPage()
    await userEvent.click(screen.getByText('Customers'))
    await userEvent.click(screen.getByRole('button', { name: 'Suspend active@example.com' }))
    expect(setSuspended).not.toHaveBeenCalled()
  })
})
