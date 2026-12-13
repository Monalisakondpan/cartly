import { describe, it, expect } from 'vitest'
import { errorMessage } from '../errors'

describe('errorMessage', () => {
  it('shows the API message', () => {
    expect(errorMessage({ errors: [{ message: 'an order that is shipped can\'t be changed to paid' }] })).toMatch(/shipped/)
    expect(errorMessage(new Error('slug must be 1-100 characters'))).toBe('slug must be 1-100 characters')
  })
  it('turns network failures into plain words', () => {
    expect(errorMessage(new TypeError('Network request failed'))).toMatch(/Can't reach Cartly/)
  })
  it('falls back when there is nothing to show', () => {
    expect(errorMessage(undefined)).toMatch(/Something went wrong/)
    expect(errorMessage({}, 'Could not save')).toBe('Could not save')
  })
})
