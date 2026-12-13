import { Link, useLocation } from 'react-router-dom'

/** Shown for any address the site doesn't have, e.g. an old or mistyped link. */
function NotFound() {
  const { pathname } = useLocation()
  return (
    <main style={{ maxWidth: '600px', margin: '80px auto', padding: '0 20px', textAlign: 'center' }}>
      <div className="card">
        <p style={{ fontSize: '48px', margin: 0 }} aria-hidden="true">
          404
        </p>
        <h1 style={{ marginTop: '8px' }}>Page not found</h1>
        <p style={{ color: 'var(--color-muted)', wordBreak: 'break-all' }}>
          There is nothing at <code>{pathname}</code>. The link may be old, or the store may have closed.
        </p>
        <div style={{ display: 'flex', gap: '10px', justifyContent: 'center', flexWrap: 'wrap' }}>
          <Link to="/">
            <button>Go to the home page</button>
          </Link>
          <Link to="/explore">
            <button className="secondary">Explore stores</button>
          </Link>
        </div>
      </div>
    </main>
  )
}

export default NotFound
