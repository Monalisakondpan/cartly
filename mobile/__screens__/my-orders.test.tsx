import { jest, test, expect, beforeEach } from '@jest/globals'
import type { AnyFn } from './helpers'
import { Alert } from 'react-native'
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native'

const mockReplace = jest.fn<AnyFn>()
const mockPush = jest.fn<AnyFn>()
jest.mock('expo-router', () => ({
  useRouter: () => ({ replace: mockReplace, push: mockPush }),
  useFocusEffect: (cb: () => void) => require('react').useEffect(cb, [cb]),
}))
let mockToken: string | null = 'cust-token'
jest.mock('../tokenStore', () => ({ tokenStore: { get: async () => mockToken } }))
jest.mock('../session', () => ({ logoutSession: jest.fn<AnyFn>(async () => {}) }))
let mockQuery: { data?: unknown; loading?: boolean; error?: Error } = {}
const mockRefetch = jest.fn<AnyFn>()
const mockQueryOptions = jest.fn<AnyFn>()
const mockCancel = jest.fn<AnyFn>()
jest.mock('@apollo/client/react', () => ({
  useQuery: (_doc: unknown, options: unknown) => {
    mockQueryOptions(options)
    return { loading: false, refetch: mockRefetch, ...mockQuery }
  },
  useMutation: () => [mockCancel, { loading: false }],
}))

import MyOrdersScreen from '../app/my-orders'

const order = (id: string, status: string) => ({
  id,
  storeName: 'Tea Corner',
  createdAt: '2026-12-01T10:00:00Z',
  status,
  total: 25,
  items: [{ id: `i${id}`, productName: 'Green Tea', quantity: 2, priceAtPurchase: 12.5 }],
  shipping: { fullName: 'Ravi Kumar', phone: '+91 98765 43210', line1: '22 Lake View', line2: null, city: 'Pune', postalCode: '411001', country: 'India' },
})

beforeEach(() => {
  jest.clearAllMocks()
  mockToken = 'cust-token'
  mockQuery = {}
})


test('lists the orders with items, status and the customer token', async () => {
  mockQuery = { data: { customerOrders: [order('7', 'shipped')] } }
  await render(<MyOrdersScreen />)
  expect(await screen.findByText(/Order #7/)).toBeTruthy()
  expect(screen.getByText('Shipped')).toBeTruthy()
  expect(screen.getByText(/Green Tea × 2 — \$12.50 each/)).toBeTruthy()
  await waitFor(() =>
    expect(mockQueryOptions).toHaveBeenLastCalledWith(
      expect.objectContaining({ skip: false, context: { headers: { authorization: 'Bearer cust-token' } } }),
    ),
  )
  // Shipped orders can't be cancelled by the customer.
  expect(screen.queryByLabelText('Cancel order 7')).toBeNull()
})

test('cancelling asks first, and only cancels when confirmed', async () => {
  mockQuery = { data: { customerOrders: [order('8', 'pending')] } }
  mockCancel.mockResolvedValue({ data: {} })
  const alert = jest.spyOn(Alert, 'alert')
  await render(<MyOrdersScreen />)
  await fireEvent.press(await screen.findByLabelText('Cancel order 8'))
  const buttons = alert.mock.calls[0][2]!
  expect(buttons.map((b) => b.text)).toEqual(['Keep order', 'Cancel order'])
  expect(mockCancel).not.toHaveBeenCalled()
  await buttons[1].onPress!()
  expect(mockCancel).toHaveBeenCalledWith(expect.objectContaining({ variables: { orderId: '8' } }))
})

test('asks a logged-out visitor to log in', async () => {
  mockToken = null
  await render(<MyOrdersScreen />)
  expect(await screen.findByText('Log in as a customer to see your orders.')).toBeTruthy()
})

test('says when there are no orders yet', async () => {
  mockQuery = { data: { customerOrders: [] } }
  await render(<MyOrdersScreen />)
  expect(await screen.findByText('You haven’t placed any orders yet.')).toBeTruthy()
})
