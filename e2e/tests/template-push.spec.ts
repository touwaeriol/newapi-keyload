import { expect, test, type APIRequestContext, type Locator } from '@playwright/test'

import { ADMIN, createUserViaApi, fakeSiteKey, fakeSitePort, signIn, signOut, uniqueName } from './helpers'

const fakeSiteURL = `http://127.0.0.1:${fakeSitePort}`

async function adminToken(request: APIRequestContext): Promise<string> {
  const res = await request.post('/api/user/login', { data: { username: ADMIN.username, password: ADMIN.password } })
  const body = await res.json()
  expect(body.success, body.message).toBe(true)
  return body.data.access_token
}

interface RemoteChannel {
  id: number
  name: string
  models: string
  group: string
}

async function remoteChannels(request: APIRequestContext): Promise<RemoteChannel[]> {
  const res = await request.get(`${fakeSiteURL}/api/channel/?p=1&page_size=100`, {
    headers: { Authorization: `Bearer ${fakeSiteKey}`, 'New-Api-User': '1' },
  })
  const body = await res.json()
  expect(body.success, body.message).toBe(true)
  return body.data.items
}

/** Types a value into a multi-select (allowCreate) and confirms it with Enter. */
async function addChip(input: Locator, value: string) {
  await input.click()
  await input.pressSequentially(value)
  await input.press('Enter')
}

// Admin: site + required group + accepted models; supplier: a channel with models only;
// the remote channel on the fake site gets the template's group and supplier models ∩ accepted list.
test('a channel is pushed with the template group and the accepted models only', async ({ page, request }) => {
  const token = await adminToken(request)
  const siteName = uniqueName('e2e-site-')
  const created = await request.post('/api/site/', {
    headers: { Authorization: `Bearer ${token}` },
    data: {
      name: siteName, type: 'new-api', base_url: fakeSiteURL, auth_type: 'api_key',
      credential: fakeSiteKey, credential_user_id: 1, sync_interval: 0, status: 1,
    },
  })
  const createdBody = await created.json()
  expect(createdBody.success, createdBody.message).toBe(true)
  const siteId: number = createdBody.data.id

  // accepted type OpenAI with its required group, in the site detail UI
  await signIn(page, ADMIN.username, ADMIN.password)
  await page.goto(`/sites/${siteId}?tab=types`)
  await page.locator('label:has(span:text-is("OpenAI"))').first().click()
  const saveTypes = page.getByRole('button', { name: 'Save', exact: true })
  await expect(page.getByText('Set a group for every checked type before saving')).toBeVisible()
  await expect(saveTypes).toBeDisabled()
  await addChip(page.getByTestId('kd-type-group-1').getByPlaceholder("Select or type the remote site's groups"), 'e2e-grp')
  await saveTypes.click()
  await expect(page.getByText('Saved; channel pushes were re-evaluated with the new types and rules')).toBeVisible()

  // the template of the type: accepted models
  await page.getByRole('tab', { name: /Templates/ }).click()
  await page.getByRole('row').filter({ hasText: 'e2e-grp' }).getByRole('button', { name: 'Edit', exact: true }).click()
  const drawer = page.getByRole('dialog')
  await expect(drawer.getByText('Accepted models (empty = all, supports xxx-* prefix wildcard)')).toBeVisible()
  await addChip(drawer.getByPlaceholder('Select models or add custom ones'), 'gpt-4o-*')
  await drawer.getByText('Accepted models (empty = all, supports xxx-* prefix wildcard)').click()
  await drawer.getByRole('button', { name: 'Save template' }).click()
  await expect(page.getByText('Template saved')).toBeVisible()
  await signOut(page)

  // supplier: only type, name, key and models
  const supplier = { username: uniqueName('sup'), password: 'supplier-password-1' }
  await createUserViaApi(request, supplier)
  await signIn(page, supplier.username, supplier.password)
  await page.goto('/channels')
  await page.getByRole('button', { name: 'Create Channel' }).click()
  const form = page.getByRole('dialog')
  await expect(form.getByText('Groups *')).toBeHidden()
  await expect(form.getByText('Model Mapping')).toBeHidden()
  const channelName = uniqueName('e2e-ch-')
  await form.locator('input[name=name]').fill(channelName)
  await form.locator('textarea[name=key]').fill('sk-e2e-supplier-key-0001')
  const models = form.getByRole('combobox', { name: 'Select models or add custom ones' })
  for (const m of ['claude-3', 'gpt-4o-mini', 'gpt-4o-2024']) await addChip(models, m)
  await form.getByText('When pushing to each site, only the models that site accepts are pushed.').click()
  // the push preview shows what this site gets
  await expect(form.getByTestId('kd-push-preview')).toContainText('gpt-4o-mini, gpt-4o-2024')
  await expect(form.getByTestId('kd-push-preview')).toContainText('e2e-grp')
  await form.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText(channelName)).toBeVisible()

  // the remote channel: template group, supplier models ∩ accepted list (supplier order)
  await expect
    .poll(async () => (await remoteChannels(request)).find((c) => c.name === channelName), { timeout: 20_000 })
    .toMatchObject({ group: 'e2e-grp', models: 'gpt-4o-mini,gpt-4o-2024' })
})
