import { useEffect, useState } from 'react'
import { View, Text, TextInput, StyleSheet, TouchableOpacity, ScrollView, Alert, ActivityIndicator, Share } from 'react-native'
import { useLocalSearchParams, useRouter } from 'expo-router'
import { useApolloClient, useMutation } from '@apollo/client/react'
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

const ACCOUNT_QUERY = gql`
  query AccountStatus {
    me {
      id
      email
      emailVerified
    }
  }
`

const RESEND_VERIFICATION_MUTATION = gql`
  mutation ResendVerificationEmail {
    resendVerificationEmail
  }
`

const EXPORT_DATA_QUERY = gql`
  query ExportMyData {
    exportMyData
  }
`

const DELETE_ACCOUNT_MUTATION = gql`
  mutation DeleteMyAccount($password: String!) {
    deleteMyAccount(password: $password)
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
  const client = useApolloClient()
  const [me, setMe] = useState<{ email: string; emailVerified: boolean } | null>(null)
  const [resend, { loading: resending }] = useMutation<{ resendVerificationEmail: boolean }>(RESEND_VERIFICATION_MUTATION)
  const [verifyMsg, setVerifyMsg] = useState('')
  const [exporting, setExporting] = useState(false)
  const [deleteAccount, { loading: deleting }] = useMutation<{ deleteMyAccount: boolean }>(DELETE_ACCOUNT_MUTATION)
  const [deletePassword, setDeletePassword] = useState('')
  const [dataMsg, setDataMsg] = useState('')

  useEffect(() => {
    let active = true
    ;(async () => {
      const token = await getValidToken(role)
      if (!token) return
      try {
        const res = await client.query<{ me: { email: string; emailVerified: boolean } | null }>({
          query: ACCOUNT_QUERY,
          context: { headers: { authorization: `Bearer ${token}` } },
          fetchPolicy: 'network-only',
        })
        if (active) setMe(res.data?.me ?? null)
      } catch {
        // The rest of the screen still works without the email status.
      }
    })()
    return () => {
      active = false
    }
  }, [client, role])

  const sendNewLink = async () => {
    setVerifyMsg('')
    try {
      await resend({ context: await authContext() })
      setVerifyMsg('We sent you a new link. Check your inbox.')
    } catch (err) {
      setVerifyMsg(errorMessage(err))
    }
  }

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

  const shareMyData = async () => {
    setDataMsg('')
    setExporting(true)
    try {
      const res = await client.query<{ exportMyData: string }>({
        query: EXPORT_DATA_QUERY,
        context: await authContext(),
        fetchPolicy: 'network-only',
      })
      if (!res.data) throw new Error('Could not get your data, please try again.')
      await Share.share({ title: 'My Cartly data', message: res.data.exportMyData })
    } catch (err) {
      setDataMsg(errorMessage(err))
    } finally {
      setExporting(false)
    }
  }

  const removeAccount = async () => {
    setDataMsg('')
    try {
      await deleteAccount({ variables: { password: deletePassword }, context: await authContext() })
      await clearSession(role)
      Alert.alert('Account deleted', 'Your account has been deleted.')
      router.replace(LOGIN_SCREEN[role] as any)
    } catch (err) {
      setDataMsg(errorMessage(err))
    }
  }

  const confirmDeleteAccount = () => {
    if (deletePassword === '') {
      setDataMsg('Enter your password to delete your account.')
      return
    }
    Alert.alert(
      'Delete your account?',
      role === 'owner'
        ? 'Your store closes, its unshipped orders are cancelled, and this cannot be undone.'
        : 'Your personal details are removed and this cannot be undone.',
      [
        { text: 'Cancel', style: 'cancel' },
        { text: 'Delete account', style: 'destructive', onPress: removeAccount },
      ],
    )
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
        {me && (
          <View style={styles.card}>
            <Text style={styles.cardTitle}>Email address</Text>
            <Text style={styles.cardText}>{me.email}</Text>
            {me.emailVerified ? (
              <Text style={styles.cardText}>Confirmed ✓</Text>
            ) : (
              <>
                <Text style={styles.cardText} accessibilityRole="alert">
                  Not confirmed yet. Open the link we emailed you to open a store or place orders.
                </Text>
                <TouchableOpacity style={styles.secondaryButton} onPress={sendNewLink} disabled={resending} accessibilityRole="button">
                  <Text style={styles.secondaryButtonText}>{resending ? 'Sending…' : 'Send a new link'}</Text>
                </TouchableOpacity>
                {verifyMsg ? <Text style={styles.cardText}>{verifyMsg}</Text> : null}
              </>
            )}
          </View>
        )}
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

        {role !== 'admin' && (
          <View style={styles.card}>
            <Text style={styles.cardTitle}>Your data</Text>
            <Text style={styles.muted}>Get a copy of everything Cartly keeps about your account, or delete the account.</Text>
            <TouchableOpacity style={styles.secondaryButton} onPress={shareMyData} disabled={exporting} accessibilityRole="button">
              {exporting ? <ActivityIndicator color="#FF6600" /> : <Text style={styles.secondaryButtonText}>Share my data</Text>}
            </TouchableOpacity>
            <TextInput
              style={[styles.input, { marginTop: 16 }]}
              placeholder="Your password"
              accessibilityLabel="Your password"
              placeholderTextColor="#9a9a9a"
              value={deletePassword}
              onChangeText={setDeletePassword}
              secureTextEntry
              autoCapitalize="none"
            />
            <TouchableOpacity style={styles.dangerButton} onPress={confirmDeleteAccount} disabled={deleting} accessibilityRole="button">
              {deleting ? <ActivityIndicator color="#fff" /> : <Text style={styles.primaryButtonText}>Delete my account</Text>}
            </TouchableOpacity>
            {dataMsg ? (
              <Text style={[styles.errorText, { marginTop: 10 }]} accessibilityRole="alert">
                {dataMsg}
              </Text>
            ) : null}
          </View>
        )}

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
  cardText: { color: '#333333', fontSize: 14, marginBottom: 8 },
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
  dangerButton: { backgroundColor: '#DC2626', borderRadius: 8, padding: 14, alignItems: 'center' },
})
