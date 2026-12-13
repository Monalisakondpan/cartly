import { Link } from 'react-router-dom'

function Footer() {
  return (
    <footer
      style={{
        background: 'var(--color-nav)',
        padding: '48px 20px 24px',
        marginTop: '60px',
      }}
    >
      <div
        style={{
          maxWidth: '1100px',
          margin: '0 auto',
          display: 'grid',
          gridTemplateColumns: 'repeat(4, 1fr)',
          gap: '32px',
        }}
      >
        <div>
          <h3 style={{ color: 'white', fontSize: '16px', marginBottom: '12px' }}>Cartly</h3>
          <Link to="/register" style={{ display: 'block', color: '#cccccc', fontSize: '14px', marginBottom: '8px', textDecoration: 'none' }}>
            Start for free
          </Link>
          <Link to="/store/mona-shop" style={{ display: 'block', color: '#cccccc', fontSize: '14px', textDecoration: 'none' }}>
            Demo Store
          </Link>
        </div>

        <div>
          <h3 style={{ color: 'white', fontSize: '16px', marginBottom: '12px' }}>Resources</h3>
          <a href="#why" style={{ display: 'block', color: '#cccccc', fontSize: '14px', marginBottom: '8px', textDecoration: 'none' }}>
            Guides
          </a>
          <a href="#products" style={{ display: 'block', color: '#cccccc', fontSize: '14px', marginBottom: '8px', textDecoration: 'none' }}>
            Features
          </a>
          <a href="#pricing" style={{ display: 'block', color: '#cccccc', fontSize: '14px', textDecoration: 'none' }}>
            Pricing
          </a>
        </div>

        <div>
          <h3 style={{ color: 'white', fontSize: '16px', marginBottom: '12px' }}>Support</h3>
          <Link to="/login" style={{ display: 'block', color: '#cccccc', fontSize: '14px', marginBottom: '8px', textDecoration: 'none' }}>
            Log In
          </Link>
          <Link to="/register" style={{ display: 'block', color: '#cccccc', fontSize: '14px', marginBottom: '8px', textDecoration: 'none' }}>
            Sign Up
          </Link>
          <Link to="/terms" style={{ display: 'block', color: '#cccccc', fontSize: '14px', marginBottom: '8px', textDecoration: 'none' }}>
            Terms
          </Link>
          <Link to="/privacy" style={{ display: 'block', color: '#cccccc', fontSize: '14px', textDecoration: 'none' }}>
            Privacy
          </Link>
        </div>

      </div>

      <div
        style={{
          maxWidth: '1100px',
          margin: '32px auto 0',
          paddingTop: '20px',
          borderTop: '1px solid #333333',
          textAlign: 'center',
        }}
      >
        <p style={{ color: '#888888', fontSize: '13px', margin: 0 }}>
          © 2026 Cartly. All rights reserved.
        </p>
      </div>
    </footer>
  )
}

export default Footer