import { jest } from '@jest/globals'
// Shared mocks for screen tests (Jest + jest-expo).
jest.mock('@react-native-async-storage/async-storage', () =>
  require('@react-native-async-storage/async-storage/jest/async-storage-mock'),
)
