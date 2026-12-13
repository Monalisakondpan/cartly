import { useState, useEffect } from 'react'
import { View, Text, StyleSheet, FlatList, ActivityIndicator, TouchableOpacity, Alert } from 'react-native'
import { useQuery, useMutation } from '@apollo/client/react'
import { gql } from '@apollo/client'
import { useRouter } from 'expo-router'
import { tokenStore } from '../tokenStore'
import { errorMessage } from '../errors'
import { ErrorNotice } from '../components/error-notice'
import { describeProposal } from '../proposals'

const PROPOSALS_QUERY = gql`
  query AgentProposals {
    agentProposals(status: "PENDING") {
      id
      productName
      actionType
      reasoning
      proposedPayload
      status
    }
  }
`

const RUN_AUDIT_MUTATION = gql`
  mutation RunStoreAuditAgent {
    runStoreAuditAgent {
      id
    }
  }
`

const REVIEW_MUTATION = gql`
  mutation ReviewAgentProposal($proposalId: ID!, $approve: Boolean!) {
    reviewAgentProposal(proposalId: $proposalId, approve: $approve) {
      id
      status
    }
  }
`

type Proposal = {
  id: string
  productName: string | null
  actionType: string
  reasoning: string
  proposedPayload: string
  status: string
}

/**
 * The AI store audit, as on the website: the agent suggests fixes for the
 * catalog, and nothing changes until the seller approves a suggestion.
 */
export default function StoreAuditScreen() {
  const router = useRouter()
  const [token, setToken] = useState<string | null>(null)
  const [tokenLoaded, setTokenLoaded] = useState(false)
  const [busyId, setBusyId] = useState<string | null>(null)

  useEffect(() => {
    tokenStore.get('token').then((stored) => {
      setToken(stored)
      setTokenLoaded(true)
      if (!stored) router.replace('/login')
    })
  }, [router])

  const auth = { headers: { authorization: `Bearer ${token}` } }
  const { data, loading, error, refetch } = useQuery<{ agentProposals: Proposal[] }>(PROPOSALS_QUERY, {
    skip: !token,
    context: auth,
    fetchPolicy: 'network-only',
  })
  const [runAudit, { loading: running }] = useMutation(RUN_AUDIT_MUTATION, { context: auth })
  const [review] = useMutation(REVIEW_MUTATION, { context: auth })

  const handleRun = async () => {
    try {
      await runAudit()
      refetch()
    } catch (err) {
      Alert.alert('The audit could not run', errorMessage(err))
    }
  }

  const handleReview = async (p: Proposal, approve: boolean) => {
    setBusyId(p.id)
    try {
      await review({ variables: { proposalId: p.id, approve } })
      refetch()
    } catch (err) {
      Alert.alert(approve ? 'Could not apply the change' : 'Could not reject', errorMessage(err))
    } finally {
      setBusyId(null)
    }
  }

  if (!tokenLoaded || (loading && !data)) {
    return (
      <View style={styles.centered}>
        <ActivityIndicator size="large" color="#FF6600" />
      </View>
    )
  }
  if (error && !data) return <ErrorNotice error={error} onRetry={() => refetch()} />

  const proposals = data?.agentProposals ?? []

  return (
    <View style={styles.wrapper}>
      <View style={styles.header}>
        <Text style={styles.headerTitle} accessibilityRole="header">AI Store Audit</Text>
      </View>
      <FlatList
        data={proposals}
        keyExtractor={(p) => p.id}
        contentContainerStyle={styles.list}
        ListHeaderComponent={
          <>
            <Text style={styles.intro}>
              The assistant checks your products for low stock, missing descriptions and invalid prices. Nothing changes until
              you approve a suggestion.
            </Text>
            <TouchableOpacity style={styles.runButton} onPress={handleRun} disabled={running} accessibilityRole="button">
              {running ? <ActivityIndicator color="#fff" /> : <Text style={styles.buttonText}>Run Audit</Text>}
            </TouchableOpacity>
          </>
        }
        ListEmptyComponent={<Text style={styles.muted}>No suggestions waiting.</Text>}
        renderItem={({ item }) => (
          <View style={styles.card}>
            <Text style={styles.title}>{item.productName ?? 'Product'}</Text>
            <Text style={styles.action}>{describeProposal(item.actionType, item.proposedPayload)}</Text>
            <Text style={styles.muted}>{item.reasoning}</Text>
            <View style={styles.row}>
              <TouchableOpacity
                style={[styles.smallButton, styles.approve]}
                disabled={busyId === item.id}
                onPress={() => handleReview(item, true)}
                accessibilityRole="button"
                accessibilityLabel={`Approve: ${describeProposal(item.actionType, item.proposedPayload)}`}
              >
                <Text style={styles.buttonText}>Approve</Text>
              </TouchableOpacity>
              <TouchableOpacity
                style={[styles.smallButton, styles.reject]}
                disabled={busyId === item.id}
                onPress={() => handleReview(item, false)}
                accessibilityRole="button"
                accessibilityLabel={`Reject suggestion for ${item.productName ?? 'product'}`}
              >
                <Text style={styles.rejectText}>Reject</Text>
              </TouchableOpacity>
            </View>
          </View>
        )}
      />
    </View>
  )
}

const styles = StyleSheet.create({
  wrapper: { flex: 1, backgroundColor: '#FFFFFF' },
  header: { backgroundColor: '#111111', paddingTop: 50, paddingBottom: 16, paddingHorizontal: 20 },
  headerTitle: { fontSize: 22, fontWeight: '700', color: '#FFFFFF' },
  centered: { flex: 1, justifyContent: 'center', alignItems: 'center', backgroundColor: '#FFFFFF' },
  list: { padding: 20, paddingBottom: 40 },
  intro: { color: '#4A4A4A', marginBottom: 12 },
  runButton: { backgroundColor: '#FF6600', borderRadius: 8, padding: 12, alignItems: 'center', marginBottom: 16 },
  card: { borderWidth: 1, borderColor: '#E5E5E5', borderRadius: 10, padding: 14, marginBottom: 14 },
  title: { fontWeight: '700', color: '#111111', fontSize: 16 },
  action: { color: '#B34700', fontWeight: '600', marginVertical: 4 },
  muted: { color: '#6B6B6B', marginVertical: 4 },
  row: { flexDirection: 'row', gap: 10, marginTop: 10 },
  smallButton: { flex: 1, borderRadius: 8, padding: 10, alignItems: 'center' },
  approve: { backgroundColor: '#FF6600' },
  reject: { borderWidth: 1, borderColor: '#E5E5E5' },
  buttonText: { color: '#FFFFFF', fontWeight: '700' },
  rejectText: { color: '#4A4A4A', fontWeight: '700' },
})
