import { ApolloClient, InMemoryCache, HttpLink, ApolloLink, Observable } from '@apollo/client'
import { GRAPHQL_URL } from './config'
import { getValidToken, roleOfToken } from './session'

const httpLink = new HttpLink({ uri: GRAPHQL_URL })

/**
 * Screens attach the token they loaded when they opened. Access tokens live
 * 15 minutes, so before each request this link swaps in the current token of
 * the same role, refreshing it first when it is about to expire. Without it
 * every screen stopped working 15 minutes after login.
 */
const authLink = new ApolloLink((operation, forward) => {
  const headers = operation.getContext().headers ?? {}
  const sent: string | undefined = headers.authorization?.replace(/^Bearer\s+/, '')
  const role = sent ? roleOfToken(sent) : null
  if (!role) return forward(operation)

  return new Observable((observer) => {
    let sub: { unsubscribe: () => void } | undefined
    getValidToken(role)
      .then((token) => {
        operation.setContext({ headers: { ...headers, authorization: token ? `Bearer ${token}` : '' } })
        sub = forward(operation).subscribe(observer)
      })
      .catch((err) => observer.error(err))
    return () => sub?.unsubscribe()
  })
})

const client = new ApolloClient({
  link: ApolloLink.from([authLink, httpLink]),
  cache: new InMemoryCache(),
})

export default client
