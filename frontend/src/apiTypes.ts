import type { ShippingAddress } from './shipping'
// Shapes of the GraphQL query results the pages read. Typing useQuery with
// these lets `tsc -b` (and so `npm run build`) check how the data is used.

export type Store = {
  id: string
  name: string
  slug: string
  description?: string | null
}

export type Product = {
  id: string
  storeId?: string
  categoryId?: string | null
  name: string
  slug: string
  description?: string | null
  price: number
  stockQuantity: number
  imageUrl?: string | null
  weightGrams?: number | null
  suggestedPackage?: string | null
}

export type Category = { id: string; name: string; slug: string }

export type OrderItem = { productId: string; productName?: string | null; quantity: number; priceAtPurchase: number }

export type Order = {
  id: string
  status: string
  total: number
  items: OrderItem[]
  shipping?: ShippingAddress | null
  customerEmail?: string | null
}

export type Me = { email: string; role: string; name?: string | null }

export type PlatformStats = {
  totalStores: number
  totalOwners: number
  totalCustomers: number
  totalOrders: number
}

export type AdminStoreRow = {
  id: string
  name: string
  slug: string
  ownerEmail: string
  ownerName: string
  productCount: number
  orderCount: number
}

export type AdminOwnerRow = {
  id: string
  email: string
  firstName: string
  lastName: string
  country?: string | null
  suspended: boolean
}
export type AdminCustomerRow = { id: string; email: string; fullName: string; suspended: boolean }
export type AdminOrderRow = { id: string; storeName: string; customerEmail: string; status: string; total: number }

export type AuthResult = { token: string }
