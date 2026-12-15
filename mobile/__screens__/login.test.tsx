import { jest, test, expect, beforeEach } from '@jest/globals'
import { fireEvent, render, screen, waitFor } from '@testing-library/react-native'
import type { DocumentNode } from 'graphql'
import { mockOperationName, SAMPLE_PASSWORD, type AnyFn } from './helpers'

const mockReplace = jest.fn<AnyFn>()
const mockPush = jest.fn<AnyFn>()
jest.mock('expo-router', () => ({ useRouter: () => ({ replace: mockReplace, push: mockPush }) }))
const mockOps: Record<string, ReturnType<typeof jest.fn<AnyFn>>> = { Login: jest.fn<AnyFn>(), LoginCustomer: jest.fn<AnyFn>() }
jest.mock('@apollo/client/react', () => ({
  useMutation: (doc: DocumentNode) => [mockOps[mockOperationName(doc)], { loading: false }],
}))
const mockSaveSession = jest.fn<AnyFn>()
jest.mock('../session', () => ({ saveSession: (...args: unknown[]) => mockSaveSession(...args) }))

import LoginScreen from '../app/login'

beforeEach(() => {
  jest.clearAllMocks()
})

async function fillAndSubmit() {
  await fireEvent.changeText(screen.getByLabelText('Email'), 'me@example.com')
  await fireEvent.changeText(screen.getByLabelText('Password'), SAMPLE_PASSWORD)
  await fireEvent.press(screen.getByText('Login'))
}

test('a seller logs in, the session is saved and the dashboard opens', async () => {
  mockOps.Login.mockResolvedValue({ data: { login: { token: 'acc', refreshToken: 'ref' } } })
  await render(<LoginScreen />)
  await fillAndSubmit()
  await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/dashboard'))
  expect(mockOps.Login).toHaveBeenCalledWith({ variables: { email: 'me@example.com', password: SAMPLE_PASSWORD } })
  expect(mockSaveSession).toHaveBeenCalledWith('owner', 'acc', 'ref')
})

test('a customer logs in with the customer login', async () => {
  mockOps.LoginCustomer.mockResolvedValue({ data: { loginCustomer: { token: 'c-acc', refreshToken: 'c-ref' } } })
  await render(<LoginScreen />)
  await fireEvent.press(screen.getByText('Customer'))
  await fillAndSubmit()
  await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/explore'))
  expect(mockOps.Login).not.toHaveBeenCalled()
  expect(mockSaveSession).toHaveBeenCalledWith('customer', 'c-acc', 'c-ref')
})

test('a failed login shows the server message as an alert and stays on the screen', async () => {
  mockOps.Login.mockRejectedValue(new Error('invalid email or password'))
  await render(<LoginScreen />)
  await fillAndSubmit()
  expect(await screen.findByRole('alert')).toHaveTextContent('invalid email or password')
  expect(mockReplace).not.toHaveBeenCalled()
  expect(mockSaveSession).not.toHaveBeenCalled()
})

test('the password can be shown and hidden', async () => {
  await render(<LoginScreen />)
  expect(screen.getByLabelText('Password').props.secureTextEntry).toBe(true)
  await fireEvent.press(screen.getByLabelText('Show password'))
  expect(screen.getByLabelText('Password').props.secureTextEntry).toBe(false)
  expect(screen.getByLabelText('Hide password')).toBeTruthy()
})
