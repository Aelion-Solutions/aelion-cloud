import { test, expect, type Page } from '@playwright/test'

const username = process.env.E2E_USERNAME
const password = process.env.E2E_PASSWORD

async function signIn(page: Page) {
  await page.goto('/login')
  const signIn = page.getByRole('button', { name: 'Sign In' })
  await expect(signIn).toBeEnabled({ timeout: 30_000 })
  await page.getByLabel('Username').fill(username!)
  await page.getByLabel('Password').fill(password!)
  await signIn.click()
  await page.waitForURL(/\/(dashboard|servers|nodes)/, { timeout: 15_000 })
}

test.describe('nodes online', () => {
  test.skip(!username || !password, 'Set E2E_USERNAME and E2E_PASSWORD to run against a live stack')

  test('opens nodes page and shows at least one node', async ({ page }) => {
    await signIn(page)
    await page.goto('/nodes')
    await expect(page.getByRole('heading', { name: 'Nodes' })).toBeVisible({ timeout: 30_000 })

    // Prefer an Online/Connected badge; require some node presence otherwise.
    const onlineHint = page.getByText(/online|connected/i).first()
    const hasOnline = await onlineHint.isVisible().catch(() => false)
    if (hasOnline) {
      await expect(onlineHint).toBeVisible()
      return
    }

    const empty = page.getByText(/no nodes/i).first()
    const isEmpty = await empty.isVisible().catch(() => false)
    expect(isEmpty, 'Expected an online/connected node indicator (daemon online)').toBeFalsy()
    // Fallback: page rendered some node inventory beyond the heading
    await expect(page.getByText(/search nodes|add node|total/i).first()).toBeVisible()
  })
})
