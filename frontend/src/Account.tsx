import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useApolloClient, useMutation, useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import BackButton from './BackButton'
import { accountSession } from './accountSession'
import { clearSession } from './session'
import { validatePassword } from './utils/validation'

const LOGOUT_ALL_MUTATION = gql`
  mutation LogoutAllDevices {
    logoutAllDevices
  }
`

const CHANGE_PASSWORD_MUTATION = gql`
  mutation ChangePassword($currentPassword: String!, $newPassword: String!) {
    changePassword(currentPassword: $currentPassword, newPassword: $newPassword)
  }
`

const ACCOUNT_QUERY = gql`
  query AccountStatus {
    me {
      id
      email
      emailVerified
    }
  }
`

const RESEND_VERIFICATION_MUTATION = gql`
  mutation ResendVerificationEmail {
    resendVerificationEmail
  }
`

/** Account settings for whoever is logged in as /account/seller, /customer or /admin. */
const EXPORT_DATA_QUERY = gql`
  query ExportMyData {
    exportMyData
  }
`

const DELETE_ACCOUNT_MUTATION = gql`
  mutation DeleteMyAccount($password: String!) {
    deleteMyAccount(password: $password)
  }
`

/** Saves text as a file through a temporary download link. */
function downloadFile(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: 'application/json' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

function Account() {
  const { role } = useParams<{ role: string }>()
  const navigate = useNavigate()
  const target = accountSession(role)
  const token = target ? localStorage.getItem(target.set.tokenKey) : null
  const auth = { headers: { authorization: `Bearer ${token}` } }

  const [logoutAll, { loading: endingAll }] = useMutation<{ logoutAllDevices: boolean }>(LOGOUT_ALL_MUTATION)
  const [error, setError] = useState('')
  const [changePassword, { loading: changing }] = useMutation<{ changePassword: boolean }>(CHANGE_PASSWORD_MUTATION)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [passwordError, setPasswordError] = useState('')
  const account = useQuery<{ me: { id: string; email: string; emailVerified: boolean } | null }>(ACCOUNT_QUERY, {
    context: auth,
    skip: !target || !token,
    fetchPolicy: 'network-only',
  })
  const [resend, { loading: resending }] = useMutation<{ resendVerificationEmail: boolean }>(RESEND_VERIFICATION_MUTATION)
  const [verifyNote, setVerifyNote] = useState('')
  const client = useApolloClient()
  const [exporting, setExporting] = useState(false)
  const [deleteAccount, { loading: deleting }] = useMutation<{ deleteMyAccount: boolean }>(DELETE_ACCOUNT_MUTATION)
  const [deletePassword, setDeletePassword] = useState('')
  const [dataError, setDataError] = useState('')

  if (!target || !token) {
    return (
      <div style={{ maxWidth: '600px', margin: '80px auto', textAlign: 'center' }}>
        <div className="card">
          <h2>Account</h2>
          <p>Log in to manage your account.</p>
          <Link to={target?.loginPath ?? '/login'}>
            <button>Log in</button>
          </Link>
        </div>
      </div>
    )
  }

  const handleLogoutAll = async () => {
    if (!window.confirm('Log out everywhere? Every device and browser signed in to this account, including this one, will need to log in again.')) return
    setError('')
    try {
      await logoutAll({ context: auth })
      clearSession(target.set)
      navigate(target.loginPath, { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not log out other devices, please try again.')
    }
  }

  const handleChangePassword = async (e: FormEvent) => {
    e.preventDefault()
    setPasswordError('')
    const problem =
      current === '' ? 'Enter your current password.'
      : validatePassword(next) ?? (next !== confirm ? 'The new passwords do not match.' : null)
    if (problem) {
      setPasswordError(problem)
      return
    }
    try {
      await changePassword({ variables: { currentPassword: current, newPassword: next }, context: auth })
      // Every session ended on the server, this one too.
      clearSession(target.set)
      navigate(target.loginPath, { replace: true, state: { notice: 'Password changed. Log in with your new password.' } })
    } catch (err) {
      setPasswordError(err instanceof Error ? err.message : 'Could not change your password, please try again.')
    }
  }

  const handleExport = async () => {
    setDataError('')
    setExporting(true)
    try {
      const { data } = await client.query<{ exportMyData: string }>({ query: EXPORT_DATA_QUERY, context: auth, fetchPolicy: 'network-only' })
      if (!data) throw new Error('Could not download your data, please try again.')
      downloadFile(`cartly-data-${new Date().toISOString().slice(0, 10)}.json`, data.exportMyData)
    } catch (err) {
      setDataError(err instanceof Error ? err.message : 'Could not download your data, please try again.')
    } finally {
      setExporting(false)
    }
  }

  const handleDelete = async (e: FormEvent) => {
    e.preventDefault()
    setDataError('')
    if (deletePassword === '') {
      setDataError('Enter your password to delete your account.')
      return
    }
    const warning = role === 'seller'
      ? 'Delete your account? Your store closes, its unshipped orders are cancelled, and this cannot be undone.'
      : 'Delete your account? Your personal details are removed and this cannot be undone.'
    if (!window.confirm(warning)) return
    try {
      await deleteAccount({ variables: { password: deletePassword }, context: auth })
      clearSession(target.set)
      navigate(target.loginPath, { replace: true, state: { notice: 'Your account has been deleted.' } })
    } catch (err) {
      setDataError(err instanceof Error ? err.message : 'Could not delete your account, please try again.')
    }
  }

  return (
    <div style={{ maxWidth: '600px', margin: '0 auto', padding: '40px 20px' }}>
      <BackButton to={target.homePath} label={target.homeLabel} />
      <h1 style={{ marginTop: '16px' }}>Account</h1>

      {account.data?.me && (
        <section className="card" aria-labelledby="email-heading">
          <h2 id="email-heading">Email address</h2>
          <p>{account.data.me.email}</p>
          {account.data.me.emailVerified ? (
            <p>Confirmed ✓</p>
          ) : (
            <>
              <p role="status">
                Not confirmed yet. Open the link we emailed you to open a store or place orders.
              </p>
              <button
                type="button"
                disabled={resending}
                onClick={async () => {
                  setVerifyNote('')
                  try {
                    await resend({ context: auth })
                    setVerifyNote('We sent you a new link. Check your inbox.')
                  } catch (err) {
                    setVerifyNote(err instanceof Error ? err.message : 'Could not send the link, please try again.')
                  }
                }}
              >
                {resending ? 'Sending…' : 'Send a new link'}
              </button>
              {verifyNote && <p role="alert">{verifyNote}</p>}
            </>
          )}
        </section>
      )}

      <section className="card" aria-labelledby="password-heading">
        <h2 id="password-heading">Change password</h2>
        <form onSubmit={handleChangePassword} noValidate>
          {[
            { id: 'current-password', label: 'Current password', value: current, set: setCurrent, auto: 'current-password' },
            { id: 'new-password', label: 'New password', value: next, set: setNext, auto: 'new-password' },
            { id: 'confirm-password', label: 'Confirm new password', value: confirm, set: setConfirm, auto: 'new-password' },
          ].map((f) => (
            <div key={f.id} style={{ marginBottom: '12px' }}>
              <label htmlFor={f.id}>{f.label}</label>
              <br />
              <input
                id={f.id}
                type="password"
                value={f.value}
                onChange={(e) => f.set(e.target.value)}
                autoComplete={f.auto}
                required
                style={{ width: '100%' }}
              />
            </div>
          ))}
          <p style={{ fontSize: '13px', color: 'var(--color-muted)' }}>
            At least 8 characters with an uppercase and a lowercase letter, a number and a special character. You will
            be logged out everywhere and log in again with the new password.
          </p>
          <button type="submit" disabled={changing}>
            {changing ? 'Changing…' : 'Change password'}
          </button>
          {passwordError && (
            <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px' }}>
              {passwordError}
            </p>
          )}
        </form>
      </section>

      <section className="card" aria-labelledby="sessions-heading">
        <h2 id="sessions-heading">Sessions</h2>
        <p style={{ color: 'var(--color-muted)' }}>
          Lost a phone or think someone else knows your password? End every session of this account at once.
        </p>
        <button className="secondary" onClick={handleLogoutAll} disabled={endingAll}>
          {endingAll ? 'Logging out…' : 'Log out of all devices'}
        </button>
        {error && (
          <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px' }}>
            {error}
          </p>
        )}
      </section>

      {role !== 'admin' && (
        <section className="card" aria-labelledby="data-heading">
          <h2 id="data-heading">Your data</h2>
          <p style={{ color: 'var(--color-muted)' }}>
            Download a copy of everything Cartly keeps about your account, or delete the account.
          </p>
          <button className="secondary" onClick={handleExport} disabled={exporting}>
            {exporting ? 'Preparing…' : 'Download my data'}
          </button>
          <form onSubmit={handleDelete} style={{ marginTop: '20px' }}>
            <label htmlFor="delete-password">Your password</label>
            <input
              id="delete-password"
              type="password"
              autoComplete="current-password"
              value={deletePassword}
              onChange={(e) => setDeletePassword(e.target.value)}
            />
            <button type="submit" className="danger" disabled={deleting} style={{ marginTop: '10px' }}>
              {deleting ? 'Deleting…' : 'Delete my account'}
            </button>
          </form>
          {dataError && (
            <p role="alert" style={{ color: 'var(--color-error)', marginTop: '10px' }}>
              {dataError}
            </p>
          )}
        </section>
      )}
    </div>
  )
}

export default Account
