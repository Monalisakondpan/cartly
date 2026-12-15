import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({ useMutation: vi.fn() }))
import { useMutation } from '@apollo/client/react'
import VerifyEmail from './VerifyEmail'
import { fake } from './test/fakes'

const verify = vi.fn()

function renderAt(url: string) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <VerifyEmail />
    </MemoryRouter>,
  )
}

describe('VerifyEmail', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useMutation).mockReturnValue(fake([verify, { loading: false }]))
  })

  it('confirms only when the user presses the button, with the token from the link', async () => {
    verify.mockResolvedValue({ data: { verifyEmail: true } })
    renderAt('/verify-email?token=abc123')
    expect(verify).not.toHaveBeenCalled()
    await userEvent.click(screen.getByRole('button', { name: 'Confirm my email' }))
    expect(verify).toHaveBeenCalledWith({ variables: { token: 'abc123' } })
    expect(await screen.findByRole('status')).toHaveTextContent('confirmed')
  })

  it('shows the server reason for an expired link', async () => {
    verify.mockRejectedValue(new Error('this confirmation link is invalid or has expired'))
    renderAt('/verify-email?token=old')
    await userEvent.click(screen.getByRole('button', { name: 'Confirm my email' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid or has expired')
  })

  it('explains an incomplete link', () => {
    renderAt('/verify-email')
    expect(screen.getByRole('alert')).toHaveTextContent('incomplete')
  })
})
