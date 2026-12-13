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
