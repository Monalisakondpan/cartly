import { describe, it, expect } from 'vitest'
import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import NotFound from './NotFound'

describe('NotFound', () => {
  it('says the page is missing, shows the address and offers a way back', () => {
    render(
      <MemoryRouter initialEntries={['/store/old-shop/<b>x</b>']}>
        <Routes>
          <Route path="*" element={<NotFound />} />
        </Routes>
      </MemoryRouter>,
    )
    expect(screen.getByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    // The address is shown as text, never as HTML.
    expect(screen.getByText(/^\/store\/old-shop\//).tagName).toBe('CODE')
    expect(document.querySelector('main b')).toBeNull()
    expect(screen.getByRole('link', { name: 'Go to the home page' })).toHaveAttribute('href', '/')
    expect(screen.getByRole('link', { name: 'Explore stores' })).toHaveAttribute('href', '/explore')
  })
})
