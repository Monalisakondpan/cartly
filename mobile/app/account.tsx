import { useState } from 'react'
import { View, Text, TextInput, StyleSheet, TouchableOpacity, ScrollView, Alert, ActivityIndicator } from 'react-native'
import { useLocalSearchParams, useRouter } from 'expo-router'
import { useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { clearSession, getValidToken, type Role } from '../session'
import { errorMessage } from '../errors'
import { changePasswordError } from '../validation'

const LOGOUT_ALL_MUTATION = gql`
  mutation LogoutAllDevices {
    logoutAllDevices
  }
`

const CHANGE_PASSWORD_MUTATION = gql`
  mutation ChangePassword($currentPassword: String!, $newPassword: String!) {
    changePassword(currentPassword: $currentPassword, newPassword: $newPassword)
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
  const [changePassword, { loading: changing }] = useMutation<{ changePassword: boolean }>(CHANGE_PASSWORD_MUTATION)
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [confirm, setConfirm] = useState('')
  const [passwordMsg, setPasswordMsg] = useState('')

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

  const submitPasswordChange = async () => {
    const problem = changePasswordError(current, next, confirm)
    if (problem) {
      setPasswordMsg(problem)
      return
    }
    setPasswordMsg('')
    try {
      await changePassword({ variables: { currentPassword: current, newPassword: next }, context: await authContext() })
      // Every session ended on the server, this one too.
      await clearSession(role)
      Alert.alert('Password changed', 'Log in with your new password.')
      router.replace(LOGIN_SCREEN[role] as any)
    } catch (err) {
      setPasswordMsg(errorMessage(err))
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
          <Text style={styles.cardTitle}>Change password</Text>
          {[
            { label: 'Current password', value: current, set: setCurrent },
            { label: 'New password', value: next, set: setNext },
            { label: 'Confirm new password', value: confirm, set: setConfirm },
          ].map((f) => (
            <TextInput
              key={f.label}
              style={styles.input}
              placeholder={f.label}
              accessibilityLabel={f.label}
              placeholderTextColor="#9a9a9a"
              value={f.value}
              onChangeText={f.set}
              secureTextEntry
              autoCapitalize="none"
            />
          ))}
          <Text style={styles.muted}>
            At least 8 characters with an uppercase and a lowercase letter, a number and a special character. You will be
            logged out everywhere and log in again with the new password.
          </Text>
          <TouchableOpacity style={styles.primaryButton} onPress={submitPasswordChange} disabled={changing} accessibilityRole="button">
            {changing ? <ActivityIndicator color="#fff" /> : <Text style={styles.primaryButtonText}>Change password</Text>}
          </TouchableOpacity>
          {passwordMsg ? (
            <Text style={[styles.errorText, { marginTop: 10 }]} accessibilityRole="alert">
              {passwordMsg}
            </Text>
          ) : null}
        </View>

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
})
