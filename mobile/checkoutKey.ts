import AsyncStorage from '@react-native-async-storage/async-storage'

type Line = { id: string; quantity: number }

/** A fingerprint of what is being bought, so a changed cart gets a new key. */
export function cartFingerprint(items: Line[]): string {
  return [...items]
    .sort((a, b) => a.id.localeCompare(b.id))
    .map((i) => `${i.id}x${i.quantity}`)
    .join(',')
}

function newKey(): string {
  const rnd = Math.random().toString(36).slice(2) + Math.random().toString(36).slice(2)
  return `${Date.now().toString(36)}-${rnd}`
}

/**
 * The idempotency key for checking out this cart. The same cart always gets
 * the same key, even across taps, retries after a network error or an app
 * restart, so the server returns the first order instead of creating a
 * second one. A new key is made only when the cart changes or after an
 * order succeeds (clearOrderKey).
 */
export async function orderKeyFor(slug: string, items: Line[]): Promise<string> {
  const storageKey = `order_key_${slug}`
  const fingerprint = cartFingerprint(items)
  const saved = await AsyncStorage.getItem(storageKey)
  if (saved) {
    try {
      const parsed = JSON.parse(saved) as { fingerprint: string; key: string }
      if (parsed.fingerprint === fingerprint && parsed.key) return parsed.key
    } catch {
      // corrupted entry: replace it below
    }
  }
  const key = newKey()
  await AsyncStorage.setItem(storageKey, JSON.stringify({ fingerprint, key }))
  return key
}

export function clearOrderKey(slug: string): Promise<void> {
  return AsyncStorage.removeItem(`order_key_${slug}`)
}
