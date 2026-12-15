import { jest, test, expect, beforeEach } from '@jest/globals'
import type { AnyFn } from './helpers'
import { fireEvent, render, screen } from '@testing-library/react-native'

const mockBack = jest.fn<AnyFn>()
let mockParams: { role?: string } = {}
jest.mock('expo-router', () => ({
  useRouter: () => ({ back: mockBack }),
  useLocalSearchParams: () => mockParams,
}))
const mockRequest = jest.fn<AnyFn>()
jest.mock('@apollo/client/react', () => ({ useMutation: () => [mockRequest, { loading: false }] }))

import ForgotPasswordScreen from '../app/forgot-password'

beforeEach(() => {
  jest.clearAllMocks()
  mockParams = {}
})

test('sends a reset link for the chosen account type and says so without revealing if the account exists', async () => {
  mockRequest.mockResolvedValue({ data: { requestPasswordReset: true } })
  mockParams = { role: 'owner' }
  await render(<ForgotPasswordScreen />)
  await fireEvent.press(screen.getByText('Customer'))
  await fireEvent.changeText(screen.getByLabelText('Email'), '  buyer@example.com ')
  await fireEvent.press(screen.getByText('Send reset link'))
  expect(mockRequest).toHaveBeenCalledWith({ variables: { emailAddress: 'buyer@example.com', role: 'customer' } })
  expect(await screen.findByText(/If an account exists for buyer@example.com/)).toBeTruthy()
})

test('refuses an address that is not an email before calling the server', async () => {
  await render(<ForgotPasswordScreen />)
  await fireEvent.changeText(screen.getByLabelText('Email'), 'not-an-email')
  await fireEvent.press(screen.getByText('Send reset link'))
  expect(screen.getByText('Enter the email address of your account.')).toBeTruthy()
  expect(mockRequest).not.toHaveBeenCalled()
})

test('shows the server message when the request is refused', async () => {
  mockRequest.mockRejectedValue(new Error('please wait a minute before asking again'))
  await render(<ForgotPasswordScreen />)
  await fireEvent.changeText(screen.getByLabelText('Email'), 'me@example.com')
  await fireEvent.press(screen.getByText('Send reset link'))
  expect(await screen.findByText(/wait a minute/)).toBeTruthy()
})

test('opened from the admin login, it resets an admin account and hides the toggle', async () => {
  mockRequest.mockResolvedValue({ data: { requestPasswordReset: true } })
  mockParams = { role: 'admin' }
  await render(<ForgotPasswordScreen />)
  expect(screen.queryByText('Customer')).toBeNull()
  await fireEvent.changeText(screen.getByLabelText('Email'), 'admin@example.com')
  await fireEvent.press(screen.getByText('Send reset link'))
  expect(mockRequest).toHaveBeenCalledWith({ variables: { emailAddress: 'admin@example.com', role: 'admin' } })
})
