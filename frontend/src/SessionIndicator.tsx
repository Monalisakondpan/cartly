import { useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { Link } from 'react-router-dom'
import type { Me } from './apiTypes'
import { accountPath } from './accountSession'

const ME_QUERY = gql`
  query Me {
    me {
      email
      role
      name
    }
  }
`

type SessionIndicatorProps = {
  token: string
}

function SessionIndicator({ token }: SessionIndicatorProps) {
  const { data } = useQuery<{ me: Me | null }>(ME_QUERY, {
    context: {
      headers: {
        authorization: `Bearer ${token}`,
      },
    },
    fetchPolicy: 'no-cache',
  })

  const me = data?.me
  if (!me) return null

  const roleLabel = me.role === 'owner' ? 'Seller' : me.role === 'customer' ? 'Customer' : 'Admin'
  const displayName = me.name || me.email

  return (
    <Link
      to={accountPath(me.role)}
      title="Account settings"
      style={{ fontSize: '13px', color: 'white', opacity: 0.85 }}
    >
      {displayName} ({roleLabel})
    </Link>
  )
}

export default SessionIndicator