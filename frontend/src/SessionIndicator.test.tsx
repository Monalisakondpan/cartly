import { describe, it, expect, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import SessionIndicator from './SessionIndicator'

vi.mock('@apollo/client/react', () => ({
  useQuery: vi.fn(),
}))

import { useQuery } from '@apollo/client/react'
import { fake } from './test/fakes'

describe('SessionIndicator', () => {
  it('renders nothing when there is no user data', () => {
    vi.mocked(useQuery).mockReturnValue(fake({ data: undefined }))

    const { container } = render(<SessionIndicator token="fake-token" />, { wrapper: MemoryRouter })
    expect(container).toBeEmptyDOMElement()
  })

  it('shows the name and "Seller" label for an owner', () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { me: { email: 'owner@test.com', role: 'owner', name: 'Jane Doe' } },
    }))

    render(<SessionIndicator token="fake-token" />, { wrapper: MemoryRouter })
    expect(screen.getByText('Jane Doe (Seller)')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Jane Doe (Seller)' })).toHaveAttribute('href', '/account/seller')
  })

  it('falls back to email when name is null', () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { me: { email: 'owner@test.com', role: 'owner', name: null } },
    }))

    render(<SessionIndicator token="fake-token" />, { wrapper: MemoryRouter })
    expect(screen.getByText('owner@test.com (Seller)')).toBeInTheDocument()
  })

  it('shows "Customer" label for a customer role', () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { me: { email: 'buyer@test.com', role: 'customer', name: 'John Buyer' } },
    }))

    render(<SessionIndicator token="fake-token" />, { wrapper: MemoryRouter })
    expect(screen.getByText('John Buyer (Customer)')).toBeInTheDocument()
  })

  it('shows "Admin" label for an admin role', () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { me: { email: 'admin@test.com', role: 'admin', name: null } },
    }))

    render(<SessionIndicator token="fake-token" />, { wrapper: MemoryRouter })
    expect(screen.getByText('admin@test.com (Admin)')).toBeInTheDocument()
  })
})