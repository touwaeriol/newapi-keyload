import { expect, type APIRequestContext, type Page } from '@playwright/test'

// Initial admin created by tools/e2eserver (or the instance behind E2E_BASE_URL).
export const ADMIN = {
  username: process.env.E2E_ADMIN_USERNAME ?? 'admin',
  password: process.env.E2E_ADMIN_PASSWORD ?? 'e2e-admin-password',
}

/** The fake remote new-api site started by playwright.config.ts (tools/fakesite). */
export const fakeSitePort = Number(process.env.E2E_FAKESITE_PORT ?? 3398)
export const fakeSiteKey = 'sk-e2e-fake-site-admin-key'

/** Unique per run, so the suite also works against a long-lived instance. */
export function uniqueName(prefix: string): string {
  return `${prefix}${Date.now().toString(36).slice(-6)}`
}

export async function signIn(page: Page, username: string, password: string) {
  await page.goto('/sign-in')
  await page.getByLabel('Username').fill(username)
  await page.getByRole('textbox', { name: 'Password' }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page).toHaveURL(/\/dashboard/)
}

export async function signOut(page: Page) {
  await page.getByRole('button', { name: 'Profile' }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await page.getByRole('alertdialog').getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/sign-in/)
}

/** Creates a user through the admin API (faster than the UI where the UI is not under test). */
export async function createUserViaApi(
  request: APIRequestContext,
  user: { username: string; password: string; role?: number }
) {
  const login = await request.post('/api/user/login', {
    data: { username: ADMIN.username, password: ADMIN.password },
  })
  const loginBody = await login.json()
  expect(loginBody.success, loginBody.message).toBe(true)
  const created = await request.post('/api/user/', {
    headers: { Authorization: `Bearer ${loginBody.data.access_token}` },
    data: { username: user.username, password: user.password, role: user.role ?? 1 },
  })
  const createdBody = await created.json()
  expect(createdBody.success, createdBody.message).toBe(true)
}
