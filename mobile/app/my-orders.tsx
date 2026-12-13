import { useState, useEffect, useCallback } from 'react'
import { View, Text, StyleSheet, FlatList, ActivityIndicator, TouchableOpacity, Alert } from 'react-native'
import { useMutation, useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { useRouter, useFocusEffect } from 'expo-router'
import { tokenStore } from '../tokenStore'
import { logoutSession } from '../session'
import { ErrorNotice } from '../components/error-notice'
import { formatMoney } from '../cart'
import { errorMessage } from '../errors'
import { DeliveryDetails } from '../components/delivery'
import type { ShippingAddress } from '../shipping'

export const PAGE_SIZE = 10

const CUSTOMER_ORDERS_QUERY = gql`
  query CustomerOrders($limit: Int, $offset: Int) {
    customerOrders(limit: $limit, offset: $offset) {
      id
      storeName
      createdAt
      status
      total
      shipping {
        fullName
        phone
        line1
        line2
        city
        postalCode
        country
      }
      items {
        id
        productName
        quantity
        priceAtPurchase
      }
    }
  }
`

type Order = {
  id: string
  storeName: string | null
  createdAt: string | null
  status: string
  total: number
  items: { id: string; productName: string | null; quantity: number; priceAtPurchase: number }[]
  shipping?: ShippingAddress | null
}

const STATUS_LABELS: Record<string, string> = {
  pending: 'Pending',
  paid: 'Paid',
  shipped: 'Shipped',
  delivered: 'Delivered',
  cancelled: 'Cancelled',
}

const CANCEL_ORDER_MUTATION = gql`
  mutation CancelMyOrder($orderId: ID!) {
    cancelMyOrder(orderId: $orderId) {
      id
      status
    }
  }
`

function formatDate(iso: string | null) {
  if (!iso) return ''
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' })
}

/** The logged-in customer's orders across all stores, newest first. */
export default function MyOrdersScreen() {
  const router = useRouter()
  const [token, setToken] = useState<string | null>(null)
  const [tokenLoaded, setTokenLoaded] = useState(false)
  const [page, setPage] = useState(0)

  useEffect(() => {
    tokenStore.get('customerToken').then((stored) => {
      setToken(stored)
      setTokenLoaded(true)
    })
  }, [])

  // One extra row tells us whether there is a next page.
  const { data, loading, error, refetch } = useQuery<{ customerOrders: Order[] }>(CUSTOMER_ORDERS_QUERY, {
    skip: !token,
    variables: { limit: PAGE_SIZE + 1, offset: page * PAGE_SIZE },
    context: { headers: { authorization: `Bearer ${token}` } },
    fetchPolicy: 'network-only',
  })

  useFocusEffect(
    useCallback(() => {
      if (token) refetch()
    }, [token, refetch]),
  )

  const [cancelOrder, { loading: cancelling }] = useMutation(CANCEL_ORDER_MUTATION)

  const confirmCancel = (orderId: string) => {
    Alert.alert('Cancel this order?', `Order #${orderId} will be cancelled. This can't be undone.`, [
      { text: 'Keep order', style: 'cancel' },
      {
        text: 'Cancel order',
        style: 'destructive',
        onPress: async () => {
          try {
            await cancelOrder({ variables: { orderId }, context: { headers: { authorization: `Bearer ${token}` } } })
          } catch (err) {
            Alert.alert('Could not cancel the order', errorMessage(err))
          }
        },
      },
    ])
  }

  const handleLogout = async () => {
    await logoutSession('customer')
    router.replace('/explore' as any)
  }

  if (!tokenLoaded || (loading && !data)) {
    return (
      <View style={styles.centered}>
        <ActivityIndicator size="large" color="#FF6600" />
      </View>
    )
  }

  if (!token) {
    return (
      <View style={styles.centered}>
        <Text style={styles.emptyText}>Log in as a customer to see your orders.</Text>
        <TouchableOpacity style={styles.button} onPress={() => router.push('/login')} accessibilityRole="button">
          <Text style={styles.buttonText}>Log in</Text>
        </TouchableOpacity>
      </View>
    )
  }

  if (error && !data) return <ErrorNotice error={error} onRetry={() => refetch()} />

  const rows = data?.customerOrders ?? []
  const orders = rows.slice(0, PAGE_SIZE)
  const hasNext = rows.length > PAGE_SIZE

  return (
    <View style={styles.wrapper}>
      <View style={styles.header}>
        <Text style={styles.headerTitle} accessibilityRole="header">My Orders</Text>
        <View style={{ flexDirection: 'row', gap: 16 }}>
          <TouchableOpacity onPress={() => router.push('/account?role=customer' as any)} accessibilityRole="button">
            <Text style={styles.headerLink}>Account</Text>
          </TouchableOpacity>
          <TouchableOpacity onPress={handleLogout} accessibilityRole="button">
            <Text style={styles.headerLink}>Log out</Text>
          </TouchableOpacity>
        </View>
      </View>
      <FlatList
        data={orders}
        keyExtractor={(o) => o.id}
        contentContainerStyle={styles.list}
        ListEmptyComponent={<Text style={styles.emptyText}>You haven’t placed any orders yet.</Text>}
        renderItem={({ item }) => (
          <View style={styles.card} accessible accessibilityLabel={`Order ${item.id}`}>
            <View style={styles.row}>
              <Text style={styles.orderTitle}>
                Order #{item.id}
                {item.storeName ? ` · ${item.storeName}` : ''}
              </Text>
              <Text style={styles.tag}>{STATUS_LABELS[item.status] ?? item.status}</Text>
            </View>
            {!!item.createdAt && <Text style={styles.muted}>{formatDate(item.createdAt)}</Text>}
            {item.items.map((it) => (
              <Text key={it.id} style={styles.itemText}>
                {it.productName ?? 'Product'} × {it.quantity} — {formatMoney(Math.round(it.priceAtPurchase * 100))} each
              </Text>
            ))}
            <DeliveryDetails shipping={item.shipping} />
            <Text style={styles.total}>Total: {formatMoney(Math.round(item.total * 100))}</Text>
            {item.status === 'pending' ? (
              <TouchableOpacity
                style={styles.cancelButton}
                onPress={() => confirmCancel(item.id)}
                disabled={cancelling}
                accessibilityRole="button"
                accessibilityLabel={`Cancel order ${item.id}`}
              >
                <Text style={styles.cancelButtonText}>Cancel order</Text>
              </TouchableOpacity>
            ) : null}
          </View>
        )}
        ListFooterComponent={
          page > 0 || hasNext ? (
            <View style={styles.pager}>
              <TouchableOpacity disabled={page === 0} onPress={() => setPage((p) => p - 1)} accessibilityRole="button">
                <Text style={[styles.pagerText, page === 0 && styles.disabled]}>Previous</Text>
              </TouchableOpacity>
              <Text style={styles.muted}>Page {page + 1}</Text>
              <TouchableOpacity disabled={!hasNext} onPress={() => setPage((p) => p + 1)} accessibilityRole="button">
                <Text style={[styles.pagerText, !hasNext && styles.disabled]}>Next</Text>
              </TouchableOpacity>
            </View>
          ) : undefined
        }
      />
    </View>
  )
}

const styles = StyleSheet.create({
  wrapper: { flex: 1, backgroundColor: '#FFFFFF' },
  header: {
    backgroundColor: '#111111',
    paddingTop: 50,
    paddingBottom: 16,
    paddingHorizontal: 20,
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
  },
  headerTitle: { fontSize: 22, fontWeight: '700', color: '#FFFFFF' },
  headerLink: { color: '#FF6600', fontWeight: '600' },
  centered: { flex: 1, justifyContent: 'center', alignItems: 'center', padding: 24, backgroundColor: '#FFFFFF' },
  list: { padding: 20, paddingBottom: 40 },
  card: { borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 10, padding: 14, marginBottom: 14 },
  row: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 8 },
  orderTitle: { fontWeight: '700', color: '#111111', flexShrink: 1 },
  cancelButton: { marginTop: 10, borderWidth: 1, borderColor: '#DC2626', borderRadius: 8, padding: 10, alignItems: 'center' },
  cancelButtonText: { color: '#DC2626', fontWeight: '700' },
  tag: { backgroundColor: '#FFF1E6', color: '#B34700', borderRadius: 10, paddingHorizontal: 8, paddingVertical: 2, overflow: 'hidden' },
  muted: { color: '#6B6B6B', marginVertical: 4 },
  itemText: { color: '#4A4A4A', marginTop: 4 },
  total: { fontWeight: '700', color: '#111111', marginTop: 8 },
  emptyText: { color: '#6B6B6B', textAlign: 'center', marginVertical: 16 },
  button: { backgroundColor: '#FF6600', borderRadius: 8, paddingVertical: 12, paddingHorizontal: 24 },
  buttonText: { color: '#FFFFFF', fontWeight: '700' },
  pager: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', paddingVertical: 8 },
  pagerText: { color: '#FF6600', fontWeight: '600' },
  disabled: { color: '#BDBDBD' },
})
