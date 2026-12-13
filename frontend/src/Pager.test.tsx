import { describe, it, expect, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import Pager from './Pager'
import { splitPage } from './pagination'

describe('splitPage', () => {
  it('shows one page and uses the extra row only to detect a next page', () => {
    expect(splitPage([1, 2, 3], 2)).toEqual({ items: [1, 2], hasNext: true })
    expect(splitPage([1, 2], 2)).toEqual({ items: [1, 2], hasNext: false })
    expect(splitPage(undefined, 2)).toEqual({ items: [], hasNext: false })
  })
})

describe('Pager', () => {
  it('is hidden when everything fits on one page', () => {
    const { container } = render(<Pager page={0} hasNext={false} onChange={() => {}} label="Pages" />)
    expect(container).toBeEmptyDOMElement()
  })

  it('moves between pages', async () => {
    const onChange = vi.fn()
    render(<Pager page={1} hasNext={false} onChange={onChange} label="Pages" />)
    expect(screen.getByText('Page 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Next' })).toBeDisabled()
    await userEvent.click(screen.getByRole('button', { name: 'Previous' }))
    expect(onChange).toHaveBeenCalledWith(0)
  })
})
