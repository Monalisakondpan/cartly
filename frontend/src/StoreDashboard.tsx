import { useState } from 'react'
import type { FormEvent } from 'react'
import { useQuery, useMutation } from '@apollo/client/react'
import { gql as gqlCore } from '@apollo/client'
import type { Store } from './apiTypes'
import { Link, useNavigate } from 'react-router-dom'
import ProductManager from './ProductManager'
import OrderList from './OrderList'
import AgentAuditPanel from './AgentAuditPanel'
import { SLUG_HINT, slugInputProps, slugify } from './utils/validation'

const MY_STORE_QUERY = gqlCore`
  query MyStore {
    myStore {
      id
      name
      slug
      description
    }
  }
`

const CREATE_STORE_MUTATION = gqlCore`
  mutation CreateStore($name: String!, $slug: String!, $description: String) {
    createStore(input: { name: $name, slug: $slug, description: $description }) {
      id
      name
      slug
      description
    }
  }
`

const UPDATE_STORE_MUTATION = gqlCore`
  mutation UpdateStore($name: String, $slug: String, $description: String) {
    updateStore(input: { name: $name, slug: $slug, description: $description }) {
      id
      name
      slug
      description
    }
  }
`

const DELETE_STORE_MUTATION = gqlCore`
  mutation DeleteStore {
    deleteStore
  }
`

function StoreDashboard() {
  const { data, loading, error, refetch } = useQuery<{ myStore: Store | null }>(MY_STORE_QUERY)
  const [createStore] = useMutation(CREATE_STORE_MUTATION)
  const [updateStore] = useMutation(UPDATE_STORE_MUTATION)
  const [deleteStore] = useMutation(DELETE_STORE_MUTATION)
  const navigate = useNavigate()

  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')
  const [description, setDescription] = useState('')
  const [formError, setFormError] = useState('')

  const store = data?.myStore

  // Fill the form whenever the saved store changes (adjusting state while
  // rendering rather than in an effect).
  const savedKey = store ? JSON.stringify([store.id, store.name, store.slug, store.description]) : ''
  const [formKey, setFormKey] = useState('')
  if (store && formKey !== savedKey) {
    setFormKey(savedKey)
    setName(store.name)
    setSlug(store.slug)
    setDescription(store.description || '')
  }

  if (loading) return <p>Loading store...</p>
  // Without this, a failed load looked like "no store yet" and offered to create one.
  if (error && !store) {
    return (
      <div className="card">
        <p role="alert" style={{ color: 'var(--color-error)' }}>
          Could not load your store: {error.message}
        </p>
        <button onClick={() => refetch()}>Try again</button>
      </div>
    )
  }
  if (error) return <p style={{ color: 'red' }}>Error: {error.message}</p>

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault()
    setFormError('')
    try {
      await createStore({ variables: { name, slug, description } })
      refetch()
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Could not create the store')
    }
  }

  const handleUpdate = async (e: FormEvent) => {
    e.preventDefault()
    setFormError('')
    try {
      await updateStore({ variables: { name, slug, description } })
      refetch()
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Could not save the store')
    }
  }

  const handleDeleteStore = async () => {
    const confirmed = window.confirm(
      'Close your store? It and its products disappear from Cartly and can\'t be reopened. Orders that haven\'t shipped are cancelled; all orders stay in your customers\' history. You keep your account and can open a new store.'
    )
    if (!confirmed) return
    setFormError('')
    try {
      await deleteStore()
      navigate('/')
    } catch (err) {
      setFormError(err instanceof Error ? err.message : 'Could not close the store')
    }
  }

  if (!store) {
    return (
      <div className="card">
        <form onSubmit={handleCreate}>
          <h2>Create Your Store</h2>
          <div style={{ marginBottom: '12px' }}>
            <label htmlFor="storedashboard-name">Name:</label>
            <br />
            <input
              id="storedashboard-name"
              value={name}
              onChange={(e) => {
                setName(e.target.value)
                if (!slug || slug === slugify(name)) setSlug(slugify(e.target.value))
              }}
              required
              maxLength={255}
              style={{ width: '100%' }}
            />
          </div>
          <div style={{ marginBottom: '12px' }}>
            <label htmlFor="storedashboard-slug">Slug:</label>
            <br />
            <input
              id="storedashboard-slug"
              value={slug}
              onChange={(e) => setSlug(e.target.value.toLowerCase())}
              required
              {...slugInputProps}
              style={{ width: '100%' }}
            />
            <small style={{ color: 'var(--color-muted)' }}>{SLUG_HINT}</small>
          </div>
          <div style={{ marginBottom: '16px' }}>
            <label htmlFor="storedashboard-description">Description:</label>
            <br />
            <input
              id="storedashboard-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              style={{ width: '100%' }}
            />
          </div>
          {formError && <p role="alert" style={{ color: 'var(--color-error)' }}>{formError}</p>}
          <button type="submit">Create Store</button>
        </form>
      </div>
    )
  }

  return (
    <div>
      <div className="card">
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
          <div>
            <h2>Your Store</h2>
            <p>
              <strong>Name:</strong> {store.name}
            </p>
            <p>
              <strong>Slug:</strong> {store.slug}
            </p>
            <p>
              <strong>Description:</strong> {store.description}
            </p>
          </div>
          <Link to={`/store/${store.slug}`}>
            <button className="secondary">View Your Store</button>
          </Link>
        </div>

        <form onSubmit={handleUpdate}>
          <h3>Edit Store</h3>
          <div style={{ marginBottom: '12px' }}>
            <label htmlFor="storedashboard-name-2">Name:</label>
            <br />
            <input
              id="storedashboard-name-2"
              value={name}
              onChange={(e) => setName(e.target.value)}
              style={{ width: '100%' }}
            />
          </div>
          <div style={{ marginBottom: '12px' }}>
            <label htmlFor="storedashboard-slug-2">Slug:</label>
            <br />
            <input
              id="storedashboard-slug-2"
              value={slug}
              onChange={(e) => setSlug(e.target.value.toLowerCase())}
              required
              {...slugInputProps}
              style={{ width: '100%' }}
            />
            <small style={{ color: 'var(--color-muted)' }}>{SLUG_HINT}</small>
          </div>
          <div style={{ marginBottom: '16px' }}>
            <label htmlFor="storedashboard-description-2">Description:</label>
            <br />
            <input
              id="storedashboard-description-2"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              style={{ width: '100%' }}
            />
          </div>
          {formError && <p role="alert" style={{ color: 'var(--color-error)' }}>{formError}</p>}
          <button type="submit">Save Changes</button>
        </form>

        <div style={{ marginTop: '20px', paddingTop: '16px', borderTop: '1px solid var(--color-border)' }}>
          <p style={{ fontSize: '13px', color: 'var(--color-muted)', marginBottom: '10px' }}>
            Danger Zone
          </p>
          <button
            onClick={handleDeleteStore}
            style={{ background: 'var(--color-error)' }}
          >
            Close Store
          </button>
        </div>
      </div>

      <AgentAuditPanel />
      <ProductManager storeId={store.id} />
      <OrderList />
    </div>
  )
}

export default StoreDashboard