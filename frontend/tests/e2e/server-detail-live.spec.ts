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

test.describe('server detail live', () => {
  test.skip(!username || !password, 'Set E2E_USERNAME and E2E_PASSWORD to run against a live stack')

  test('opens a server detail page with status badge and console tab', async ({ page }) => {
    await signIn(page)
    await page.goto('/servers')
    await expect(page.getByRole('heading', { name: 'Servers' })).toBeVisible({ timeout: 30_000 })

    // Prefer a link into /servers/<id>
    const serverLink = page.locator('a[href^="/servers/"]').filter({ hasNot: page.locator('[href="/servers/multi-console"]') }).first()
    const hasServer = await serverLink.isVisible({ timeout: 10_000 }).catch(() => false)
    test.skip(!hasServer, 'No servers in list - create one via smoke-server first')

    await serverLink.click()
    await page.waitForURL(/\/servers\/[^/]+/, { timeout: 15_000 })

    // Status badge (Running / Stopped / Starting / etc.)
    const statusBadge = page.locator('[class*="badge"], [data-slot="badge"]').filter({
      hasText: /running|stopped|starting|stopping|provisioning|offline|error|crashed/i,
    }).first()
    await expect(statusBadge).toBeVisible({ timeout: 20_000 })

    const consoleTab = page.getByRole('tab', { name: /console/i })
    await expect(consoleTab).toBeVisible({ timeout: 15_000 })
    await consoleTab.click()
    await expect(consoleTab).toHaveAttribute('data-state', 'active')
  })
})
