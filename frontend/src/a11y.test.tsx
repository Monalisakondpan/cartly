import { describe, it, expect, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({
  useMutation: vi.fn(() => [vi.fn(), { loading: false }]),
  useQuery: vi.fn(() => ({ loading: false, data: undefined })),
}))

import Login from './Login'
import Register from './Register'

describe('form labels', () => {
  it('login fields are reachable by their visible label', async () => {
    render(<MemoryRouter><Login onLoginSuccess={() => {}} /></MemoryRouter>)
    const email = screen.getByLabelText('Email')
    expect(email).toHaveAttribute('type', 'email')
    expect(screen.getByLabelText('Password')).toBeInTheDocument()
    // Clicking a label focuses its field, as a screen reader user expects.
    await userEvent.click(screen.getByText('Email'))
    expect(email).toHaveFocus()
  })

  it('every label on the registration form points at a real field', () => {
    const { container } = render(<MemoryRouter><Register onLoginSuccess={() => {}} /></MemoryRouter>)
    const labels = container.querySelectorAll('label')
    expect(labels.length).toBeGreaterThan(0)
    for (const label of labels) {
      const id = label.getAttribute('for')
      expect(id, `label "${label.textContent}" has no for=`).toBeTruthy()
      expect(container.querySelector(`#${id}`), `no field with id ${id}`).not.toBeNull()
    }
  })
})
