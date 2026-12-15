import { useState } from 'react'
import type { FormEvent } from 'react'
import { useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { useNavigate, Link } from 'react-router-dom'
import BackButton from './BackButton'
import { COUNTRIES, DIAL_CODES } from './countries'
import { validatePassword } from './utils/validation'
import { COOKIE_SESSION } from './session'
import type { AuthResult } from './apiTypes'

const REGISTER_MUTATION = gql`
  mutation Register(
    $email: String!
    $password: String!
    $firstName: String!
    $lastName: String!
    $mobileNumber: String!
    $country: String!
    $address: String!
  ) {
    register(
      input: {
        email: $email
        password: $password
        firstName: $firstName
        lastName: $lastName
        mobileNumber: $mobileNumber
        country: $country
        address: $address
      }
    ) {
      id
      email
      role
    }
  }
`

const LOGIN_MUTATION = gql`
  mutation Login($email: String!, $password: String!) {
    login(input: { email: $email, password: $password }) {
      token
    }
  }
`

const REGISTER_CUSTOMER_MUTATION = gql`
  mutation RegisterCustomer($email: String!, $password: String!, $fullName: String!) {
    registerCustomer(input: { email: $email, password: $password, fullName: $fullName }) {
      token
      customer {
        id
        email
      }
    }
  }
`

type RegisterProps = {
  onLoginSuccess: (token: string) => void
}

function Register({ onLoginSuccess }: RegisterProps) {
  const [accountType, setAccountType] = useState<'seller' | 'customer'>('seller')

  const [firstName, setFirstName] = useState('')
  const [lastName, setLastName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [mobileNumber, setMobileNumber] = useState('')
  const [country, setCountry] = useState('')
  const [address, setAddress] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [validationError, setValidationError] = useState('')

  const [register, { loading: registering, error: registerError }] = useMutation(REGISTER_MUTATION)
  const [login, { loading: loggingIn }] = useMutation<{ login: AuthResult }>(LOGIN_MUTATION)
  const [registerCustomer, { loading: registeringCustomer, error: registerCustomerError }] = useMutation<{ registerCustomer: AuthResult }>(REGISTER_CUSTOMER_MUTATION)

  const navigate = useNavigate()

  const handleSellerSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setValidationError('')

    const passwordIssue = validatePassword(password)
    if (passwordIssue) {
      setValidationError(passwordIssue)
      return
    }

    const dialCode = country ? DIAL_CODES[country] : ''
    const fullMobileNumber = `${dialCode} ${mobileNumber}`.trim()

    try {
      await register({
        variables: {
          email,
          password,
          firstName,
          lastName,
          mobileNumber: fullMobileNumber,
          country,
          address,
        },
      })
      const loginResult = await login({ variables: { email, password } })
      const token = loginResult.data?.login.token
      if (!token) return
      localStorage.setItem('refreshToken', COOKIE_SESSION) // refresh token is in an httpOnly cookie
      onLoginSuccess(token)
      navigate('/dashboard')
    } catch (err) {
      console.error('Registration failed:', err)
    }
  }

  const handleCustomerSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setValidationError('')

    const passwordIssue = validatePassword(password)
    if (passwordIssue) {
      setValidationError(passwordIssue)
      return
    }

    const fullName = `${firstName} ${lastName}`.trim()

    try {
      const result = await registerCustomer({
        variables: { email, password, fullName },
      })
      const token = result.data?.registerCustomer.token
      if (!token) return
      localStorage.setItem('customerToken', token)
      localStorage.setItem('customerRefreshToken', COOKIE_SESSION) // refresh token is in an httpOnly cookie
      navigate('/explore')
    } catch (err) {
      console.error('Customer registration failed:', err)
    }
  }

  return (
    <div>
      <nav
        style={{
          background: 'var(--color-nav)',
          padding: '16px 32px',
          display: 'flex',
          alignItems: 'center',
          gap: '16px',
        }}
      >
        <h1 style={{ margin: 0, fontSize: '20px', display: 'flex', alignItems: 'center', gap: '8px', color: 'white' }}>
          <img src="/logo.jpg" alt="Cartly" style={{ height: '32px', borderRadius: '4px' }} />
          Cartly
        </h1>
        <BackButton to="/" label="Home" />
      </nav>
      <div style={{ display: 'flex', justifyContent: 'center', marginTop: '30px', padding: '0 20px' }}>
        <div className="card" style={{ width: '420px' }}>
          <div style={{ display: 'flex', gap: '8px', marginBottom: '20px', justifyContent: 'center' }}>
            <button
              type="button"
              onClick={() => setAccountType('seller')}
              className={accountType === 'seller' ? '' : 'secondary'}
              style={{ flex: 1 }}
            >
              I'm a Seller
            </button>
            <button
              type="button"
              onClick={() => setAccountType('customer')}
              className={accountType === 'customer' ? '' : 'secondary'}
              style={{ flex: 1 }}
            >
              I'm a Customer
            </button>
          </div>

          {accountType === 'seller' ? (
            <>
              <h2 style={{ textAlign: 'center' }}>Create Your Seller Account</h2>
              <p style={{ textAlign: 'center', color: 'var(--color-muted)', marginTop: '-8px' }}>
                You're creating an account to sell — start your own store today
              </p>

              <form onSubmit={handleSellerSubmit} autoComplete="off">
                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginBottom: '12px' }}>
                  <div>
                    <label htmlFor="register-first-name">First Name</label>
                    <br />
                    <input
                      id="register-first-name"
                      value={firstName}
                      onChange={(e) => setFirstName(e.target.value)}
                      required
                      autoComplete="off"
                      maxLength={255}
                      style={{ width: '100%' }}
                    />
                  </div>
                  <div>
                    <label htmlFor="register-last-name">Last Name</label>
                    <br />
                    <input
                      id="register-last-name"
                      value={lastName}
                      onChange={(e) => setLastName(e.target.value)}
                      required
                      autoComplete="off"
                      maxLength={255}
                      style={{ width: '100%' }}
                    />
                  </div>
                </div>

                <div style={{ marginBottom: '12px' }}>
                  <label htmlFor="register-email">Email</label>
                  <br />
                  <input
                    id="register-email"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    required
                    autoComplete="off"
                    style={{ width: '100%' }}
                  />
                </div>

                <div style={{ marginBottom: '12px' }}>
                  <label htmlFor="register-country">Country</label>
                  <br />
                  <select
                    id="register-country"
                    value={country}
                    onChange={(e) => setCountry(e.target.value)}
                    required
                    style={{ width: '100%' }}
                  >
                    <option value="">-- Select --</option>
                    {COUNTRIES.map((c) => (
                      <option key={c} value={c}>
                        {c}
                      </option>
                    ))}
                  </select>
                </div>

                <div style={{ marginBottom: '12px' }}>
                  <label htmlFor="register-mobile-number">Mobile Number</label>
                  <br />
                  <div style={{ display: 'flex', gap: '8px' }}>
                    <span
                      style={{
                        padding: '8px 10px',
                        border: '1px solid var(--color-border)',
                        borderRadius: 'var(--radius)',
                        background: 'var(--color-card)',
                        minWidth: '60px',
                        textAlign: 'center',
                      }}
                    >
                      {country ? DIAL_CODES[country] : '+__'}
                    </span>
                    <input
                      id="register-mobile-number"
                      type="tel"
                      value={mobileNumber}
                      onChange={(e) => setMobileNumber(e.target.value)}
                      required
                      autoComplete="off"
                      style={{ flex: 1 }}
                    />
                  </div>
                </div>

                <div style={{ marginBottom: '12px' }}>
                  <label htmlFor="register-address">Address</label>
                  <br />
                  <input
                    id="register-address"
                    value={address}
                    onChange={(e) => setAddress(e.target.value)}
                    required
                    autoComplete="off"
                    style={{ width: '100%' }}
                  />
                </div>

                <div style={{ marginBottom: '8px' }}>
                  <label htmlFor="register-password">Password</label>
                  <br />
                  <div style={{ position: 'relative' }}>
                    <input
                      id="register-password"
                      type={showPassword ? 'text' : 'password'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      required
                      autoComplete="new-password"
                      style={{ width: '100%', paddingRight: '36px' }}
                    />
                    <span
                      onClick={() => setShowPassword(!showPassword)}
                      style={{
                        position: 'absolute',
                        right: '10px',
                        top: '50%',
                        transform: 'translateY(-50%)',
                        cursor: 'pointer',
                        fontSize: '16px',
                      }}
                    >
                      {showPassword ? '🙈' : '👁️'}
                    </span>
                  </div>
                </div>
                <p style={{ fontSize: '12px', color: 'var(--color-muted)', marginBottom: '16px' }}>
                  Must be 8+ characters, with uppercase, lowercase, a number, and a special character.
                </p>

                <button type="submit" disabled={registering || loggingIn} style={{ width: '100%' }}>
                  {registering || loggingIn ? 'Creating account...' : 'Create Account'}
                </button>

                {validationError && (
                  <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px', fontSize: '14px' }}>
                    {validationError}
                  </p>
                )}
                {registerError && (
                  <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px', fontSize: '14px' }}>
                    {registerError.message}
                  </p>
                )}
              </form>
            </>
          ) : (
            <>
              <h2 style={{ textAlign: 'center' }}>Create Your Customer Account</h2>
              <p style={{ textAlign: 'center', color: 'var(--color-muted)', marginTop: '-8px' }}>
                Sign up to shop and track your orders
              </p>

              <form onSubmit={handleCustomerSubmit} autoComplete="off">
                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginBottom: '12px' }}>
                  <div>
                    <label htmlFor="register-first-name-2">First Name</label>
                    <br />
                    <input
                      id="register-first-name-2"
                      value={firstName}
                      onChange={(e) => setFirstName(e.target.value)}
                      required
                      autoComplete="off"
                      maxLength={255}
                      style={{ width: '100%' }}
                    />
                  </div>
                  <div>
                    <label htmlFor="register-last-name-2">Last Name</label>
                    <br />
                    <input
                      id="register-last-name-2"
                      value={lastName}
                      onChange={(e) => setLastName(e.target.value)}
                      required
                      autoComplete="off"
                      maxLength={255}
                      style={{ width: '100%' }}
                    />
                  </div>
                </div>

                <div style={{ marginBottom: '12px' }}>
                  <label htmlFor="register-email-2">Email</label>
                  <br />
                  <input
                    id="register-email-2"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    required
                    autoComplete="off"
                    style={{ width: '100%' }}
                  />
                </div>

                <div style={{ marginBottom: '8px' }}>
                  <label htmlFor="register-password-2">Password</label>
                  <br />
                  <div style={{ position: 'relative' }}>
                    <input
                      id="register-password-2"
                      type={showPassword ? 'text' : 'password'}
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      required
                      autoComplete="new-password"
                      style={{ width: '100%', paddingRight: '36px' }}
                    />
                    <span
                      onClick={() => setShowPassword(!showPassword)}
                      style={{
                        position: 'absolute',
                        right: '10px',
                        top: '50%',
                        transform: 'translateY(-50%)',
                        cursor: 'pointer',
                        fontSize: '16px',
                      }}
                    >
                      {showPassword ? '🙈' : '👁️'}
                    </span>
                  </div>
                </div>
                <p style={{ fontSize: '12px', color: 'var(--color-muted)', marginBottom: '16px' }}>
                  Must be 8+ characters, with uppercase, lowercase, a number, and a special character.
                </p>

                <button type="submit" disabled={registeringCustomer} style={{ width: '100%' }}>
                  {registeringCustomer ? 'Creating account...' : 'Create Account'}
                </button>

                {validationError && (
                  <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px', fontSize: '14px' }}>
                    {validationError}
                  </p>
                )}
                {registerCustomerError && (
                  <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px', fontSize: '14px' }}>
                    {registerCustomerError.message}
                  </p>
                )}
              </form>
            </>
          )}

          <p style={{ marginTop: '16px', fontSize: '14px', textAlign: 'center' }}>
            Already have an account? <Link to="/login">Log in</Link>
          </p>
        </div>
      </div>
    </div>
  )
}

export default Register