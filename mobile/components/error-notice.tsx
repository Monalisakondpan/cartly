import { View, Text, TouchableOpacity, StyleSheet } from 'react-native'
import { errorMessage } from '../errors'

/** Full-screen error with an optional Retry button. */
export function ErrorNotice({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <View style={styles.centered} accessibilityRole="alert">
      <Text style={styles.text}>{errorMessage(error)}</Text>
      {onRetry && (
        <TouchableOpacity style={styles.button} onPress={onRetry} accessibilityRole="button">
          <Text style={styles.buttonText}>Try again</Text>
        </TouchableOpacity>
      )}
    </View>
  )
}

const styles = StyleSheet.create({
  centered: { flex: 1, justifyContent: 'center', alignItems: 'center', padding: 24, backgroundColor: '#FFFFFF' },
  text: { color: '#DC2626', textAlign: 'center', marginBottom: 16, fontSize: 15 },
  button: { backgroundColor: '#FF6600', borderRadius: 8, paddingVertical: 10, paddingHorizontal: 20 },
  buttonText: { color: '#FFFFFF', fontWeight: '700' },
})
