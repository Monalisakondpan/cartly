import type { ShippingAddress } from './shipping'
import { addressLines } from './shipping'

type Field = { key: keyof ShippingAddress; label: string; autoComplete: string; optional?: boolean; type?: string }

const FIELDS: Field[] = [
  { key: 'fullName', label: 'Recipient name', autoComplete: 'name' },
  { key: 'phone', label: 'Phone', autoComplete: 'tel', type: 'tel' },
  { key: 'line1', label: 'Address line 1', autoComplete: 'address-line1' },
  { key: 'line2', label: 'Address line 2 (optional)', autoComplete: 'address-line2', optional: true },
  { key: 'city', label: 'City', autoComplete: 'address-level2' },
  { key: 'postalCode', label: 'Postal code', autoComplete: 'postal-code' },
  { key: 'country', label: 'Country', autoComplete: 'country-name' },
]

/** The delivery address fields of the checkout form. */
export function ShippingForm({ value, onChange }: { value: ShippingAddress; onChange: (a: ShippingAddress) => void }) {
  return (
    <fieldset style={{ border: 'none', padding: 0, margin: '0 0 12px' }}>
      <legend style={{ fontWeight: 700, marginBottom: '8px' }}>Delivery address</legend>
      {FIELDS.map((f) => (
        <div key={f.key} style={{ marginBottom: '10px' }}>
          <label htmlFor={`ship-${f.key}`}>{f.label}</label>
          <br />
          <input
            id={`ship-${f.key}`}
            type={f.type ?? 'text'}
            value={value[f.key] ?? ''}
            onChange={(e) => onChange({ ...value, [f.key]: e.target.value })}
            required={!f.optional}
            autoComplete={f.autoComplete}
            style={{ width: '100%' }}
          />
        </div>
      ))}
    </fieldset>
  )
}

/** Where an order goes, for order cards. Old orders have no address. */
export function DeliveryDetails({ shipping, email }: { shipping?: ShippingAddress | null; email?: string | null }) {
  return (
    <div style={{ fontSize: '14px', margin: '8px 0', lineHeight: 1.4 }}>
      <strong>Deliver to</strong>
      {shipping ? (
        addressLines(shipping).map((line) => <div key={line}>{line}</div>)
      ) : (
        <div style={{ color: 'var(--color-muted)' }}>No address (placed before addresses were collected)</div>
      )}
      {email && <div>Email: {email}</div>}
    </div>
  )
}
