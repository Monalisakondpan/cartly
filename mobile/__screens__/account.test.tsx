import { jest, test, expect, beforeEach } from '@jest/globals'
import { Alert, Share } from 'react-native'
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native'
import type { DocumentNode } from 'graphql'
import { mockOperationName, SAMPLE_PASSWORD, type AnyFn } from './helpers'

const mockReplace = jest.fn<AnyFn>()
let mockParams: { role?: string } = { role: 'customer' }
jest.mock('expo-router', () => ({
  useRouter: () => ({ replace: mockReplace }),
  useLocalSearchParams: () => mockParams,
}))
const mockClear = jest.fn<AnyFn>(async () => {})
jest.mock('../session', () => ({
  getValidToken: async () => 'acc-token',
  clearSession: (...args: unknown[]) => mockClear(...(args as [])),
}))
const mockOps: Record<string, ReturnType<typeof jest.fn<AnyFn>>> = {}
const mockClientQuery = jest.fn<AnyFn>()
// The real client is one stable object; the screen's effect depends on it.
const mockClient = { query: (...args: unknown[]) => mockClientQuery(...args) }
jest.mock('@apollo/client/react', () => ({
  useMutation: (doc: DocumentNode) => {
    const name = mockOperationName(doc)
    mockOps[name] ??= jest.fn<AnyFn>()
    return [mockOps[name], { loading: false }]
  },
  useApolloClient: () => mockClient,
}))

import AccountScreen from '../app/account'

const confirmAlert = () => {
  const alert = jest.spyOn(Alert, 'alert')
  return () => {
    const buttons = alert.mock.calls.at(-1)![2]!
    return buttons.find((b) => b.style === 'destructive')!.onPress!()
  }
}

beforeEach(() => {
  jest.clearAllMocks()
  for (const k of Object.keys(mockOps)) delete mockOps[k]
  mockParams = { role: 'customer' }
  mockClientQuery.mockImplementation(async ({ query }: { query: DocumentNode }) =>
    mockOperationName(query) === 'ExportMyData'
      ? { data: { exportMyData: '{"account":{"email":"me@example.com"}}' } }
      : { data: { me: { email: 'me@example.com', emailVerified: false } } },
  )
})

test('shows the email address and offers a new confirmation link while unconfirmed', async () => {
  await render(<AccountScreen />)
  expect(await screen.findByText('me@example.com')).toBeTruthy()
  expect(screen.getByText(/Not confirmed yet/)).toBeTruthy()
  expect(screen.getByText('Send a new link')).toBeTruthy()
})

test('shares the account data with the share sheet', async () => {
  const share = jest.spyOn(Share, 'share').mockResolvedValue({ action: 'sharedAction', activityType: undefined })
  await render(<AccountScreen />)
  await fireEvent.press(screen.getByText('Share my data'))
  await waitFor(() =>
    expect(share).toHaveBeenCalledWith({ title: 'My Cartly data', message: '{"account":{"email":"me@example.com"}}' }),
  )
  expect(mockClientQuery).toHaveBeenCalledWith(
    expect.objectContaining({ context: { headers: { authorization: 'Bearer acc-token' } }, fetchPolicy: 'network-only' }),
  )
})

test('deleting the account needs the password and a confirmation, then logs out', async () => {
  await render(<AccountScreen />)
  await fireEvent.press(screen.getByText('Delete my account'))
  expect(screen.getByText('Enter your password to delete your account.')).toBeTruthy()

  const confirm = confirmAlert()
  await fireEvent.changeText(screen.getByLabelText('Your password'), SAMPLE_PASSWORD)
  await fireEvent.press(screen.getByText('Delete my account'))
  expect(mockOps.DeleteMyAccount).not.toHaveBeenCalled()

  mockOps.DeleteMyAccount.mockResolvedValue({ data: { deleteMyAccount: true } })
  await confirm()
  expect(mockOps.DeleteMyAccount).toHaveBeenCalledWith(expect.objectContaining({ variables: { password: SAMPLE_PASSWORD } }))
  expect(mockClear).toHaveBeenCalledWith('customer')
  expect(mockReplace).toHaveBeenCalledWith('/login')
})

test('a refused deletion keeps the session and says why', async () => {
  await render(<AccountScreen />)
  const confirm = confirmAlert()
  await fireEvent.changeText(screen.getByLabelText('Your password'), SAMPLE_PASSWORD)
  await fireEvent.press(screen.getByText('Delete my account'))
  mockOps.DeleteMyAccount.mockRejectedValue(new Error('you have orders on their way'))
  await confirm()
  expect(await screen.findByText(/orders on their way/)).toBeTruthy()
  expect(mockClear).not.toHaveBeenCalled()
})

test('admins get no data section', async () => {
  mockParams = { role: 'admin' }
  await render(<AccountScreen />)
  expect(screen.queryByText('Delete my account')).toBeNull()
  expect(screen.getByText('Log out of all devices')).toBeTruthy()
})
