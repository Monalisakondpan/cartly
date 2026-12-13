import { StyleSheet, Text, TextInput, View, type KeyboardTypeOptions } from 'react-native'
import { addressLines, type ShippingAddress } from '../shipping'

type Field = {
  key: keyof ShippingAddress
  label: string
  keyboardType?: KeyboardTypeOptions
  autoComplete?: 'name' | 'tel' | 'street-address' | 'postal-code' | 'country'
}

const FIELDS: Field[] = [
  { key: 'fullName', label: 'Recipient name', autoComplete: 'name' },
  { key: 'phone', label: 'Phone', keyboardType: 'phone-pad', autoComplete: 'tel' },
  { key: 'line1', label: 'Address line 1', autoComplete: 'street-address' },
  { key: 'line2', label: 'Address line 2 (optional)' },
  { key: 'city', label: 'City' },
  { key: 'postalCode', label: 'Postal code', autoComplete: 'postal-code' },
  { key: 'country', label: 'Country', autoComplete: 'country' },
]

/** The delivery address fields of the checkout screen. */
export function ShippingFields({ value, onChange }: { value: ShippingAddress; onChange: (a: ShippingAddress) => void }) {
  return (
    <View style={styles.fields}>
      <Text style={styles.title}>Delivery address</Text>
      {FIELDS.map((f) => (
        <TextInput
          key={f.key}
          style={styles.input}
          placeholder={f.label}
          accessibilityLabel={f.label}
          placeholderTextColor="#9a9a9a"
          value={value[f.key] ?? ''}
          onChangeText={(text) => onChange({ ...value, [f.key]: text })}
          keyboardType={f.keyboardType}
          autoComplete={f.autoComplete}
          autoCapitalize={f.key === 'postalCode' ? 'characters' : 'words'}
        />
      ))}
    </View>
  )
}

/** Where an order goes, for order cards. Old orders have no address. */
export function DeliveryDetails({ shipping, email }: { shipping?: ShippingAddress | null; email?: string | null }) {
  return (
    <View style={styles.details}>
      <Text style={styles.detailsTitle}>Deliver to</Text>
      {shipping ? (
        addressLines(shipping).map((line) => (
          <Text key={line} style={styles.detailsLine}>
            {line}
          </Text>
        ))
      ) : (
        <Text style={styles.detailsMuted}>No address (placed before addresses were collected)</Text>
      )}
      {email ? <Text style={styles.detailsLine}>Email: {email}</Text> : null}
    </View>
  )
}

const styles = StyleSheet.create({
  fields: { marginBottom: 6 },
  title: { fontSize: 15, fontWeight: '700', color: '#111111', marginBottom: 10 },
  input: { backgroundColor: '#FFFFFF', borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 8, padding: 12, color: '#111111', marginBottom: 10 },
  details: { marginVertical: 8 },
  detailsTitle: { fontSize: 13, fontWeight: '700', color: '#111111', marginBottom: 2 },
  detailsLine: { fontSize: 13, color: '#4A4A4A' },
  detailsMuted: { fontSize: 13, color: '#9a9a9a' },
})
