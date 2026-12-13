import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({ useMutation: vi.fn() }))
import { useMutation } from '@apollo/client/react'
import Account from './Account'
import { fake } from './test/fakes'

const logoutAll = vi.fn()

function renderAccount(role: string) {
  return render(
    <MemoryRouter initialEntries={[`/account/${role}`]}>
      <Routes>
        <Route path="/account/:role" element={<Account />} />
        <Route path="/login" element={<p>Login page</p>} />
        <Route path="/admin/login" element={<p>Admin login page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Account', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    vi.mocked(useMutation).mockReturnValue(fake([logoutAll, { loading: false }]))
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  it('asks to log in when there is no session for that role', () => {
    renderAccount('seller')
    expect(screen.getByText('Log in to manage your account.')).toBeInTheDocument()
  })

  it('logs out of all devices with the right account token, then ends this session too', async () => {
    localStorage.setItem('customerToken', 'cust-token')
    localStorage.setItem('customerRefreshToken', 'cookie')
    localStorage.setItem('token', 'seller-token')
    logoutAll.mockResolvedValue({ data: { logoutAllDevices: true } })
    renderAccount('customer')

    await userEvent.click(screen.getByText('Log out of all devices'))

    expect(await screen.findByText('Login page')).toBeInTheDocument()
    expect(logoutAll.mock.calls[0][0].context.headers.authorization).toBe('Bearer cust-token')
    expect(localStorage.getItem('customerToken')).toBeNull()
    expect(localStorage.getItem('token')).toBe('seller-token') // other account untouched
  })

  it('keeps the session and explains when the server refuses', async () => {
    localStorage.setItem('adminToken', 'admin-token')
    logoutAll.mockRejectedValue(new Error('could not log out other devices, please try again'))
    renderAccount('admin')
    await userEvent.click(screen.getByText('Log out of all devices'))
    expect(await screen.findByRole('alert')).toHaveTextContent('could not log out other devices')
    expect(localStorage.getItem('adminToken')).toBe('admin-token')
  })

  it('does nothing when the user cancels the confirmation', async () => {
    localStorage.setItem('token', 'seller-token')
    vi.mocked(window.confirm).mockReturnValue(false)
    renderAccount('seller')
    await userEvent.click(screen.getByText('Log out of all devices'))
    expect(logoutAll).not.toHaveBeenCalled()
  })
})
