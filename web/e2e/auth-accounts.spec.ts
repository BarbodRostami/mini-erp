import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test'

const ADMIN_USERNAME = process.env.E2E_ADMIN_USERNAME ?? 'admin'
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD ?? 'admin123'
const VIEWER_PASSWORD = 'ViewerPass123!'

interface AccountItem {
  id: string
  code: string
  is_active: boolean
}

interface CreatedUser {
  id: string
}

function uniqueSuffix(): string {
  return `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`
}

function authHeaders(token: string): Record<string, string> {
  return { Authorization: `Bearer ${token}` }
}

async function loginViaUi(page: Page, username: string, password: string): Promise<void> {
  await page.goto('/login')
  await page.getByLabel('نام کاربری').fill(username)
  await page.getByLabel('رمز عبور').fill(password)
  await page.getByRole('button', { name: 'ورود' }).click()
}

async function apiLogin(request: APIRequestContext, username: string, password: string): Promise<string> {
  const response = await request.post('/v1/auth/login', {
    data: { username, password },
  })
  if (!response.ok()) {
    throw new Error(`API login failed (${response.status()}): ${await response.text()}`)
  }
  const body = (await response.json()) as { access_token?: unknown }
  if (typeof body.access_token !== 'string') {
    throw new Error('API login response did not include access_token')
  }
  return body.access_token
}

async function goToFirstAccountsPage(page: Page): Promise<void> {
  const previousButton = page.getByRole('button', { name: 'صفحه قبل' })
  while ((await previousButton.count()) > 0 && !(await previousButton.isDisabled())) {
    const responsePromise = page.waitForResponse(
      (response) =>
        response.url().includes('/v1/accounts') &&
        response.request().method() === 'GET' &&
        response.status() === 200,
    )
    await previousButton.click()
    await responsePromise
  }
}

async function findAccountRow(page: Page, name: string): Promise<Locator> {
  const row = page.getByRole('row').filter({ hasText: name }).first()
  const nextButton = page.getByRole('button', { name: 'صفحه بعد' })

  await goToFirstAccountsPage(page)

  for (;;) {
    try {
      await row.waitFor({ state: 'visible', timeout: 2500 })
      return row
    } catch {
      // The account may be on a later page when the database already has many rows.
    }

    if ((await nextButton.count()) === 0 || (await nextButton.isDisabled())) {
      throw new Error(`Account row "${name}" was not found in the accounts list`)
    }

    const responsePromise = page.waitForResponse(
      (response) =>
        response.url().includes('/v1/accounts') &&
        response.request().method() === 'GET' &&
        response.status() === 200,
    )
    await nextButton.click()
    await responsePromise
  }
}

async function createAccountViaUi(
  page: Page,
  input: { code: string; name: string; type: 'asset' | 'income' },
): Promise<void> {
  await page.getByRole('button', { name: 'حساب جدید' }).click()
  const dialog = page.getByRole('dialog', { name: 'حساب جدید' })
  await expect(dialog).toBeVisible()
  await dialog.getByLabel('کد حساب').fill(input.code)
  await dialog.getByLabel('نام حساب').fill(input.name)
  await dialog.getByLabel('نوع حساب').selectOption(input.type)
  await dialog.getByRole('button', { name: 'ایجاد حساب' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByText(`حساب «${input.name}» با موفقیت ساخته شد.`)).toBeVisible()
}

async function deactivateAccountsByCodes(
  request: APIRequestContext,
  token: string,
  codes: string[],
): Promise<void> {
  const wanted = new Set(codes)
  for (let offset = 0; offset < 1000; offset += 100) {
    const response = await request.get(`/v1/accounts?limit=100&offset=${offset}&include_inactive=true`, {
      headers: authHeaders(token),
    })
    if (!response.ok()) {
      return
    }
    const body = (await response.json()) as { items?: AccountItem[] }
    const items = body.items ?? []
    for (const item of items) {
      if (wanted.has(item.code) && item.is_active) {
        await request.post(`/v1/accounts/${item.id}/deactivate`, {
          headers: authHeaders(token),
        })
      }
    }
    if (items.length < 100) {
      return
    }
  }
}

test.describe('Authentication', () => {
  test('shows login form, rejects invalid credentials with Persian error, logs in and logs out', async ({
    page,
  }) => {
    await page.goto('/login')
    await expect(page.getByRole('heading', { name: 'سامانه حسابداری' })).toBeVisible()
    await expect(page.getByLabel('نام کاربری')).toBeVisible()
    await expect(page.getByLabel('رمز عبور')).toBeVisible()

    await loginViaUi(page, ADMIN_USERNAME, 'definitely-wrong-password')
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.getByRole('alert')).toContainText('نام کاربری یا رمز عبور نادرست است.')
    await expect(page).toHaveURL(/\/login$/)

    await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
    await expect(page).toHaveURL(/\/$/)
    await expect(page.getByRole('heading', { name: 'داشبورد' })).toBeVisible()

    await page.getByRole('button', { name: 'خروج' }).click()
    await expect(page).toHaveURL(/\/login$/)
    await expect(page.getByRole('heading', { name: 'سامانه حسابداری' })).toBeVisible()
  })

  test('redirects a protected route to /login when not authenticated', async ({ page }) => {
    await page.goto('/accounts')
    await expect(page).toHaveURL(/\/login$/)
    await expect(page.getByRole('heading', { name: 'سامانه حسابداری' })).toBeVisible()
    await expect(page.getByRole('heading', { name: 'حساب‌ها' })).toHaveCount(0)
  })
})

test.describe('Accounts', () => {
  test('creates asset and income accounts with unique codes and deactivates one via ConfirmDialog', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix()
    const asset = { code: `0e2e-a-${suffix}`, name: `E2E Asset ${suffix}`, type: 'asset' as const }
    const income = { code: `0e2e-i-${suffix}`, name: `E2E Income ${suffix}`, type: 'income' as const }
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)

    try {
      await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await expect(page.getByRole('heading', { name: 'داشبورد' })).toBeVisible()

      await page.goto('/accounts')
      await expect(page.getByRole('heading', { name: 'حساب‌ها' })).toBeVisible()

      await createAccountViaUi(page, asset)
      await createAccountViaUi(page, income)

      await expect(await findAccountRow(page, asset.name)).toBeVisible()
      await expect(await findAccountRow(page, income.name)).toBeVisible()

      const assetRow = await findAccountRow(page, asset.name)
      await assetRow.getByRole('button', { name: 'غیرفعال‌سازی' }).click()

      const confirmDialog = page.getByRole('dialog', { name: 'غیرفعال‌سازی حساب' })
      await expect(confirmDialog).toBeVisible()
      await expect(confirmDialog).toContainText(asset.name)
      await confirmDialog.getByRole('button', { name: 'تأیید غیرفعال‌سازی' }).click()
      await expect(confirmDialog).toBeHidden()

      await expect(page.getByText(`حساب «${asset.name}» غیرفعال شد.`)).toBeVisible()
      await expect(page.getByRole('row').filter({ hasText: asset.name })).toHaveCount(0)
    } finally {
      await deactivateAccountsByCodes(request, adminToken, [asset.code, income.code])
    }
  })

  test('viewer role does not see create or deactivate controls', async ({ page, request }) => {
    const suffix = uniqueSuffix()
    const viewerUsername = `e2e-viewer-${suffix}`.toLowerCase()
    const account = {
      code: `0e2e-v-${suffix}`,
      name: `E2E Viewer Account ${suffix}`,
      type: 'expense',
    }
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    let viewerId: string | undefined
    let accountId: string | undefined

    try {
      const userResponse = await request.post('/v1/users', {
        headers: authHeaders(adminToken),
        data: {
          username: viewerUsername,
          password: VIEWER_PASSWORD,
          display_name: 'E2E Viewer',
          role: 'viewer',
        },
      })
      if (userResponse.status() !== 201) {
        throw new Error(`creating viewer failed (${userResponse.status()}): ${await userResponse.text()}`)
      }
      const viewer = (await userResponse.json()) as CreatedUser
      viewerId = viewer.id

      const accountResponse = await request.post('/v1/accounts', {
        headers: authHeaders(adminToken),
        data: account,
      })
      if (accountResponse.status() !== 201) {
        throw new Error(
          `creating viewer test account failed (${accountResponse.status()}): ${await accountResponse.text()}`,
        )
      }
      const createdAccount = (await accountResponse.json()) as AccountItem
      accountId = createdAccount.id

      await loginViaUi(page, viewerUsername, VIEWER_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await expect(page.getByRole('heading', { name: 'داشبورد' })).toBeVisible()
      await expect(page.getByText('بیننده')).toBeVisible()

      await page.goto('/accounts')
      await expect(page.getByRole('heading', { name: 'حساب‌ها' })).toBeVisible()
      await expect(await findAccountRow(page, account.name)).toBeVisible()

      await expect(page.getByRole('button', { name: 'حساب جدید' })).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'غیرفعال‌سازی' })).toHaveCount(0)
      await expect(page.getByRole('columnheader', { name: 'عملیات' })).toHaveCount(0)
    } finally {
      if (accountId) {
        await request.post(`/v1/accounts/${accountId}/deactivate`, {
          headers: authHeaders(adminToken),
        })
      }
      if (viewerId) {
        await request.patch(`/v1/users/${viewerId}`, {
          headers: authHeaders(adminToken),
          data: { is_active: false },
        })
      }
    }
  })
})
