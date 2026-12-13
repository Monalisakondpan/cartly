import { useState } from 'react'
import { View, Text, TextInput, TouchableOpacity, StyleSheet, ActivityIndicator } from 'react-native'
import { useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { useLocalSearchParams, useRouter } from 'expo-router'
import { errorMessage } from '../errors'

const REQUEST_RESET_MUTATION = gql`
  mutation RequestPasswordReset($emailAddress: String!, $role: String!) {
    requestPasswordReset(emailAddress: $emailAddress, role: $role)
  }
`

type Role = 'owner' | 'customer' | 'admin'

/**
 * Sends a password reset link by email. The link opens the Cartly website,
 * where the new password is set. The answer is the same whether or not the
 * email has an account, so nobody can use this to find out who is registered.
 */
export default function ForgotPasswordScreen() {
  const router = useRouter()
  const params = useLocalSearchParams<{ role?: string }>()
  const initial: Role = params.role === 'customer' || params.role === 'admin' ? params.role : 'owner'
  const [role, setRole] = useState<Role>(initial)
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [errorMsg, setErrorMsg] = useState('')
  const [requestReset, { loading }] = useMutation(REQUEST_RESET_MUTATION)

  const handleSubmit = async () => {
    setErrorMsg('')
    if (!/^\S+@\S+\.\S+$/.test(email.trim())) {
      setErrorMsg('Enter the email address of your account.')
      return
    }
    try {
      await requestReset({ variables: { emailAddress: email.trim(), role } })
      setSent(true)
    } catch (err) {
      setErrorMsg(errorMessage(err))
    }
  }

  return (
    <View style={styles.wrapper}>
      <View style={styles.header}>
        <Text style={styles.headerTitle} accessibilityRole="header">Reset Password</Text>
      </View>
      <View style={styles.container}>
        {sent ? (
          <>
            <Text style={styles.text}>
              If an account exists for {email.trim()}, a reset link is on its way. It works once and expires in 1 hour.
            </Text>
            <TouchableOpacity style={styles.button} onPress={() => router.back()} accessibilityRole="button">
              <Text style={styles.buttonText}>Back to login</Text>
            </TouchableOpacity>
          </>
        ) : (
          <>
            {initial !== 'admin' && (
              <View style={styles.toggleRow} accessibilityRole="radiogroup">
                {(['owner', 'customer'] as const).map((r) => (
                  <TouchableOpacity
                    key={r}
                    style={[styles.toggle, role === r && styles.toggleActive]}
                    onPress={() => setRole(r)}
                    accessibilityRole="radio"
                    accessibilityState={{ selected: role === r }}
                  >
                    <Text style={[styles.toggleText, role === r && styles.toggleTextActive]}>
                      {r === 'owner' ? 'Seller' : 'Customer'}
                    </Text>
                  </TouchableOpacity>
                ))}
              </View>
            )}
            <Text style={styles.label} nativeID="forgot-email">Email</Text>
            <TextInput
              style={styles.input}
              value={email}
              onChangeText={setEmail}
              autoCapitalize="none"
              autoCorrect={false}
              keyboardType="email-address"
              textContentType="emailAddress"
              accessibilityLabel="Email"
              accessibilityLabelledBy="forgot-email"
            />
            <TouchableOpacity style={styles.button} onPress={handleSubmit} disabled={loading} accessibilityRole="button">
              {loading ? <ActivityIndicator color="#fff" /> : <Text style={styles.buttonText}>Send reset link</Text>}
            </TouchableOpacity>
            {!!errorMsg && (
              <Text style={styles.errorText} accessibilityRole="alert">
                {errorMsg}
              </Text>
            )}
          </>
        )}
      </View>
    </View>
  )
}

const styles = StyleSheet.create({
  wrapper: { flex: 1, backgroundColor: '#FFFFFF' },
  header: { backgroundColor: '#111111', paddingTop: 50, paddingBottom: 16, paddingHorizontal: 20 },
  headerTitle: { fontSize: 22, fontWeight: '700', color: '#FFFFFF', textAlign: 'center' },
  container: { flex: 1, padding: 24, justifyContent: 'center' },
  text: { color: '#4A4A4A', fontSize: 15, textAlign: 'center', marginBottom: 20 },
  label: { color: '#4A4A4A', fontWeight: '600', marginBottom: 6 },
  input: {
    backgroundColor: '#F9F9F9',
    borderWidth: 1,
    borderColor: '#E5E5E5',
    borderRadius: 8,
    padding: 12,
    color: '#111111',
    marginBottom: 12,
  },
  toggleRow: { flexDirection: 'row', gap: 8, marginBottom: 20 },
  toggle: { flex: 1, padding: 10, borderRadius: 8, backgroundColor: '#F9F9F9', borderWidth: 1, borderColor: '#E5E5E5', alignItems: 'center' },
  toggleActive: { backgroundColor: '#FF6600', borderColor: '#FF6600' },
  toggleText: { color: '#4A4A4A', fontWeight: '600' },
  toggleTextActive: { color: '#FFFFFF' },
  button: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center', marginTop: 8 },
  buttonText: { color: '#FFFFFF', fontWeight: '700', fontSize: 16 },
  errorText: { color: '#DC2626', marginTop: 12, textAlign: 'center' },
})
