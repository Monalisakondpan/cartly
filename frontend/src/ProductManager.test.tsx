import { describe, it, expect, beforeEach, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

vi.mock('@apollo/client/react', () => ({
  useQuery: vi.fn(),
  useMutation: vi.fn(),
}))

import { useQuery, useMutation } from '@apollo/client/react'
import ProductManager from './ProductManager'
import { priceError, stockError } from './cartUtils'
import { fake, operationName } from './test/fakes'
import type { DocumentNode } from 'graphql'

const createProduct = vi.fn()
const updateCategory = vi.fn()
const deleteCategory = vi.fn()

async function fillForm(price: string, stock = '5') {
  // The product form (not the search box above it): name, then slug.
  const form = screen.getByRole('button', { name: 'Add Product' }).closest('form') as HTMLFormElement
  const [name, slug] = within(form).getAllByRole('textbox')
  await userEvent.type(name, 'Mug')
  await userEvent.type(slug, 'mug')
  await userEvent.clear(screen.getByLabelText('Price'))
  await userEvent.type(screen.getByLabelText('Price'), price)
  await userEvent.type(screen.getByLabelText('Stock quantity'), stock)
}

describe('product form validation', () => {
  it('matches the server rules for prices', () => {
    expect(priceError('19.99')).toBeNull()
    expect(priceError('5')).toBeNull()
    expect(priceError('19.999')).toMatch(/2 decimals/)
    expect(priceError('0')).toMatch(/greater than 0/)
    expect(priceError('-3')).not.toBeNull()
    expect(priceError('abc')).not.toBeNull()
  })
  it('matches the server rules for stock', () => {
    expect(stockError('0')).toBeNull()
    expect(stockError('-1')).not.toBeNull()
    expect(stockError('2.5')).not.toBeNull()
    expect(stockError('1000001')).not.toBeNull()
  })
})

describe('ProductManager', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(useQuery).mockReturnValue(fake({ data: { products: [], categories: [] }, loading: false, refetch: vi.fn() }))
    vi.mocked(useMutation).mockImplementation(fake((doc: DocumentNode) => {
      const name = operationName(doc)
      const fn = { CreateProduct: createProduct, UpdateCategory: updateCategory, DeleteCategory: deleteCategory }[name ?? '']
      return [fn ?? vi.fn(), { loading: false }]
    }))
  })

  it('rejects an image over 5 MB before uploading it', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch')
    const { container } = render(<ProductManager storeId="1" />)
    const big = new File([new Uint8Array(5 * 1024 * 1024 + 1)], 'big.png', { type: 'image/png' })
    await userEvent.upload(container.querySelector('input[type="file"]') as HTMLInputElement, big)
    expect(screen.getByText('Image must be 5 MB or smaller.')).toBeInTheDocument()
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('blocks an invalid price without calling the server', async () => {
    render(<ProductManager storeId="1" />)
    await fillForm('19.999')
    await userEvent.click(screen.getByRole('button', { name: 'Add Product' }))
    // The browser's own step="0.01" check stops it first; priceError (tested
    // above) is the second line of defence for browsers that skip it.
    expect(screen.getByLabelText('Price')).toBeInvalid()
    expect(createProduct).not.toHaveBeenCalled()
  })

  it('shows the server error instead of failing silently', async () => {
    createProduct.mockRejectedValue(new Error('a product with this slug already exists in your store'))
    render(<ProductManager storeId="1" />)
    await fillForm('19.99')
    await userEvent.click(screen.getByRole('button', { name: 'Add Product' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('a product with this slug already exists in your store')
  })

  it('sends a valid product', async () => {
    createProduct.mockResolvedValue({ data: { createProduct: { id: '9' } } })
    render(<ProductManager storeId="1" />)
    await fillForm('19.99', '7')
    await userEvent.click(screen.getByRole('button', { name: 'Add Product' }))
    expect(createProduct).toHaveBeenCalledTimes(1)
    const vars = createProduct.mock.calls[0][0].variables
    expect(vars.price).toBe(19.99)
    expect(vars.stockQuantity).toBe(7)
  })

  it('renames and deletes a category after asking', async () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { products: [], categories: [{ id: '7', name: 'Mugs', slug: 'mugs' }] },
      loading: false,
      refetch: vi.fn(),
    }))
    vi.spyOn(window, 'prompt').mockReturnValue('  Coffee Mugs ')
    const confirm = vi.spyOn(window, 'confirm').mockReturnValue(false)
    updateCategory.mockResolvedValue({})
    deleteCategory.mockResolvedValue({})
    render(<ProductManager storeId="1" />)

    await userEvent.click(screen.getByRole('button', { name: 'Rename category Mugs' }))
    expect(updateCategory).toHaveBeenCalledWith({ variables: { id: '7', name: 'Coffee Mugs' } })

    await userEvent.click(screen.getByRole('button', { name: 'Delete category Mugs' }))
    expect(confirm.mock.calls[0][0]).toMatch(/products stay/)
    expect(deleteCategory).not.toHaveBeenCalled()
    confirm.mockReturnValue(true)
    await userEvent.click(screen.getByRole('button', { name: 'Delete category Mugs' }))
    expect(deleteCategory).toHaveBeenCalledWith({ variables: { id: '7' } })
  })

  it('shows why a category change was refused', async () => {
    vi.mocked(useQuery).mockReturnValue(fake({
      data: { products: [], categories: [{ id: '7', name: 'Mugs', slug: 'mugs' }] },
      loading: false,
      refetch: vi.fn(),
    }))
    vi.spyOn(window, 'prompt').mockReturnValue('Plates')
    updateCategory.mockRejectedValue(new Error('a category with this slug already exists in your store'))
    render(<ProductManager storeId="1" />)
    await userEvent.click(screen.getByRole('button', { name: 'Rename category Mugs' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('already exists')
  })
})
