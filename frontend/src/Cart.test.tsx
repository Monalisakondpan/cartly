import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

vi.mock('./SessionIndicator', () => ({ default: () => null }))
import Cart from './Cart'

function renderCart() {
  return render(
    <MemoryRouter initialEntries={['/store/demo/cart']}>
      <Routes>
        <Route path="/store/:slug/cart" element={<Cart />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Cart', () => {
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('cart_demo', JSON.stringify([
      { id: '1', name: 'Mug', price: 19.99, quantity: 2, imageUrl: null },
      { id: '2', name: 'Towel', price: 0.1, quantity: 1, imageUrl: null },
    ]))
  })

  it('shows an exact total', () => {
    renderCart()
    expect(screen.getByText('$40.08')).toBeInTheDocument()
    expect(screen.getByText('$19.99 each')).toBeInTheDocument()
  })

  it('does not let a quantity go below 1', async () => {
    renderCart()
    const input = screen.getByLabelText('Quantity of Mug')
    await userEvent.clear(input)
    await userEvent.type(input, '-4')
    const saved = JSON.parse(localStorage.getItem('cart_demo')!)
    expect(saved[0].quantity).toBeGreaterThanOrEqual(1)
  })

  it('removes an item and updates storage', async () => {
    renderCart()
    await userEvent.click(screen.getAllByText('Remove')[1])
    expect(screen.queryByText('Towel')).not.toBeInTheDocument()
    expect(JSON.parse(localStorage.getItem('cart_demo')!)).toHaveLength(1)
    expect(screen.getByText('$39.98')).toBeInTheDocument()
  })

  it('shows the empty state for a corrupted cart instead of crashing', () => {
    localStorage.setItem('cart_demo', '{broken')
    renderCart()
    expect(screen.getByText('Your cart is empty.')).toBeInTheDocument()
  })
})
