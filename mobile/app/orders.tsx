import { useState, useEffect, useCallback } from 'react'
import { useQuery, useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { useRouter, useFocusEffect } from 'expo-router'
import { tokenStore } from '../tokenStore'
import { View, Text, StyleSheet, FlatList, ActivityIndicator, TouchableOpacity, Alert } from 'react-native'
import { canMoveTo, orderItemName, statusChoices } from '../orderStatus'
import { DeliveryDetails } from '../components/delivery'
import type { ShippingAddress } from '../shipping'
import { formatMoney } from '../cart'
import { Pager } from '../components/pager'
import { PAGE_SIZE, pageOf } from '../paging'
import { errorMessage } from '../errors'
import { ErrorNotice } from '../components/error-notice'

const MY_ORDERS_QUERY = gql`
  query MyOrders($limit: Int, $offset: Int) {
    myOrders(limit: $limit, offset: $offset) {
      id
      status
      total
      customerEmail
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
        productId
        productName
        quantity
        priceAtPurchase
      }
    }
  }
`

const UPDATE_ORDER_STATUS_MUTATION = gql`
  mutation UpdateOrderStatus($orderId: ID!, $status: String!) {
    updateOrderStatus(orderId: $orderId, input: { status: $status }) {
      id
      status
    }
  }
`

type OrderItem = { id: string; productId: string; productName: string | null; quantity: number; priceAtPurchase: number }
type Order = {
  id: string
  status: string
  total: number
  items: OrderItem[]
  shipping?: ShippingAddress | null
  customerEmail?: string | null
}

export default function OrdersScreen() {
  const router = useRouter()
  const [token, setToken] = useState<string | null>(null)
  const [tokenLoaded, setTokenLoaded] = useState(false)

  useEffect(() => {
    tokenStore.get('token').then((stored) => {
      setToken(stored)
      setTokenLoaded(true)
      if (!stored) router.replace('/login')
    })
  }, [router])

  const [offset, setOffset] = useState(0)
  const { data, loading, error, refetch } = useQuery<{ myOrders: Order[] }>(MY_ORDERS_QUERY, {
    skip: !token,
    variables: { limit: PAGE_SIZE + 1, offset },
    context: { headers: { authorization: `Bearer ${token}` } },
  })

  const [updateStatus] = useMutation(UPDATE_ORDER_STATUS_MUTATION, {
    context: { headers: { authorization: `Bearer ${token}` } },
  })

  useFocusEffect(
    useCallback(() => {
      if (token) refetch()
    }, [token, refetch])
  )

  const changeStatus = async (orderId: string, status: string) => {
    try {
      await updateStatus({ variables: { orderId, status } })
    } catch (err: any) {
      Alert.alert('Could not change the status', errorMessage(err))
    }
    refetch()
  }

  const handleStatusChange = (order: Order, status: string) => {
    if (!canMoveTo(order.status, status)) return
    if (status === 'cancelled') {
      Alert.alert(`Cancel order #${order.id}?`, 'Its items go back into stock. This cannot be undone.', [
        { text: 'Keep order', style: 'cancel' },
        { text: 'Cancel order', style: 'destructive', onPress: () => changeStatus(order.id, status) },
      ])
      return
    }
    changeStatus(order.id, status)
  }

  if (!tokenLoaded || loading) {
    return (
      <View style={styles.centered}>
        <ActivityIndicator size="large" color="#FF6600" />
      </View>
    )
  }

  if (error && !data) return <ErrorNotice error={error} onRetry={() => refetch()} />

  const ordersPage = pageOf(data?.myOrders)
  const orders = ordersPage.items

  return (
    <View style={styles.wrapper}>
      <View style={styles.header}>
        <Text style={styles.headerTitle}>Orders</Text>
      </View>
      <FlatList
        style={styles.container}
        data={orders}
        keyExtractor={(item) => item.id}
        ListFooterComponent={<Pager offset={offset} hasNext={ordersPage.hasNext} onChange={setOffset} />}
        contentContainerStyle={styles.list}
        renderItem={({ item }) => (
          <View style={styles.orderCard}>
            <Text style={styles.orderTitle}>Order #{item.id}</Text>
            <DeliveryDetails shipping={item.shipping} email={item.customerEmail} />
            {item.items.map((li) => (
              <Text key={li.id} style={styles.itemText}>
                {orderItemName(li)} × {li.quantity} — {formatMoney(Math.round(li.priceAtPurchase * 100) * li.quantity)}
              </Text>
            ))}
            <Text style={styles.totalText}>Total: {formatMoney(Math.round(item.total * 100))}</Text>

            <View style={styles.statusRow}>
              {statusChoices(item.status).map((status) => (
                <TouchableOpacity
                  key={status}
                  style={[styles.statusButton, item.status === status && styles.statusButtonActive]}
                  onPress={() => handleStatusChange(item, status)}
                  disabled={item.status === status}
                  accessibilityRole="button"
                  accessibilityState={{ selected: item.status === status, disabled: item.status === status }}
                  accessibilityLabel={item.status === status ? `Status: ${status}` : `Mark order ${item.id} as ${status}`}
                >
                  <Text
                    style={[styles.statusButtonText, item.status === status && styles.statusButtonTextActive]}
                  >
                    {status}
                  </Text>
                </TouchableOpacity>
              ))}
            </View>
          </View>
        )}
        ListEmptyComponent={<Text style={styles.emptyText}>No orders yet.</Text>}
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
  },
  headerTitle: { fontSize: 22, fontWeight: '700', color: '#FFFFFF' },
  container: { flex: 1, paddingHorizontal: 20 },
  centered: { flex: 1, justifyContent: 'center', alignItems: 'center', backgroundColor: '#FFFFFF' },
  list: { paddingTop: 16, paddingBottom: 40 },
  orderCard: {
    backgroundColor: '#F9F9F9',
    borderRadius: 8,
    padding: 16,
    marginBottom: 12,
    borderWidth: 1,
    borderColor: '#E5E5E5',
  },
  orderTitle: { fontSize: 16, fontWeight: '700', color: '#111111', marginBottom: 8 },
  itemText: { fontSize: 13, color: '#4A4A4A', marginBottom: 4 },
  totalText: { fontSize: 14, fontWeight: '700', color: '#111111', marginTop: 8, marginBottom: 12 },
  statusRow: { flexDirection: 'row', gap: 6, flexWrap: 'wrap' },
  statusButton: {
    paddingVertical: 6,
    paddingHorizontal: 10,
    borderRadius: 6,
    backgroundColor: '#FFFFFF',
    borderWidth: 1,
    borderColor: '#E5E5E5',
  },
  statusButtonActive: { backgroundColor: '#FF6600', borderColor: '#FF6600' },
  statusButtonText: { color: '#4A4A4A', fontSize: 11 },
  statusButtonTextActive: { color: '#FFFFFF', fontWeight: '700' },
  emptyText: { color: '#4A4A4A', textAlign: 'center', marginTop: 40 },
})