/** Rows per page in long lists (admin lists, store list, seller orders). */
export const PAGE_SIZE = 20

/**
 * Lists ask the API for one row more than a page. The extra row is not
 * shown; it only tells us there is a next page.
 */
export function splitPage<T>(rows: T[] | undefined, size = PAGE_SIZE): { items: T[]; hasNext: boolean } {
  const all = rows ?? []
  return { items: all.slice(0, size), hasNext: all.length > size }
}

type PagerProps = {
  page: number
  hasNext: boolean
  onChange: (page: number) => void
  label: string
}

/** Previous / Next buttons for a paged list. Hidden when there is one page. */
function Pager({ page, hasNext, onChange, label }: PagerProps) {
  if (page === 0 && !hasNext) return null
  return (
    <nav aria-label={label} style={{ display: 'flex', gap: '10px', alignItems: 'center', marginTop: '12px' }}>
      <button type="button" className="secondary" disabled={page === 0} onClick={() => onChange(page - 1)}>
        Previous
      </button>
      <span>Page {page + 1}</span>
      <button type="button" className="secondary" disabled={!hasNext} onClick={() => onChange(page + 1)}>
        Next
      </button>
    </nav>
  )
}

export default Pager
