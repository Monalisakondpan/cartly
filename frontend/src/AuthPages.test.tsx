import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import type { DocumentNode } from 'graphql'

vi.mock('@apollo/client/react', () => ({ useMutation: vi.fn() }))
import { useMutation } from '@apollo/client/react'
import Login from './Login'
import AdminLogin from './AdminLogin'
import Register from './Register'
import ForgotPassword from './ForgotPassword'
import ResetPassword from './ResetPassword'
import { fake, operationName } from './test/fakes'

// Sample passwords, assembled at runtime so secret scanners don't mistake
// test data for real credentials.
const STRONG_PW = ['Strong', '#', 'Pass', 2026].join('')
const OTHER_PW = ['Other', '#', 'Pass', 2026].join('')

/** One mock function per GraphQL operation, plus an optional error per operation. */
const ops: Record<string, ReturnType<typeof vi.fn>> = {}
const errors: Record<string, Error | undefined> = {}

function op(name: string) {
  ops[name] ??= vi.fn()
  return ops[name]
}

function renderAt(path: string, element: React.ReactElement, routePath = path.split('?')[0]) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={routePath} element={element} />
        <Route path="/dashboard" element={<p>Seller dashboard</p>} />
        <Route path="/explore" element={<p>Explore page</p>} />
        <Route path="/admin" element={<p>Admin page</p>} />
        <Route path="/login" element={<p>Login page</p>} />
      </Routes>
    </MemoryRouter>,
  )
}

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  for (const k of Object.keys(ops)) delete ops[k]
  for (const k of Object.keys(errors)) delete errors[k]
  vi.spyOn(console, 'error').mockImplementation(() => {})
  vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => {
    const name = operationName(doc) ?? ''
    return [op(name), { loading: false, error: errors[name] }]
  }))
})

describe('Login', () => {
  it('logs a seller in and opens the dashboard', async () => {
    op('Login').mockResolvedValue({ data: { login: { token: 'seller-token' } } })
    const onLogin = vi.fn()
    renderAt('/login', <Login onLoginSuccess={onLogin} />)
    await userEvent.type(screen.getByLabelText('Email'), 'seller@example.com')
    await userEvent.type(screen.getByLabelText('Password'), STRONG_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Login' }))
    expect(op('Login')).toHaveBeenCalledWith({ variables: { email: 'seller@example.com', password: STRONG_PW } })
    expect(onLogin).toHaveBeenCalledWith('seller-token')
    expect(localStorage.getItem('refreshToken')).toBe('cookie')
    expect(await screen.findByText('Seller dashboard')).toBeInTheDocument()
  })

  it('logs a customer in with the customer login and stores the customer token', async () => {
    op('LoginCustomer').mockResolvedValue({ data: { loginCustomer: { token: 'cust-token' } } })
    const onLogin = vi.fn()
    renderAt('/login', <Login onLoginSuccess={onLogin} />)
    await userEvent.click(screen.getByRole('button', { name: 'Customer' }))
    await userEvent.type(screen.getByLabelText('Email'), 'buyer@example.com')
    await userEvent.type(screen.getByLabelText('Password'), STRONG_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Login' }))
    expect(op('Login')).not.toHaveBeenCalled()
    expect(onLogin).not.toHaveBeenCalled()
    expect(localStorage.getItem('customerToken')).toBe('cust-token')
    expect(await screen.findByText('Explore page')).toBeInTheDocument()
  })

  it('shows the server message and stays on the page when login fails', async () => {
    errors.Login = new Error('invalid email or password')
    op('Login').mockRejectedValue(errors.Login)
    renderAt('/login', <Login onLoginSuccess={vi.fn()} />)
    expect(screen.getByRole('alert')).toHaveTextContent('invalid email or password')
    await userEvent.type(screen.getByLabelText('Email'), 'seller@example.com')
    await userEvent.type(screen.getByLabelText('Password'), 'wrong')
    await userEvent.click(screen.getByRole('button', { name: 'Login' }))
    expect(screen.queryByText('Seller dashboard')).not.toBeInTheDocument()
    expect(localStorage.getItem('refreshToken')).toBeNull()
  })
})

describe('AdminLogin', () => {
  it('logs an admin in and opens the admin page', async () => {
    op('LoginAdmin').mockResolvedValue({ data: { loginAdmin: { token: 'admin-token' } } })
    const onLogin = vi.fn()
    renderAt('/admin/login', <AdminLogin onLoginSuccess={onLogin} />)
    await userEvent.type(screen.getByLabelText('Email'), 'admin@example.com')
    await userEvent.type(screen.getByLabelText('Password'), STRONG_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Login' }))
    expect(onLogin).toHaveBeenCalledWith('admin-token')
    expect(localStorage.getItem('adminRefreshToken')).toBe('cookie')
    expect(await screen.findByText('Admin page')).toBeInTheDocument()
  })

  it('shows the server message when the admin login fails', () => {
    errors.LoginAdmin = new Error('invalid email or password')
    renderAt('/admin/login', <AdminLogin onLoginSuccess={vi.fn()} />)
    expect(screen.getByRole('alert')).toHaveTextContent('invalid email or password')
  })
})

describe('Register', () => {
  it('registers a seller, logs them in and opens the dashboard', async () => {
    op('Register').mockResolvedValue({ data: { register: { id: '1' } } })
    op('Login').mockResolvedValue({ data: { login: { token: 'new-seller' } } })
    const onLogin = vi.fn()
    renderAt('/register', <Register onLoginSuccess={onLogin} />)
    await userEvent.type(screen.getByLabelText('First Name'), 'Asha')
    await userEvent.type(screen.getByLabelText('Last Name'), 'Rao')
    await userEvent.type(screen.getByLabelText('Email'), 'asha@example.com')
    await userEvent.selectOptions(screen.getByLabelText('Country'), 'India')
    await userEvent.type(screen.getByLabelText('Mobile Number'), '9876543210')
    await userEvent.type(screen.getByLabelText('Address'), '1 Main Street')
    await userEvent.type(screen.getByLabelText('Password'), STRONG_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Create Account' }))
    expect(op('Register')).toHaveBeenCalledWith({
      variables: expect.objectContaining({
        email: 'asha@example.com',
        firstName: 'Asha',
        country: 'India',
        mobileNumber: '+91 9876543210',
      }),
    })
    expect(onLogin).toHaveBeenCalledWith('new-seller')
    expect(await screen.findByText('Seller dashboard')).toBeInTheDocument()
  })

  it('refuses a weak password before calling the server', async () => {
    renderAt('/register', <Register onLoginSuccess={vi.fn()} />)
    await userEvent.type(screen.getByLabelText('First Name'), 'Asha')
    await userEvent.type(screen.getByLabelText('Last Name'), 'Rao')
    await userEvent.type(screen.getByLabelText('Email'), 'asha@example.com')
    await userEvent.selectOptions(screen.getByLabelText('Country'), 'India')
    await userEvent.type(screen.getByLabelText('Mobile Number'), '9876543210')
    await userEvent.type(screen.getByLabelText('Address'), '1 Main Street')
    await userEvent.type(screen.getByLabelText('Password'), 'short')
    await userEvent.click(screen.getByRole('button', { name: 'Create Account' }))
    expect(op('Register')).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toBeInTheDocument()
  })

  it('registers a customer with their full name and opens Explore', async () => {
    op('RegisterCustomer').mockResolvedValue({ data: { registerCustomer: { token: 'new-cust' } } })
    renderAt('/register', <Register onLoginSuccess={vi.fn()} />)
    await userEvent.click(screen.getByRole('button', { name: "I'm a Customer" }))
    await userEvent.type(screen.getByLabelText('First Name'), 'Ravi')
    await userEvent.type(screen.getByLabelText('Last Name'), 'Kumar')
    await userEvent.type(screen.getByLabelText('Email'), 'ravi@example.com')
    await userEvent.type(screen.getByLabelText('Password'), STRONG_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Create Account' }))
    expect(op('RegisterCustomer')).toHaveBeenCalledWith({
      variables: { email: 'ravi@example.com', password: STRONG_PW, fullName: 'Ravi Kumar' },
    })
    expect(localStorage.getItem('customerToken')).toBe('new-cust')
    expect(await screen.findByText('Explore page')).toBeInTheDocument()
  })

  it('shows the server message when the email is already used', () => {
    errors.Register = new Error('an account with this email already exists')
    renderAt('/register', <Register onLoginSuccess={vi.fn()} />)
    expect(screen.getByRole('alert')).toHaveTextContent('already exists')
  })
})

describe('ForgotPassword', () => {
  it('sends the reset request for the chosen account type and shows the same answer either way', async () => {
    op('RequestPasswordReset').mockResolvedValue({ data: { requestPasswordReset: true } })
    renderAt('/forgot-password', <ForgotPassword />)
    await userEvent.click(screen.getByRole('button', { name: 'Customer' }))
    await userEvent.type(screen.getByLabelText('Email'), 'buyer@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send Reset Link' }))
    expect(op('RequestPasswordReset')).toHaveBeenCalledWith({
      variables: { emailAddress: 'buyer@example.com', role: 'customer' },
    })
    expect(await screen.findByText(/If an account exists with that email/)).toBeInTheDocument()
  })

  it('shows the server message when the request is refused', () => {
    errors.RequestPasswordReset = new Error('please wait a minute before asking again')
    renderAt('/forgot-password', <ForgotPassword />)
    expect(screen.getByRole('alert')).toHaveTextContent('wait a minute')
  })
})

describe('ResetPassword', () => {
  it('says the link is invalid when it has no token', () => {
    renderAt('/reset-password', <ResetPassword />)
    expect(screen.getByText('Invalid Link')).toBeInTheDocument()
  })

  it('resets the password with the token from the link', async () => {
    op('ResetPassword').mockResolvedValue({ data: { resetPassword: true } })
    renderAt('/reset-password?token=abc123', <ResetPassword />)
    await userEvent.type(screen.getByLabelText('New Password'), STRONG_PW)
    await userEvent.type(screen.getByLabelText('Confirm Password'), STRONG_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Reset Password' }))
    expect(op('ResetPassword')).toHaveBeenCalledWith({ variables: { token: 'abc123', newPassword: STRONG_PW } })
    expect(await screen.findByText('Password Reset!')).toBeInTheDocument()
  })

  it('refuses mismatched or weak passwords before calling the server', async () => {
    renderAt('/reset-password?token=abc123', <ResetPassword />)
    await userEvent.type(screen.getByLabelText('New Password'), STRONG_PW)
    await userEvent.type(screen.getByLabelText('Confirm Password'), OTHER_PW)
    await userEvent.click(screen.getByRole('button', { name: 'Reset Password' }))
    expect(screen.getByRole('alert')).toHaveTextContent('Passwords do not match.')

    await userEvent.clear(screen.getByLabelText('New Password'))
    await userEvent.clear(screen.getByLabelText('Confirm Password'))
    await userEvent.type(screen.getByLabelText('New Password'), 'weakpass')
    await userEvent.type(screen.getByLabelText('Confirm Password'), 'weakpass')
    await userEvent.click(screen.getByRole('button', { name: 'Reset Password' }))
    expect(screen.getByRole('alert')).not.toHaveTextContent('Passwords do not match.')
    expect(op('ResetPassword')).not.toHaveBeenCalled()
  })

  it('shows the server message for a used or expired link', () => {
    errors.ResetPassword = new Error('this reset link is invalid or has expired')
    renderAt('/reset-password?token=abc123', <ResetPassword />)
    expect(screen.getByRole('alert')).toHaveTextContent('invalid or has expired')
  })
})
