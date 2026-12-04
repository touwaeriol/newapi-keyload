import { expect, test } from '@playwright/test'

import { ADMIN, signIn, signOut } from './helpers'

test('self sign-up is closed: /sign-up goes back to sign-in', async ({ page }) => {
  await page.goto('/sign-up')
  await expect(page).toHaveURL(/\/sign-in/)
  await expect(page.getByRole('link', { name: /sign up/i })).toHaveCount(0)
})

test('wrong password is refused', async ({ page }) => {
  await page.goto('/sign-in')
  await page.getByLabel('Username').fill(ADMIN.username)
  await page.getByRole('textbox', { name: 'Password' }).fill('definitely-wrong-password')
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('用户名或密码错误')).toBeVisible()
  await expect(page).toHaveURL(/\/sign-in/)
})

test('admin signs in, survives a reload, and signs out', async ({ page }) => {
  await signIn(page, ADMIN.username, ADMIN.password)
  // the access token lives in memory: a reload must restore the session from the refresh cookie
  await page.reload()
  await expect(page).toHaveURL(/\/dashboard/)
  await expect(page.getByRole('link', { name: 'User management' })).toBeVisible()

  await signOut(page)
  await page.goto('/dashboard/overview')
  await expect(page).toHaveURL(/\/sign-in/)
})
