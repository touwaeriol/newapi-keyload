import { expect, test } from '@playwright/test'

import { ADMIN, signIn, uniqueName } from './helpers'

test.beforeEach(async ({ page }) => {
  await signIn(page, ADMIN.username, ADMIN.password)
})

test('the four settings sections open', async ({ page }) => {
  const sections: Array<[string, string]> = [
    ['/system-settings/site', 'System Information'],
    ['/system-settings/auth', 'Basic Authentication'],
    ['/system-settings/security', 'Login Failure Limit'],
    ['/system-settings/operations', 'System Behavior'],
  ]
  for (const [path, heading] of sections) {
    await page.goto(path)
    await expect(page).toHaveURL(new RegExp(path))
    await expect(page.getByRole('main').getByText(heading).first()).toBeVisible()
  }
  // password login is the only sign-in method: shown on and locked
  await page.goto('/system-settings/auth')
  await expect(page.getByRole('switch', { name: 'Password Login' })).toBeDisabled()
})

test('saving the system notice persists', async ({ page }) => {
  const notice = uniqueName('E2E notice ')
  await page.goto('/system-settings/site/notice')
  await page.getByLabel('Announcement content').fill(notice)
  await page.getByRole('button', { name: 'Save notice' }).click()
  await expect(page.getByText(/saved|updated/i).first()).toBeVisible()

  await page.reload()
  await expect(page.getByLabel('Announcement content')).toHaveValue(notice)
  const res = await page.request.get('/api/notice')
  expect((await res.json()).data).toBe(notice)
})

test('saving the login failure limit persists', async ({ page }) => {
  await page.goto('/system-settings/security')
  const count = page.getByLabel('Failed attempts before lock')
  await count.fill('7')
  await page.getByRole('button', { name: 'Save Changes' }).click()
  await expect(page.getByText(/saved|updated/i).first()).toBeVisible()
  await page.reload()
  await expect(page.getByLabel('Failed attempts before lock')).toHaveValue('7')
})
