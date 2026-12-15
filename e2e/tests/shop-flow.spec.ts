import { test, expect, type Page } from '@playwright/test'

// One full shop journey through the real website, API and database:
// a seller opens a store and adds a product, a customer buys it, the seller
// ships it and the customer sees the new status.

const run = Date.now().toString(36)
const seller = { email: `seller-${run}@e2e.test`, first: 'Asha', last: 'Rao' }
const customer = { email: `buyer-${run}@e2e.test`, first: 'Ravi', last: 'Kumar' }
const storeName = `Tea Corner ${run}`
const storeSlug = `tea-corner-${run}`
// Assembled at runtime so secret scanners don't mistake test data for real credentials.
const password = ['E2e', '#', 'Pass', 2026].join('')

async function registerSeller(page: Page) {
  await page.goto('/register')
  await page.getByLabel('First Name').fill(seller.first)
  await page.getByLabel('Last Name').fill(seller.last)
  await page.getByLabel('Email').fill(seller.email)
  await page.getByLabel('Country').selectOption('India')
  await page.getByLabel('Mobile Number').fill('9876543210')
  await page.getByLabel('Address').fill('1 Market Road')
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Create Account' }).click()
  await expect(page).toHaveURL(/\/dashboard$/)
}

async function registerCustomer(page: Page) {
  await page.goto('/register')
  await page.getByRole('button', { name: "I'm a Customer" }).click()
  await page.getByLabel('First Name').fill(customer.first)
  await page.getByLabel('Last Name').fill(customer.last)
  await page.getByLabel('Email').fill(customer.email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Create Account' }).click()
  await expect(page).toHaveURL(/\/explore$/)
}

test('a seller sells and ships a product to a customer', async ({ browser }) => {
  const sellerPage = await (await browser.newContext()).newPage()
  const customerPage = await (await browser.newContext()).newPage()
  // Confirmation dialogs (add to cart, ...) are accepted, as a user would.
  for (const p of [sellerPage, customerPage]) p.on('dialog', (d) => d.accept())

  await test.step('seller registers and opens a store', async () => {
    await registerSeller(sellerPage)
    await sellerPage.getByLabel('Name:').fill(storeName)
    await expect(sellerPage.getByLabel('Slug:')).toHaveValue(storeSlug)
    await sellerPage.getByRole('button', { name: 'Create Store' }).click()
    await expect(sellerPage.getByRole('heading', { name: 'Your Store' })).toBeVisible()
  })

  await test.step('seller adds a product', async () => {
    await sellerPage.locator('#productmanager-name-2').fill('Green Tea')
    await sellerPage.locator('#productmanager-description').fill('Loose leaf green tea, 100 g.')
    await sellerPage.locator('#productmanager-price').fill('12.50')
    await sellerPage.locator('#productmanager-stock-quantity').fill('5')
    await sellerPage.locator('#productmanager-weight-grams').fill('120')
    await sellerPage.getByRole('button', { name: 'Add Product' }).click()
    await expect(sellerPage.getByText('$12.50 · Stock: 5')).toBeVisible()
  })

  await test.step('the seller stays logged in after a reload', async () => {
    // The access token is short-lived; the httpOnly refresh cookie keeps the session.
    await sellerPage.reload()
    await expect(sellerPage.getByRole('heading', { name: 'Your Store' })).toBeVisible()
  })

  await test.step('customer finds the store and buys two', async () => {
    await registerCustomer(customerPage)
    await customerPage.getByRole('link', { name: new RegExp(storeName) }).click()
    await customerPage.getByRole('link', { name: /Green Tea/ }).first().click()
    await expect(customerPage.getByText('$12.50')).toBeVisible()
    await customerPage.getByLabel('Increase quantity').click()
    await customerPage.getByRole('button', { name: 'Buy Now' }).click()
    await expect(customerPage).toHaveURL(new RegExp(`/store/${storeSlug}/checkout$`))

    await customerPage.getByLabel('Recipient name').fill(`${customer.first} ${customer.last}`)
    await customerPage.getByLabel('Phone').fill('+91 98765 43210')
    await customerPage.getByLabel('Address line 1').fill('22 Lake View')
    await customerPage.getByLabel('City').fill('Pune')
    await customerPage.getByLabel('Postal code').fill('411001')
    await customerPage.getByLabel('Country').fill('India')
    await customerPage.getByRole('button', { name: 'Place Order' }).click()
    await expect(customerPage.getByText(/Order #\d+/)).toBeVisible()
    await expect(customerPage.getByText('Total: $25.00')).toBeVisible()
  })

  await test.step('stock went down by exactly two', async () => {
    await sellerPage.reload()
    await expect(sellerPage.getByText('$12.50 · Stock: 3')).toBeVisible()
  })

  await test.step('seller marks the order paid, then ships it', async () => {
    const status = sellerPage.getByLabel(/Status of order \d+/)
    await expect(status).toBeVisible()
    await expect(sellerPage.getByText('22 Lake View')).toBeVisible()
    await expect(status).toHaveValue('pending')
    await status.selectOption('paid')
    await expect(status).toHaveValue('paid')
    await status.selectOption('shipped')
    await expect(status).toHaveValue('shipped')
  })

  await test.step('customer sees the order as shipped', async () => {
    await customerPage.goto('/my-orders')
    await expect(customerPage.getByText('Shipped')).toBeVisible()
    await expect(customerPage.getByText('Green Tea × 2')).toBeVisible()
  })
})

test('a wrong password is refused with a clear message', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Email').fill(`nobody-${run}@e2e.test`)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Login' }).click()
  await expect(page.getByRole('alert')).toHaveText(/invalid email or password/i)
  await expect(page).toHaveURL(/\/login$/)
})

test('logged-out visitors are sent from the dashboard to login', async ({ page }) => {
  await page.goto('/dashboard')
  await expect(page).toHaveURL(/\/login$/)
})

test('an unknown address shows the not-found page', async ({ page }) => {
  await page.goto('/no/such/page')
  await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible()
})
