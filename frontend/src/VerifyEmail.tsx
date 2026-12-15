import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'

const VERIFY_EMAIL_MUTATION = gql`
  mutation VerifyEmail($token: String!) {
    verifyEmail(token: $token)
  }
`

/** Opened from the confirmation email: /verify-email?token=... */
function VerifyEmail() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const [verify, { loading }] = useMutation<{ verifyEmail: boolean }>(VERIFY_EMAIL_MUTATION)
  const [result, setResult] = useState<'done' | string | null>(null)

  const confirm = async () => {
    try {
      await verify({ variables: { token } })
      setResult('done')
    } catch (err) {
      setResult(err instanceof Error ? err.message : 'Could not confirm your email, please try again.')
    }
  }

  return (
    <div style={{ maxWidth: '500px', margin: '80px auto', textAlign: 'center' }}>
      <div className="card">
        <h1 style={{ fontSize: '24px' }}>Confirm your email</h1>
        {result === 'done' ? (
          <>
            <p role="status">Thanks, your email address is confirmed.</p>
            <Link to="/">
              <button>Continue to Cartly</button>
            </Link>
          </>
        ) : !token ? (
          <p role="alert">This link is incomplete. Open the link from the email again.</p>
        ) : (
          <>
            {/* A button, not an automatic request: mail scanners open links, and must not confirm for the user. */}
            <p>Press the button to confirm this is your email address.</p>
            <button onClick={confirm} disabled={loading}>
              {loading ? 'Confirming…' : 'Confirm my email'}
            </button>
            {result && <p role="alert">{result}</p>}
          </>
        )}
      </div>
    </div>
  )
}

export default VerifyEmail
