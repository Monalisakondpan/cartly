import type { DocumentNode, OperationDefinitionNode } from 'graphql'

/**
 * Tests mock Apollo hooks with only the fields a component reads. This marks
 * such a partial fake as the full type the mocked hook returns; the type to
 * return is taken from where the fake is passed.
 */
export function fake<T>(value: unknown): T {
  return value as T
}

/** The operation name of a gql document, e.g. "CreateOrder". */
export function operationName(doc: DocumentNode): string | undefined {
  const def = doc.definitions[0] as OperationDefinitionNode | undefined
  return def?.name?.value
}

/** Options a mocked useQuery was called with. */
export type QueryOptions = {
  variables?: Record<string, unknown>
  context?: { headers?: Record<string, string> }
}
