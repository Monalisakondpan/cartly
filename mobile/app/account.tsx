import { useState } from 'react'
import { View, Text, StyleSheet, TouchableOpacity, ScrollView, Alert, ActivityIndicator } from 'react-native'
import { useLocalSearchParams, useRouter } from 'expo-router'
import { useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { clearSession, getValidToken, type Role } from '../session'
import { errorMessage } from '../errors'

const LOGOUT_ALL_MUTATION = gql`
  mutation LogoutAllDevices {
    logoutAllDevices
  }
`

const ROLES: Role[] = ['owner', 'customer', 'admin']
const LOGIN_SCREEN: Record<Role, string> = { owner: '/login', customer: '/login', admin: '/admin-login' }

/** Account settings for the role in the route, e.g. /account?role=customer. */
export default function AccountScreen() {
  const router = useRouter()
  const params = useLocalSearchParams<{ role?: string }>()
  const role = ROLES.find((r) => r === params.role) ?? 'customer'
  const [logoutAll, { loading: endingAll }] = useMutation<{ logoutAllDevices: boolean }>(LOGOUT_ALL_MUTATION)
  const [error, setError] = useState('')

  const authContext = async () => {
    const token = await getValidToken(role)
    if (!token) throw new Error('Your session has ended. Please log in again.')
    return { headers: { authorization: `Bearer ${token}` } }
  }

  const endAllSessions = async () => {
    setError('')
    try {
      await logoutAll({ context: await authContext() })
      await clearSession(role)
      router.replace(LOGIN_SCREEN[role] as any)
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  const confirmLogoutAll = () => {
    Alert.alert(
      'Log out everywhere?',
      'Every phone and browser signed in to this account, including this one, will need to log in again.',
      [
        { text: 'Cancel', style: 'cancel' },
        { text: 'Log out everywhere', style: 'destructive', onPress: endAllSessions },
      ],
    )
  }

  return (
    <View style={styles.wrapper}>
      <View style={styles.header}>
        <Text style={styles.headerTitle} accessibilityRole="header">
          Account
        </Text>
      </View>

      <ScrollView contentContainerStyle={styles.container} keyboardShouldPersistTaps="handled">
        <View style={styles.card}>
          <Text style={styles.cardTitle}>Sessions</Text>
          <Text style={styles.muted}>
            Lost a phone or think someone else knows your password? End every session of this account at once.
          </Text>
          <TouchableOpacity
            style={styles.secondaryButton}
            onPress={confirmLogoutAll}
            disabled={endingAll}
            accessibilityRole="button"
          >
            {endingAll ? <ActivityIndicator color="#FF6600" /> : <Text style={styles.secondaryButtonText}>Log out of all devices</Text>}
          </TouchableOpacity>
        </View>

        {error ? (
          <Text style={styles.errorText} accessibilityRole="alert">
            {error}
          </Text>
        ) : null}
      </ScrollView>
    </View>
  )
}

const styles = StyleSheet.create({
  wrapper: { flex: 1, backgroundColor: '#FFFFFF' },
  header: {
    backgroundColor: '#111111',
    paddingTop: 50,
    paddingBottom: 16,
    paddingHorizontal: 20,
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
  },
  headerTitle: { fontSize: 20, fontWeight: '700', color: '#FFFFFF' },
  container: { padding: 20, gap: 16 },
  card: { backgroundColor: '#F9F9F9', borderRadius: 8, padding: 16, borderWidth: 1, borderColor: '#E5E5E5' },
  cardTitle: { fontSize: 16, fontWeight: '700', color: '#111111', marginBottom: 8 },
  muted: { color: '#4A4A4A', fontSize: 13, marginBottom: 12 },
  input: { backgroundColor: '#FFFFFF', borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 8, padding: 12, color: '#111111', marginBottom: 10 },
  primaryButton: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center' },
  primaryButtonText: { color: '#FFFFFF', fontWeight: '700' },
  secondaryButton: { borderWidth: 1, borderColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center' },
  secondaryButtonText: { color: '#FF6600', fontWeight: '700' },
  errorText: { color: '#DC2626', textAlign: 'center' },
  successText: { color: '#15803D', textAlign: 'center' },
})
