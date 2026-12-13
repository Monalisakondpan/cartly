import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'

vi.mock('@apollo/client/react', () => ({ useQuery: vi.fn() }))
import { useQuery } from '@apollo/client/react'
import Storefront from './Storefront'
import { fake, operationName } from './test/fakes'
import type { DocumentNode } from 'graphql'

const productCalls: Record<string, unknown>[] = []

function renderStore() {
  return render(
    <MemoryRouter initialEntries={['/store/demo']}>
      <Routes>
        <Route path="/store/:slug" element={<Storefront />} />
      </Routes>
    </MemoryRouter>,
  )
}

describe('Storefront search and filter', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    productCalls.length = 0
    vi.mocked(useQuery).mockImplementation(fake((doc: DocumentNode, options: { variables: Record<string, unknown> }) => {
      switch (operationName(doc)) {
        case 'StoreBySlug':
          return { data: { storeBySlug: { id: '1', name: 'Demo', slug: 'demo', description: null } }, loading: false }
        case 'StoreCategories':
          return { data: { categories: [{ id: '7', name: 'Mugs' }] }, loading: false }
        case 'Products':
          productCalls.push(options.variables)
          return { data: { products: [] }, loading: false }
        default:
          return { loading: false }
      }
    }))
  })

  it('searches only when submitted, filters by category, and can clear both', async () => {
    renderStore()
    expect(productCalls.at(-1)).toMatchObject({ storeId: '1', search: null, categoryId: null })

    await userEvent.type(screen.getByLabelText('Search products'), '  mug ')
    expect(productCalls.at(-1)).toMatchObject({ search: null }) // typing alone sends nothing
    await userEvent.click(screen.getByRole('button', { name: 'Search' }))
    expect(productCalls.at(-1)).toMatchObject({ search: 'mug' })

    await userEvent.selectOptions(screen.getByLabelText('Category'), '7')
    expect(productCalls.at(-1)).toMatchObject({ search: 'mug', categoryId: '7' })
    expect(screen.getByText('No products match your search.')).toBeInTheDocument()

    await userEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(productCalls.at(-1)).toMatchObject({ search: null, categoryId: null })
    expect(screen.getByText('No products yet.')).toBeInTheDocument()
  })
})
