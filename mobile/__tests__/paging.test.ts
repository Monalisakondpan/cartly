import { describe, expect, it } from 'vitest'
import { pageOf } from '../paging'

describe('pageOf', () => {
  it('hides the extra row and reports a next page', () => {
    const { items, hasNext } = pageOf([1, 2, 3, 4], 3)
    expect(items).toEqual([1, 2, 3])
    expect(hasNext).toBe(true)
  })

  it('reports no next page when the page is not full', () => {
    expect(pageOf([1, 2, 3], 3)).toEqual({ items: [1, 2, 3], hasNext: false })
    expect(pageOf(undefined, 3)).toEqual({ items: [], hasNext: false })
  })
})
