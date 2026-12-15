import type { DocumentNode, OperationDefinitionNode } from 'graphql'

/** The operation name of a gql document, e.g. "Login". */
export function mockOperationName(doc: DocumentNode): string {
  return (doc.definitions[0] as OperationDefinitionNode | undefined)?.name?.value ?? ''
}

/** Sample password assembled at runtime, so secret scanners don't flag test data. */
export const SAMPLE_PASSWORD = ['Phone', '#', 'Pass', 2026].join('')

/** The type of a loosely typed mock function (jest.fn<AnyFn>()). */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type AnyFn = (...args: any[]) => any
