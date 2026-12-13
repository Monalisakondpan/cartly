import { useState } from 'react'
import { View, Text, TextInput, TouchableOpacity, StyleSheet, ActivityIndicator, ScrollView } from 'react-native'
import { useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { errorMessage } from '../errors'
import { SLUG_HINT, nameError, slugError, slugify } from '../validation'

const CREATE_STORE_MUTATION = gql`
  mutation CreateStore($name: String!, $slug: String!, $description: String) {
    createStore(input: { name: $name, slug: $slug, description: $description }) {
      id
    }
  }
`

/** Shown to a seller who has no store yet (before, the app was a dead end). */
export function CreateStoreForm({ token, onCreated }: { token: string | null; onCreated: () => void }) {
  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')
  const [description, setDescription] = useState('')
  const [errorMsg, setErrorMsg] = useState('')
  const [createStore, { loading }] = useMutation(CREATE_STORE_MUTATION, {
    context: { headers: { authorization: `Bearer ${token}` } },
  })

  const handleCreate = async () => {
    setErrorMsg('')
    const problem =
      nameError(name, 'Store name') ?? slugError(slug) ?? (description.length > 1000 ? 'Description must be 1000 characters or fewer' : null)
    if (problem) {
      setErrorMsg(problem)
      return
    }
    try {
      await createStore({ variables: { name: name.trim(), slug, description: description.trim() || null } })
      onCreated()
    } catch (err) {
      setErrorMsg(errorMessage(err))
    }
  }

  return (
    <ScrollView contentContainerStyle={styles.container} keyboardShouldPersistTaps="handled">
      <Text style={styles.title} accessibilityRole="header">Create your store</Text>
      <Text style={styles.label} nativeID="store-name">Store name</Text>
      <TextInput
        style={styles.input}
        value={name}
        onChangeText={(text) => {
          setName(text)
          if (!slug || slug === slugify(name)) setSlug(slugify(text))
        }}
        maxLength={255}
        accessibilityLabel="Store name"
        accessibilityLabelledBy="store-name"
      />
      <Text style={styles.label} nativeID="store-slug">Web address (slug)</Text>
      <TextInput
        style={styles.input}
        value={slug}
        onChangeText={(text) => setSlug(text.toLowerCase())}
        autoCapitalize="none"
        autoCorrect={false}
        maxLength={100}
        accessibilityLabel="Web address (slug)"
        accessibilityLabelledBy="store-slug"
      />
      <Text style={styles.hint}>{SLUG_HINT}</Text>
      <Text style={styles.label} nativeID="store-description">Description (optional)</Text>
      <TextInput
        style={[styles.input, styles.multiline]}
        value={description}
        onChangeText={setDescription}
        multiline
        maxLength={1000}
        accessibilityLabel="Description"
        accessibilityLabelledBy="store-description"
      />
      <TouchableOpacity style={styles.button} onPress={handleCreate} disabled={loading} accessibilityRole="button">
        {loading ? <ActivityIndicator color="#fff" /> : <Text style={styles.buttonText}>Create Store</Text>}
      </TouchableOpacity>
      {!!errorMsg && (
        <Text style={styles.errorText} accessibilityRole="alert">
          {errorMsg}
        </Text>
      )}
    </ScrollView>
  )
}

const styles = StyleSheet.create({
  container: { padding: 24, flexGrow: 1, justifyContent: 'center', backgroundColor: '#FFFFFF' },
  title: { fontSize: 22, fontWeight: '700', color: '#111111', marginBottom: 16 },
  label: { color: '#4A4A4A', fontWeight: '600', marginBottom: 6 },
  input: { backgroundColor: '#F9F9F9', borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 8, padding: 12, color: '#111111', marginBottom: 12 },
  multiline: { minHeight: 80, textAlignVertical: 'top' },
  hint: { color: '#6B6B6B', fontSize: 12, marginTop: -6, marginBottom: 12 },
  button: { backgroundColor: '#FF6600', borderRadius: 8, padding: 14, alignItems: 'center', marginTop: 8 },
  buttonText: { color: '#FFFFFF', fontWeight: '700', fontSize: 16 },
  errorText: { color: '#DC2626', marginTop: 12, textAlign: 'center' },
})
