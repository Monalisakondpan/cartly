import { useState, useEffect, useRef } from 'react'
import { useLocalSearchParams, useRouter } from 'expo-router'
import { useApolloClient, useMutation, useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import AsyncStorage from '@react-native-async-storage/async-storage'
import {
  View,
  Text,
  TextInput,
  TouchableOpacity,
  StyleSheet,
  ScrollView,
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
  Image,
} from 'react-native'
import { saveSession } from '../../../session'
import { tokenStore } from '../../../tokenStore'
import { clearOrderKey, orderKeyFor } from '../../../checkoutKey'
import { imageUri } from '../../../config'
import { type CartItem, type FreshProduct, cartTotalCents, formatAmount, formatMoney, parseCart, reconcileCart } from '../../../cart'
import { ShippingFields } from '../../../components/delivery'
import { addressError, cleanAddress, emptyAddress, type ShippingAddress } from '../../../shipping'
import { type AuthPayload, required } from '../../../apiTypes'
import { errorMessage } from '../../../errors'

type PlacedOrder = { id: string; status: string; total: number }

const REGISTER_CUSTOMER_MUTATION = gql`
  mutation RegisterCustomer($email: String!, $password: String!, $fullName: String!) {
    registerCustomer(input: { email: $email, password: $password, fullName: $fullName }) {
      token
      refreshToken
    }
  }
`

const LOGIN_CUSTOMER_MUTATION = gql`
  mutation LoginCustomer($email: String!, $password: String!) {
    loginCustomer(input: { email: $email, password: $password }) {
      token
      refreshToken
    }
  }
`

// The slug comes from the link, so it is sent as a variable. Pasting it into
// the query text let a crafted link change the query itself.
const STORE_ID_QUERY = gql`
  query StoreId($slug: String!) {
    storeBySlug(slug: $slug) {
      id
    }
  }
`

// The store's current prices for what is in the cart, so the total shown is
// the total charged.
const CART_PRICES_QUERY = gql`
  query CartPrices($slug: String!, $ids: [ID!]!) {
    cartProducts(storeSlug: $slug, ids: $ids) {
      id
      name
      price
      stockQuantity
    }
  }
`

const CREATE_ORDER_MUTATION = gql`
  mutation CreateOrder(
    $storeId: ID!
    $items: [OrderItemInput!]!
    $idempotencyKey: String
    $shipping: ShippingAddressInput!
    $expectedTotal: Float
  ) {
    createOrder(
      input: { storeId: $storeId, items: $items, idempotencyKey: $idempotencyKey, shipping: $shipping, expectedTotal: $expectedTotal }
    ) {
      id
      status
      total
    }
  }
`


export default function CheckoutScreen() {
  const { slug } = useLocalSearchParams<{ slug: string }>()
  const router = useRouter()

  const [items, setItems] = useState<CartItem[]>([])
  const [mode, setMode] = useState<'login' | 'register'>('login')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [fullName, setFullName] = useState('')
  const [customerToken, setCustomerToken] = useState<string | null>(null)
  const [orderResult, setOrderResult] = useState<PlacedOrder | null>(null)
  const [errorMsg, setErrorMsg] = useState('')
  const [shipping, setShipping] = useState<ShippingAddress>(emptyAddress)

  const cartKey = `cart_${slug}`

  useEffect(() => {
    const load = async () => {
      const stored = await AsyncStorage.getItem(cartKey)
      setItems(parseCart(stored))
      const token = await tokenStore.get('customerToken')
      setCustomerToken(token)
    }
    load()
  }, [cartKey])

  const [registerCustomer, { loading: registering }] = useMutation<{ registerCustomer: AuthPayload }>(REGISTER_CUSTOMER_MUTATION)
  const [loginCustomer, { loading: loggingIn }] = useMutation<{ loginCustomer: AuthPayload }>(LOGIN_CUSTOMER_MUTATION)
  const [createOrder, { loading: ordering }] = useMutation<{ createOrder: PlacedOrder }>(CREATE_ORDER_MUTATION)
  const client = useApolloClient()

  // Check the cart against the store's current prices and stock, and say
  // what changed, so the total shown is the total charged.
  const ids = items.map((i) => i.id)
  const prices = useQuery<{ cartProducts: FreshProduct[] }>(CART_PRICES_QUERY, {
    variables: { slug, ids },
    skip: !slug || ids.length === 0,
    fetchPolicy: 'network-only',
  })
  const [priceNotes, setPriceNotes] = useState<string[]>([])
  const [checkedPrices, setCheckedPrices] = useState<FreshProduct[] | undefined>(undefined)
  const fresh = prices.data?.cartProducts
  if (fresh && fresh !== checkedPrices) {
    setCheckedPrices(fresh)
    const result = reconcileCart(items, fresh)
    if (result.notes.length > 0) {
      setPriceNotes(result.notes)
      setItems(result.items)
      AsyncStorage.setItem(cartKey, JSON.stringify(result.items))
    }
  }

  const totalCents = cartTotalCents(items)

  const handleAuth = async () => {
    setErrorMsg('')
    try {
      if (mode === 'register') {
        const result = await registerCustomer({ variables: { email, password, fullName } })
        const auth = required(result.data?.registerCustomer, 'Sign-up')
        await saveSession('customer', auth.token, auth.refreshToken)
        setCustomerToken(auth.token)
      } else {
        const result = await loginCustomer({ variables: { email, password } })
        const auth = required(result.data?.loginCustomer, 'Login')
        await saveSession('customer', auth.token, auth.refreshToken)
        setCustomerToken(auth.token)
      }
    } catch (err) {
      setErrorMsg(errorMessage(err))
    }
  }

  // Blocks a second tap while the first order is still being sent.
  const placing = useRef(false)

  const handlePlaceOrder = async () => {
    if (placing.current) return
    const problem = addressError(shipping)
    if (problem) {
      setErrorMsg(problem)
      return
    }
    placing.current = true
    setErrorMsg('')
    try {
      const idempotencyKey = await orderKeyFor(slug, items)
      const storeRes = await client.query<{ storeBySlug: { id: string } | null }>({
        query: STORE_ID_QUERY,
        variables: { slug },
        fetchPolicy: 'network-only',
      })
      const storeId = storeRes.data?.storeBySlug?.id
      if (!storeId) {
        setErrorMsg('This store is no longer available.')
        return
      }

      const result = await createOrder({
        variables: {
          storeId,
          items: items.map((item) => ({ productId: item.id, quantity: item.quantity })),
          idempotencyKey,
          shipping: cleanAddress(shipping),
          expectedTotal: totalCents / 100,
        },
        context: { headers: { authorization: `Bearer ${customerToken}` } },
      })
      setOrderResult(required(result.data?.createOrder, 'Placing the order'))
      await AsyncStorage.removeItem(cartKey)
      await clearOrderKey(slug)
    } catch (err) {
      setErrorMsg(errorMessage(err))
      // Prices or stock may have changed: show the cart as it is now.
      prices.refetch?.()
    } finally {
      placing.current = false
    }
  }

  if (orderResult) {
    return (
      <View style={styles.centered}>
        <Text style={styles.successTitle}>Order Placed!</Text>
        <Text style={styles.successText}>Order #{orderResult.id}</Text>
        <Text style={styles.successText}>Total: {formatAmount(orderResult.total)}</Text>
        <Text style={styles.successText}>Status: {orderResult.status}</Text>
        <TouchableOpacity style={styles.backButton} onPress={() => router.push(`/store/${slug}`)}>
          <Text style={styles.backButtonText}>Back to Store</Text>
        </TouchableOpacity>
        <TouchableOpacity style={styles.backButton} onPress={() => router.push('/my-orders')} accessibilityRole="button">
          <Text style={styles.backButtonText}>View My Orders</Text>
        </TouchableOpacity>
      </View>
    )
  }

  return (
    <View style={styles.wrapper}>
      <View style={styles.header}>
        <Text style={styles.headerTitle}>Checkout</Text>
      </View>
      <KeyboardAvoidingView style={{ flex: 1 }} behavior={Platform.OS === 'ios' ? 'padding' : 'height'}>
        <ScrollView contentContainerStyle={styles.container} keyboardShouldPersistTaps="handled">
          {priceNotes.length > 0 && (
            <View style={styles.noticeCard} accessibilityRole="alert">
              <Text style={styles.noticeTitle}>Your cart was updated</Text>
              {priceNotes.map((n) => (
                <Text key={n} style={styles.noticeText}>• {n}</Text>
              ))}
            </View>
          )}
          <View style={styles.summaryCard}>
            <Text style={styles.summaryTitle}>Order Summary</Text>
            {items.map((item) => (
              <View key={item.id} style={styles.summaryRow}>
                {item.imageUrl ? (
                  <Image source={{ uri: imageUri(item.imageUrl) }} style={styles.summaryImage} />
                ) : (
                  <View style={styles.summaryImagePlaceholder} />
                )}
                <Text style={styles.summaryItemText}>{item.name} x {item.quantity}</Text>
                <Text style={styles.summaryItemPrice}>{formatMoney(cartTotalCents([item]))}</Text>
              </View>
            ))}
            <View style={styles.totalRow}>
              <Text style={styles.totalLabel}>Total</Text>
              <Text style={styles.totalValue}>{formatMoney(totalCents)}</Text>
            </View>
          </View>

          {!customerToken ? (
            <View style={styles.authCard}>
              <Text style={styles.authTitle}>{mode === 'login' ? 'Log In' : 'Create Account'}</Text>

              {mode === 'register' && (
                <TextInput
                  style={styles.input}
                  placeholder="Full Name"
                  accessibilityLabel="Full Name"
                  placeholderTextColor="#9a9a9a"
                  value={fullName}
                  onChangeText={setFullName}
                />
              )}
              <TextInput
                style={styles.input}
                placeholder="Email"
                accessibilityLabel="Email"
                placeholderTextColor="#9a9a9a"
                value={email}
                onChangeText={setEmail}
                autoCapitalize="none"
                keyboardType="email-address"
              />
              <View style={styles.passwordRow}>
                <TextInput
                  style={styles.passwordInput}
                  placeholder="Password"
                  accessibilityLabel="Password"
                  placeholderTextColor="#9a9a9a"
                  value={password}
                  onChangeText={setPassword}
                  secureTextEntry={!showPassword}
                />
                <TouchableOpacity
              onPress={() => setShowPassword(!showPassword)}
              style={styles.eyeButton}
              accessibilityRole="button"
              accessibilityLabel={showPassword ? 'Hide password' : 'Show password'}
            >
                  <Text importantForAccessibility="no" accessibilityElementsHidden>{showPassword ? '🙈' : '👁️'}</Text>
                </TouchableOpacity>
              </View>

              <TouchableOpacity style={styles.authButton} onPress={handleAuth} disabled={registering || loggingIn}>
                {registering || loggingIn ? (
                  <ActivityIndicator color="#fff" />
                ) : (
                  <Text style={styles.authButtonText}>{mode === 'login' ? 'Log In' : 'Create Account'}</Text>
                )}
              </TouchableOpacity>

              <TouchableOpacity onPress={() => setMode(mode === 'login' ? 'register' : 'login')}>
                <Text style={styles.switchModeText}>
                  {mode === 'login' ? "No account yet? Create one" : 'Already have an account? Log in'}
                </Text>
              </TouchableOpacity>
            </View>
          ) : (
            <View style={styles.authCard}>
              <Text style={styles.loggedInText}>Logged in as customer</Text>
              <ShippingFields value={shipping} onChange={setShipping} />
              <TouchableOpacity style={styles.placeOrderButton} onPress={handlePlaceOrder} disabled={ordering}>
                {ordering ? (
                  <ActivityIndicator color="#fff" />
                ) : (
                  <Text style={styles.placeOrderButtonText}>Place Order</Text>
                )}
              </TouchableOpacity>
            </View>
          )}

          {errorMsg ? <Text style={styles.errorText}>{errorMsg}</Text> : null}
        </ScrollView>
      </KeyboardAvoidingView>
    </View>
  )
}

const styles = StyleSheet.create({
  noticeCard: { backgroundColor: '#FFF7ED', borderColor: '#B45309', borderWidth: 1, borderRadius: 10, padding: 12, marginBottom: 12 },
  noticeTitle: { color: '#7C2D12', fontWeight: '700', marginBottom: 4 },
  noticeText: { color: '#7C2D12', fontSize: 13, marginTop: 2 },
  wrapper: { flex: 1, backgroundColor: '#FFFFFF' },
  header: {
    backgroundColor: '#111111',
    paddingTop: 50,
    paddingBottom: 16,
    paddingHorizontal: 20,
  },
  headerTitle: { fontSize: 22, fontWeight: '700', color: '#FFFFFF' },
  container: { flexGrow: 1, padding: 20 },
  centered: { flex: 1, backgroundColor: '#FFFFFF', justifyContent: 'center', alignItems: 'center', padding: 20 },
  summaryCard: { backgroundColor: '#F9F9F9', borderRadius: 8, padding: 16, marginBottom: 20, borderWidth: 1, borderColor: '#E5E5E5' },
  summaryTitle: { fontSize: 16, fontWeight: '700', color: '#111111', marginBottom: 12 },
  summaryRow: { flexDirection: 'row', alignItems: 'center', gap: 10, marginBottom: 8 },
  summaryImage: { width: 40, height: 40, borderRadius: 6 },
  summaryImagePlaceholder: { width: 40, height: 40, borderRadius: 6, backgroundColor: '#E5E5E5' },
  summaryItemText: { flex: 1, color: '#111111', fontSize: 13 },
  summaryItemPrice: { color: '#111111', fontSize: 13, fontWeight: '700' },
  totalRow: { flexDirection: 'row', justifyContent: 'space-between', marginTop: 10, paddingTop: 10, borderTopWidth: 1, borderTopColor: '#E5E5E5' },
  totalLabel: { color: '#111111', fontWeight: '700', fontSize: 16 },
  totalValue: { color: '#111111', fontWeight: '700', fontSize: 16 },
  authCard: { backgroundColor: '#F9F9F9', borderRadius: 8, padding: 16, borderWidth: 1, borderColor: '#E5E5E5' },
  authTitle: { fontSize: 16, fontWeight: '700', color: '#111111', marginBottom: 12 },
  input: { backgroundColor: '#FFFFFF', borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 8, padding: 12, color: '#111111', marginBottom: 10 },
  passwordRow: { flexDirection: 'row', alignItems: 'center', backgroundColor: '#FFFFFF', borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 8, marginBottom: 10 },
  passwordInput: { flex: 1, padding: 12, color: '#111111' },
  eyeButton: { paddingHorizontal: 12 },
  authButton: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center', marginTop: 6 },
  authButtonText: { color: '#FFFFFF', fontWeight: '700' },
  switchModeText: { color: '#FF6600', textAlign: 'center', marginTop: 12, fontSize: 13 },
  loggedInText: { color: '#4A4A4A', marginBottom: 12, fontSize: 13 },
  placeOrderButton: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center' },
  placeOrderButtonText: { color: '#FFFFFF', fontWeight: '700', fontSize: 16 },
  errorText: { color: '#DC2626', marginTop: 12, textAlign: 'center' },
  successTitle: { fontSize: 24, fontWeight: '700', color: '#111111', marginBottom: 12 },
  successText: { color: '#4A4A4A', fontSize: 14, marginBottom: 4 },
  backButton: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, marginTop: 20 },
  backButtonText: { color: '#FFFFFF', fontWeight: '700' },
})