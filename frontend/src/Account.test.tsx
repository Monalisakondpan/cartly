import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({ useMutation: vi.fn(), useQuery: vi.fn(), useApolloClient: vi.fn() }))
import { useApolloClient, useMutation, useQuery } from '@apollo/client/react'
import Account from './Account'
import { fake, operationName } from './test/fakes'
import type { DocumentNode } from 'graphql'

const logoutAll = vi.fn()
const changePassword = vi.fn()
const deleteAccount = vi.fn()
const clientQuery = vi.fn()

// Sample inputs for the password form, assembled at runtime so secret scanners
// don't mistake test data for real credentials.
const sample = (word: string) => ['#', word, 'Pass', 2026].join('')
const OLD_PW = sample('Old')
const NEW_PW = sample('New')
const OTHER_PW = sample('Other')
const WRONG_PW = ['Wrong', '#', 'Pass', 1].join('')

function LoginStub() {
  const notice = (useLocation().state as { notice?: string } | null)?.notice
  return <p>Login page {notice}</p>
}

function renderAccount(role: string) {
  return render(
    <MemoryRouter initialEntries={[`/account/${role}`]}>
      <Routes>
        <Route path="/account/:role" element={<Account />} />
        <Route path="/login" element={<LoginStub />} />
        <Route path="/admin/login" element={<p>Admin login page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Account', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    vi.mocked(useQuery).mockReturnValue(fake({ data: undefined }))
    vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => [
      operationName(doc) === 'ChangePassword' ? changePassword
        : operationName(doc) === 'DeleteMyAccount' ? deleteAccount
        : logoutAll,
      { loading: false },
    ]))
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    vi.mocked(useApolloClient).mockReturnValue(fake({ query: clientQuery }))
  })

  describe('your data', () => {
    beforeEach(() => {
      localStorage.setItem('customerToken', 'cust-token')
    })

    it('downloads the account data as a JSON file', async () => {
      clientQuery.mockResolvedValue({ data: { exportMyData: '{"account":{}}' } })
      const createURL = vi.fn(() => 'blob:cartly')
      Object.assign(URL, { createObjectURL: createURL, revokeObjectURL: vi.fn() })
      const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
      renderAccount('customer')
      await userEvent.click(screen.getByRole('button', { name: 'Download my data' }))
      expect(clientQuery).toHaveBeenCalledWith(expect.objectContaining({
        context: { headers: { authorization: 'Bearer cust-token' } },
        fetchPolicy: 'network-only',
      }))
      expect(createURL).toHaveBeenCalled()
      expect(click).toHaveBeenCalled()
    })

    it('shows the reason when the download fails', async () => {
      clientQuery.mockRejectedValue(new Error('server busy'))
      renderAccount('customer')
      await userEvent.click(screen.getByRole('button', { name: 'Download my data' }))
      expect(await screen.findByRole('alert')).toHaveTextContent('server busy')
    })

    it('deletes the account with the password, then ends the session', async () => {
      deleteAccount.mockResolvedValue({ data: { deleteMyAccount: true } })
      renderAccount('customer')
      await userEvent.type(screen.getByLabelText('Your password'), OLD_PW)
      await userEvent.click(screen.getByRole('button', { name: 'Delete my account' }))
      expect(deleteAccount).toHaveBeenCalledWith(expect.objectContaining({ variables: { password: OLD_PW } }))
      expect(await screen.findByText(/Login page Your account has been deleted/)).toBeInTheDocument()
      expect(localStorage.getItem('customerToken')).toBeNull()
    })

    it('needs the password and a confirmation before deleting', async () => {
      renderAccount('customer')
      await userEvent.click(screen.getByRole('button', { name: 'Delete my account' }))
      expect(screen.getByRole('alert')).toHaveTextContent('Enter your password')
      vi.mocked(window.confirm).mockReturnValue(false)
      await userEvent.type(screen.getByLabelText('Your password'), OLD_PW)
      await userEvent.click(screen.getByRole('button', { name: 'Delete my account' }))
      expect(deleteAccount).not.toHaveBeenCalled()
    })

    it('keeps the session when the server refuses the deletion', async () => {
      deleteAccount.mockRejectedValue(new Error('you have orders on their way'))
      renderAccount('customer')
      await userEvent.type(screen.getByLabelText('Your password'), OLD_PW)
      await userEvent.click(screen.getByRole('button', { name: 'Delete my account' }))
      expect(await screen.findByRole('alert')).toHaveTextContent('orders on their way')
      expect(localStorage.getItem('customerToken')).toBe('cust-token')
    })

    it('is not offered to admins', () => {
      localStorage.setItem('adminToken', 'admin-token')
      renderAccount('admin')
      expect(screen.queryByRole('button', { name: 'Delete my account' })).not.toBeInTheDocument()
    })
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

  async function fillPasswords(current: string, next: string, confirm = next) {
    if (current) await userEvent.type(screen.getByLabelText('Current password'), current)
    await userEvent.type(screen.getByLabelText('New password'), next)
    await userEvent.type(screen.getByLabelText('Confirm new password'), confirm)
    await userEvent.click(screen.getByRole('button', { name: 'Change password' }))
  }

  it('changes the password, then sends the user to log in again', async () => {
    localStorage.setItem('token', 'seller-token')
    changePassword.mockResolvedValue({ data: { changePassword: true } })
    renderAccount('seller')
    await fillPasswords(OLD_PW, NEW_PW)

    expect(await screen.findByText(/Login page Password changed/)).toBeInTheDocument()
    const call = changePassword.mock.calls[0][0]
    expect(call.variables).toEqual({ currentPassword: OLD_PW, newPassword: NEW_PW })
    expect(call.context.headers.authorization).toBe('Bearer seller-token')
    expect(localStorage.getItem('token')).toBeNull()
  })

  it('checks the new password before sending it', async () => {
    localStorage.setItem('token', 'seller-token')
    renderAccount('seller')
    await fillPasswords('', NEW_PW)
    expect(await screen.findByRole('alert')).toHaveTextContent('Enter your current password.')
    await userEvent.type(screen.getByLabelText('Current password'), OLD_PW)
    await userEvent.clear(screen.getByLabelText('Confirm new password'))
    await userEvent.type(screen.getByLabelText('Confirm new password'), OTHER_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Change password' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('do not match')
    expect(changePassword).not.toHaveBeenCalled()
  })

  it('shows the server reason and stays logged in when the current password is wrong', async () => {
    localStorage.setItem('customerToken', 'cust-token')
    changePassword.mockRejectedValue(new Error('current password is incorrect'))
    renderAccount('customer')
    await fillPasswords(WRONG_PW, NEW_PW)
    expect(await screen.findByRole('alert')).toHaveTextContent('current password is incorrect')
    expect(localStorage.getItem('customerToken')).toBe('cust-token')
  })
})

describe('Account email status', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    localStorage.setItem('customerToken', 'customer-token')
  })

  it('shows an unconfirmed address and sends a new link', async () => {
    const resend = vi.fn().mockResolvedValue({ data: { resendVerificationEmail: true } })
    vi.mocked(useQuery).mockReturnValue(fake({ data: { me: { id: '1', email: 'ann@example.com', emailVerified: false } } }))
    vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => [
      operationName(doc) === 'ResendVerificationEmail' ? resend : vi.fn(),
      { loading: false },
    ]))
    renderAccount('customer')
    expect(screen.getByText('ann@example.com')).toBeInTheDocument()
    expect(screen.getByText(/Not confirmed yet/)).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Send a new link' }))
    expect(resend).toHaveBeenCalled()
    expect(await screen.findByText('We sent you a new link. Check your inbox.')).toBeInTheDocument()
  })
})
