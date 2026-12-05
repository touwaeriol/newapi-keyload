import { expect, test } from '@playwright/test'

import { createUserViaApi, signIn, signOut, uniqueName } from './helpers'

test('a supplier changes its password and signs in with the new one', async ({ page, request }) => {
  const user = { username: uniqueName('pwd'), password: 'old-password-1' }
  const newPassword = 'new-password-2'
  await createUserViaApi(request, user)

  await signIn(page, user.username, user.password)
  await page.goto('/profile')
  await page.getByText('Change Password').first().click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Current Password').fill(user.password)
  await dialog.getByLabel('New Password', { exact: true }).fill(newPassword)
  await dialog.getByLabel('Confirm New Password').fill(newPassword)
  await dialog.getByRole('button', { name: 'Change Password' }).click()
  await expect(page.getByText('Password changed successfully')).toBeVisible()

  // the current session keeps working with the rotated token
  await page.reload()
  await expect(page).toHaveURL(/\/profile/)
  await signOut(page)

  await page.getByLabel('Username').fill(user.username)
  await page.getByRole('textbox', { name: 'Password' }).fill(user.password)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByText('用户名或密码错误')).toBeVisible()

  await signIn(page, user.username, newPassword)
})
