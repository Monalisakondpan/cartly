import { View, Text, TouchableOpacity, StyleSheet } from 'react-native'
import { PAGE_SIZE } from '../paging'

type Props = { offset: number; hasNext: boolean; onChange: (offset: number) => void; size?: number }

/** Previous / Next buttons for a paged list. Hidden when everything fits on one page. */
export function Pager({ offset, hasNext, onChange, size = PAGE_SIZE }: Props) {
  if (offset === 0 && !hasNext) return null
  const page = Math.floor(offset / size) + 1
  return (
    <View style={styles.row}>
      <TouchableOpacity
        style={[styles.button, offset === 0 && styles.disabled]}
        disabled={offset === 0}
        onPress={() => onChange(Math.max(0, offset - size))}
        accessibilityRole="button"
        accessibilityLabel="Previous page"
        accessibilityState={{ disabled: offset === 0 }}
      >
        <Text style={styles.text}>‹ Previous</Text>
      </TouchableOpacity>
      <Text style={styles.page}>Page {page}</Text>
      <TouchableOpacity
        style={[styles.button, !hasNext && styles.disabled]}
        disabled={!hasNext}
        onPress={() => onChange(offset + size)}
        accessibilityRole="button"
        accessibilityLabel="Next page"
        accessibilityState={{ disabled: !hasNext }}
      >
        <Text style={styles.text}>Next ›</Text>
      </TouchableOpacity>
    </View>
  )
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', paddingVertical: 12 },
  button: { paddingVertical: 8, paddingHorizontal: 14, borderRadius: 8, backgroundColor: '#FF6600' },
  disabled: { backgroundColor: '#E5E5E5' },
  text: { color: '#FFFFFF', fontWeight: '600' },
  page: { color: '#4A4A4A', fontWeight: '600' },
})
