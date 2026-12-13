import { useEffect, useState } from 'react'
import {
  View,
  Text,
  TextInput,
  StyleSheet,
  TouchableOpacity,
  ScrollView,
  Alert,
  ActivityIndicator,
  KeyboardAvoidingView,
  Platform,
} from 'react-native'
import { useRouter } from 'expo-router'
import { useMutation, useQuery } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { tokenStore } from '../tokenStore'
import { errorMessage } from '../errors'
import { ErrorNotice } from '../components/error-notice'
import { SLUG_HINT, nameError, slugError } from '../validation'

const MY_STORE_QUERY = gql`
  query MyStore {
    myStore {
      id
      name
      slug
      description
    }
  }
`

const UPDATE_STORE_MUTATION = gql`
  mutation UpdateStore($name: String, $slug: String, $description: String) {
    updateStore(input: { name: $name, slug: $slug, description: $description }) {
      id
      name
      slug
      description
    }
  }
`

const DELETE_STORE_MUTATION = gql`
  mutation DeleteStore {
    deleteStore
  }
`

type Store = { id: string; name: string; slug: string; description: string | null }

/** The seller edits their store's name, URL and description, or closes it. */
export default function StoreSettingsScreen() {
  const router = useRouter()
  const [token, setToken] = useState<string | null>(null)
  useEffect(() => {
    tokenStore.get('token').then(setToken)
  }, [])
  const auth = { headers: { authorization: `Bearer ${token}` } }

  const { data, loading, error, refetch } = useQuery<{ myStore: Store | null }>(MY_STORE_QUERY, {
    skip: !token,
    context: auth,
    fetchPolicy: 'network-only',
  })
  const [updateStore, { loading: saving }] = useMutation(UPDATE_STORE_MUTATION, { context: auth })
  const [deleteStore, { loading: closing }] = useMutation(DELETE_STORE_MUTATION, { context: auth })

  // The form starts from the store as loaded; edits are kept per store id.
  const store = data?.myStore
  const [edits, setEdits] = useState<{ id: string; name: string; slug: string; description: string } | null>(null)
  const form =
    edits && store && edits.id === store.id
      ? edits
      : store
        ? { id: store.id, name: store.name, slug: store.slug, description: store.description ?? '' }
        : null
  const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null)

  if (!token || (loading && !data)) {
    return (
      <View style={styles.centered}>
        <ActivityIndicator size="large" color="#FF6600" />
      </View>
    )
  }
  if (error) return <ErrorNotice error={error} onRetry={() => refetch()} />
  if (!store || !form) {
    return (
      <View style={styles.centered}>
        <Text style={styles.muted}>You don&apos;t have a store yet.</Text>
      </View>
    )
  }

  const set = (field: 'name' | 'slug' | 'description', value: string) => setEdits({ ...form, [field]: value })

  const save = async () => {
    const problem = nameError(form.name, 'Store name') ?? slugError(form.slug)
    if (problem) {
      setMessage({ text: problem, ok: false })
      return
    }
    setMessage(null)
    try {
      await updateStore({ variables: { name: form.name.trim(), slug: form.slug, description: form.description.trim() } })
      setEdits(null)
      await refetch()
      setMessage({ text: 'Store saved.', ok: true })
    } catch (err) {
      setMessage({ text: errorMessage(err, 'Could not save the store.'), ok: false })
    }
  }

  const confirmClose = () => {
    Alert.alert(
      'Close your store?',
      "It and its products disappear from Cartly and can't be reopened. Orders that haven't shipped are cancelled; all orders stay in your customers' history. You keep your account and can open a new store.",
      [
        { text: 'Keep store', style: 'cancel' },
        {
          text: 'Close store',
          style: 'destructive',
          onPress: async () => {
            try {
              // The dashboard below this screen shows the store; refetch it so
              // it offers to open a new store instead.
              await deleteStore({ refetchQueries: ['MyStore'], awaitRefetchQueries: true })
              router.back()
            } catch (err) {
              setMessage({ text: errorMessage(err, 'Could not close the store.'), ok: false })
            }
          },
        },
      ],
    )
  }

  return (
    <KeyboardAvoidingView style={styles.wrapper} behavior={Platform.OS === 'ios' ? 'padding' : undefined}>
      <ScrollView contentContainerStyle={styles.container} keyboardShouldPersistTaps="handled">
        <Text style={styles.title} accessibilityRole="header">
          Store settings
        </Text>

        <View style={styles.card}>
          <TextInput
            style={styles.input}
            placeholder="Store name"
            accessibilityLabel="Store name"
            placeholderTextColor="#9a9a9a"
            value={form.name}
            onChangeText={(t) => set('name', t)}
          />
          <TextInput
            style={styles.input}
            placeholder="Store URL (slug)"
            accessibilityLabel="Store URL (slug)"
            placeholderTextColor="#9a9a9a"
            value={form.slug}
            onChangeText={(t) => set('slug', t.toLowerCase())}
            autoCapitalize="none"
          />
          <Text style={styles.hint}>{SLUG_HINT}. Changing it changes your store&apos;s link.</Text>
          <TextInput
            style={[styles.input, styles.multiline]}
            placeholder="Description"
            accessibilityLabel="Description"
            placeholderTextColor="#9a9a9a"
            value={form.description}
            onChangeText={(t) => set('description', t)}
            multiline
          />
          <TouchableOpacity style={styles.primaryButton} onPress={save} disabled={saving} accessibilityRole="button">
            {saving ? <ActivityIndicator color="#fff" /> : <Text style={styles.primaryButtonText}>Save changes</Text>}
          </TouchableOpacity>
          {message ? (
            <Text style={message.ok ? styles.successText : styles.errorText} accessibilityRole={message.ok ? undefined : 'alert'}>
              {message.text}
            </Text>
          ) : null}
        </View>

        <View style={styles.card}>
          <Text style={styles.cardTitle}>Close store</Text>
          <Text style={styles.muted}>
            Closing removes your store and products from Cartly. Customers keep their orders.
          </Text>
          <TouchableOpacity style={styles.dangerButton} onPress={confirmClose} disabled={closing} accessibilityRole="button">
            {closing ? <ActivityIndicator color="#DC2626" /> : <Text style={styles.dangerButtonText}>Close store</Text>}
          </TouchableOpacity>
        </View>
      </ScrollView>
    </KeyboardAvoidingView>
  )
}

const styles = StyleSheet.create({
  wrapper: { flex: 1, backgroundColor: '#FFFFFF' },
  centered: { flex: 1, backgroundColor: '#FFFFFF', justifyContent: 'center', alignItems: 'center', padding: 20 },
  container: { padding: 20, gap: 16 },
  title: { fontSize: 22, fontWeight: '700', color: '#111111' },
  card: { backgroundColor: '#F9F9F9', borderRadius: 8, padding: 16, borderWidth: 1, borderColor: '#E5E5E5' },
  cardTitle: { fontSize: 16, fontWeight: '700', color: '#111111', marginBottom: 8 },
  input: { backgroundColor: '#FFFFFF', borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 8, padding: 12, color: '#111111', marginBottom: 10 },
  multiline: { minHeight: 80, textAlignVertical: 'top' },
  hint: { color: '#6B6B6B', fontSize: 12, marginTop: -6, marginBottom: 10 },
  muted: { color: '#4A4A4A', fontSize: 13, marginBottom: 12 },
  primaryButton: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center' },
  primaryButtonText: { color: '#FFFFFF', fontWeight: '700' },
  dangerButton: { borderWidth: 1, borderColor: '#DC2626', borderRadius: 8, padding: 14, alignItems: 'center' },
  dangerButtonText: { color: '#DC2626', fontWeight: '700' },
  errorText: { color: '#DC2626', textAlign: 'center', marginTop: 10 },
  successText: { color: '#15803D', textAlign: 'center', marginTop: 10 },
})
