import { API_URL } from './config'
import { OWNER_SESSION, refreshSession, sessionForToken, CLIENT_HEADERS, type TokenSet } from './session'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { ApolloClient, InMemoryCache, HttpLink, ApolloLink, from, Observable } from '@apollo/client'
import { ApolloProvider } from '@apollo/client/react'
import './index.css'
import App from './App.tsx'

// credentials: 'include' sends the httpOnly refresh cookie set at login;
// the header tells the API to use cookies instead of returning the token.
const httpLink = new HttpLink({ uri: `${API_URL}/query`, credentials: 'include', headers: { ...CLIENT_HEADERS } })

function decodeJwtExpiry(token: string): number | null {
  try {
    const payload = token.split('.')[1]
    const decoded = JSON.parse(atob(payload))
    return decoded.exp ? decoded.exp * 1000 : null
  } catch {
    return null
  }
}

function isExpiredOrExpiringSoon(token: string): boolean {
  const expiryMs = decodeJwtExpiry(token)
  if (!expiryMs) return false
  const bufferMs = 30 * 1000
  return Date.now() + bufferMs >= expiryMs
}

async function getValidToken(set: TokenSet): Promise<string | null> {
  const current = localStorage.getItem(set.tokenKey)
  if (!current) return null
  if (!isExpiredOrExpiringSoon(current)) return current
  // Expired or about to: rotate. If the session is over this returns null.
  return (await refreshSession(set)) ?? localStorage.getItem(set.tokenKey)
}

const authLink = new ApolloLink((operation, forward) => {
  return new Observable((observer) => {
    ;(async () => {
      const existingHeaders = operation.getContext().headers || {}

      if (existingHeaders.authorization) {
        const rawToken = existingHeaders.authorization.replace('Bearer ', '')
        // A page may hold a token that has since been refreshed: send the
        // session's current token, found by the role the token was issued for.
        const set = sessionForToken(rawToken)
        if (set) {
          const validToken = await getValidToken(set)
          operation.setContext({
            headers: { ...existingHeaders, authorization: validToken ? `Bearer ${validToken}` : '' },
          })
        }
      } else {
        const validToken = await getValidToken(OWNER_SESSION)
        operation.setContext({
          headers: { ...existingHeaders, authorization: validToken ? `Bearer ${validToken}` : '' },
        })
      }

      forward(operation).subscribe({
        next: observer.next.bind(observer),
        error: observer.error.bind(observer),
        complete: observer.complete.bind(observer),
      })
    })()
  })
})

export const client = new ApolloClient({
  link: from([authLink, httpLink]),
  cache: new InMemoryCache(),
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ApolloProvider client={client}>
      <App />
    </ApolloProvider>
  </StrictMode>,
)