import { defineConfig } from 'vitest/config'

// Unit tests for the app's plain TypeScript logic (sessions, cart, forms).
// Screens are checked by the type-checker and by hand in Expo Go.
export default defineConfig({
  test: {
    include: ['**/*.test.ts'],
    exclude: ['node_modules/**'],
    environment: 'node',
  },
})
