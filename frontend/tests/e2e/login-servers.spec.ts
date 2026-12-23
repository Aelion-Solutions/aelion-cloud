import { test, expect } from '@playwright/test'

const username = process.env.E2E_USERNAME
const password = process.env.E2E_PASSWORD

test.describe('login to servers', () => {
  test.skip(!username || !password, 'Set E2E_USERNAME and E2E_PASSWORD to run against a live stack')

  test('signs in and opens the servers list', async ({ page }) => {
    await page.goto('/login')

    const signIn = page.getByRole('button', { name: 'Sign In' })
    await expect(signIn).toBeEnabled({ timeout: 30_000 })

    await page.getByLabel('Username').fill(username!)
    await page.getByLabel('Password').fill(password!)
    await signIn.click()

    await page.waitForURL(/\/(dashboard|servers)/, { timeout: 15_000 })

    await page.goto('/servers')
    await expect(page.getByRole('heading', { name: 'Servers' })).toBeVisible()
  })
})
