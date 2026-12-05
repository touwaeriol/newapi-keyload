import { expect, test } from '@playwright/test'

import { ADMIN, signIn, signOut, uniqueName } from './helpers'

test('admin creates a supplier, who can sign in but not reach admin pages', async ({ page }) => {
  const supplier = { username: uniqueName('sup'), password: 'supplier-pass-1' }

  await signIn(page, ADMIN.username, ADMIN.password)
  await page.goto('/users')
  await page.getByRole('button', { name: 'Add User' }).click()
  const drawer = page.getByRole('dialog')
  await drawer.getByPlaceholder('Enter username').fill(supplier.username)
  await drawer.getByPlaceholder('Enter display name').fill('E2E Supplier')
  await drawer.getByRole('textbox', { name: 'Password' }).fill(supplier.password)
  await drawer.getByRole('button', { name: /create|save/i }).click()
  await expect(drawer).toBeHidden()
  await expect(page.getByRole('cell', { name: supplier.username })).toBeVisible()
  await signOut(page)

  await signIn(page, supplier.username, supplier.password)
  await expect(page.getByRole('link', { name: 'User management' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Site management' })).toHaveCount(0)
  for (const path of ['/users', '/sites', '/system-settings/site']) {
    await page.goto(path)
    await expect(page).toHaveURL(/\/403/)
    await expect(page.getByText('Access Forbidden')).toBeVisible()
  }

  // the API refuses too, not only the routes
  const status = await page.evaluate(async () => {
    const refresh = await fetch('/api/user/auth/refresh', { method: 'POST' })
    const token = (await refresh.json()).data.access_token as string
    const res = await fetch('/api/user/', { headers: { Authorization: `Bearer ${token}` } })
    return res.status
  })
  expect(status).toBe(403)
})
