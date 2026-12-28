import { expect, test } from '@playwright/test'
import {
  ADMIN_PASSWORD,
  ADMIN_USERNAME,
  apiCreateAccount,
  apiLogin,
  apiPostJournal,
  deactivateAccounts,
  fillJalaliDate,
  fillJournalLine,
  formatAmount,
  loginViaUi,
  toPersianDigits,
  uniqueSuffix,
  type JournalMutationResponse,
} from './support'

test.describe('Journal flow', () => {
  test('creates a balanced multi-line journal via UI with live totals, Persian amounts and a stable Idempotency-Key on retry', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix()
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    const createdAccountIds: string[] = []

    try {
      const cash = await apiCreateAccount(request, adminToken, {
        code: `j1c-${suffix}`,
        name: `E2E Journal Cash ${suffix}`,
        type: 'asset',
      })
      createdAccountIds.push(cash.id)
      const income = await apiCreateAccount(request, adminToken, {
        code: `j1i-${suffix}`,
        name: `E2E Journal Income ${suffix}`,
        type: 'income',
      })
      createdAccountIds.push(income.id)
      const expense = await apiCreateAccount(request, adminToken, {
        code: `j1e-${suffix}`,
        name: `E2E Journal Expense ${suffix}`,
        type: 'expense',
      })
      createdAccountIds.push(expense.id)

      const description = `E2E journal ${suffix}`
      const lineOneDescription = `E2E line one ${suffix}`
      const lineTwoDescription = `E2E line two ${suffix}`
      const lineThreeDescription = `E2E line three ${suffix}`

      await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await page.goto('/journals/new')
      await expect(page.getByRole('heading', { name: 'ثبت سند جدید' })).toBeVisible()
      await expect(page.getByLabel('ارز')).toHaveValue('IRR')

      await fillJalaliDate(page, 'تاریخ سند', '2088-06-15')
      await page.getByLabel('شرح (اختیاری)').fill(description)

      await fillJournalLine(page, 1, {
        accountId: cash.id,
        side: 'debit',
        amount: '500000',
        description: lineOneDescription,
      })
      await fillJournalLine(page, 2, {
        accountId: income.id,
        side: 'credit',
        amount: '۷۰۰٬۰۰۰',
        description: lineTwoDescription,
      })

      const totals = page.locator('dl[aria-live="polite"]')
      await expect(totals.locator('dd').nth(0)).toHaveText(formatAmount(500000))
      await expect(totals.locator('dd').nth(1)).toHaveText(formatAmount(700000))
      await expect(totals.locator('dd').nth(2)).toHaveText(formatAmount(200000))
      await expect(page.getByText('نامتوازن', { exact: true })).toBeVisible()

      const submit = page.getByRole('button', { name: 'ثبت سند', exact: true })
      await expect(submit).toBeDisabled()

      await page.getByRole('button', { name: 'افزودن سطر' }).click()
      await expect(page.getByRole('group', { name: 'سطر ۳' })).toBeVisible()
      await fillJournalLine(page, 3, {
        accountId: expense.id,
        side: 'debit',
        amount: '۲۰۰۰۰۰',
        description: lineThreeDescription,
      })

      await expect(totals.locator('dd').nth(0)).toHaveText(formatAmount(700000))
      await expect(totals.locator('dd').nth(1)).toHaveText(formatAmount(700000))
      await expect(totals.locator('dd').nth(2)).toHaveText(formatAmount(0))
      await expect(page.getByText('متوازن', { exact: true })).toBeVisible()
      await expect(submit).toBeEnabled()

      const journalRoute = /\/v1\/journals$/
      const capturedKeys: string[] = []
      let failFirstSubmit = true
      await page.route(journalRoute, async (route) => {
        const requestObject = route.request()
        const pathname = new URL(requestObject.url()).pathname
        if (requestObject.method() !== 'POST' || pathname !== '/v1/journals') {
          await route.continue()
          return
        }
        capturedKeys.push(requestObject.headers()['idempotency-key'] ?? '')
        if (failFirstSubmit) {
          failFirstSubmit = false
          await route.fulfill({
            status: 503,
            contentType: 'application/json',
            body: JSON.stringify({
              success: false,
              message: 'سرویس موقتاً در دسترس نیست.',
              code: 503,
              request_id: 'e2e-retry',
            }),
          })
          return
        }
        await route.continue()
      })

      try {
        await submit.click()
        await expect(page.getByRole('alert')).toContainText('سرویس موقتاً در دسترس نیست.')
        await expect(page).toHaveURL(/\/journals\/new$/)
        await expect(submit).toBeEnabled()
        expect(capturedKeys).toHaveLength(1)
        expect(capturedKeys[0]).toBeTruthy()

        const createdResponsePromise = page.waitForResponse((response) => {
          const url = new URL(response.url())
          return (
            response.request().method() === 'POST' &&
            url.pathname === '/v1/journals' &&
            response.status() === 201
          )
        })
        await submit.click()
        const createdResponse = await createdResponsePromise
        const created = (await createdResponse.json()) as JournalMutationResponse

        expect(capturedKeys).toHaveLength(2)
        expect(capturedKeys[1]).toBe(capturedKeys[0])
        expect(created.idempotent_replay).toBe(false)
        expect(created.journal.idempotency_key).toBe(capturedKeys[0])

        await expect(page).toHaveURL(new RegExp(`/journals/${created.journal.id}$`))
        await expect(page.getByRole('heading', { name: 'جزئیات سند' })).toBeVisible()
        await expect(page.getByText(description, { exact: true })).toBeVisible()
        await expect(
          page.getByText('این سند قبلاً با همین درخواست ثبت شده بود؛ سند موجود نمایش داده می‌شود.'),
        ).toHaveCount(0)
        await expect(
          page.getByText(toPersianDigits(created.journal.number), { exact: true }).first(),
        ).toBeVisible()
        await expect(page.getByText('ریال', { exact: true }).first()).toBeVisible()

        const cashRow = page.getByRole('row').filter({ hasText: lineOneDescription })
        await expect(cashRow).toContainText(cash.name)
        await expect(cashRow).toContainText('بدهکار')
        await expect(cashRow).toContainText(formatAmount(500000))

        const incomeRow = page.getByRole('row').filter({ hasText: lineTwoDescription })
        await expect(incomeRow).toContainText(income.name)
        await expect(incomeRow).toContainText('بستانکار')
        await expect(incomeRow).toContainText(formatAmount(700000))

        const expenseRow = page.getByRole('row').filter({ hasText: lineThreeDescription })
        await expect(expenseRow).toContainText(expense.name)
        await expect(expenseRow).toContainText('بدهکار')
        await expect(expenseRow).toContainText(formatAmount(200000))
      } finally {
        await page.unroute(journalRoute)
      }
    } finally {
      await deactivateAccounts(request, adminToken, createdAccountIds)
    }
  })

  test('reverses a journal from details, links reversal to original and rejects a second reversal', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix()
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    const createdAccountIds: string[] = []

    try {
      const cash = await apiCreateAccount(request, adminToken, {
        code: `j2a-${suffix}`,
        name: `E2E Reversal Cash ${suffix}`,
        type: 'asset',
      })
      createdAccountIds.push(cash.id)
      const income = await apiCreateAccount(request, adminToken, {
        code: `j2i-${suffix}`,
        name: `E2E Reversal Income ${suffix}`,
        type: 'income',
      })
      createdAccountIds.push(income.id)

      const description = `E2E reversible journal ${suffix}`
      const amount = 250000
      const created = await apiPostJournal(request, adminToken, {
        posting_date: '2088-07-10',
        description,
        lines: [
          {
            account_id: cash.id,
            side: 'debit',
            amount_minor: amount,
            description: `E2E reversal debit ${suffix}`,
          },
          {
            account_id: income.id,
            side: 'credit',
            amount_minor: amount,
            description: `E2E reversal credit ${suffix}`,
          },
        ],
      })
      const original = created.journal

      await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await page.goto(`/journals/${original.id}`)
      await expect(page.getByRole('heading', { name: 'جزئیات سند' })).toBeVisible()
      await expect(page.getByText(description, { exact: true })).toBeVisible()

      await fillJalaliDate(page, 'تاریخ برگشت', '2088-07-11')
      const reverseResponsePromise = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          response.request().method() === 'POST' &&
          url.pathname === `/v1/journals/${original.id}/reverse`
        )
      })
      await page.getByRole('button', { name: 'ثبت برگشت سند' }).click()
      const reverseResponse = await reverseResponsePromise
      expect(reverseResponse.status()).toBe(201)
      const reversed = (await reverseResponse.json()) as JournalMutationResponse

      expect(reversed.idempotent_replay).toBe(false)
      expect(reversed.journal.id).not.toBe(original.id)
      expect(reversed.journal.reversal_of_id).toBe(original.id)
      expect(reversed.journal.description).toBe(`Reversal of journal #${original.number}`)

      await expect(
        page.getByText(
          `سند برگشتی شماره ${toPersianDigits(reversed.journal.number)} با موفقیت ثبت شد.`,
        ),
      ).toBeVisible()
      const reversalLink = page.getByRole('link', { name: 'مشاهده سند برگشتی' })
      await expect(reversalLink).toHaveAttribute('href', `/journals/${reversed.journal.id}`)
      await reversalLink.click()

      await expect(page).toHaveURL(new RegExp(`/journals/${reversed.journal.id}$`))
      await expect(page.getByRole('heading', { name: 'جزئیات سند' })).toBeVisible()
      await expect(page.getByText('برگشتی', { exact: true })).toBeVisible()
      await expect(page.getByText('سند اصلی', { exact: true })).toBeVisible()
      await expect(page.getByText(original.id, { exact: true })).toBeVisible()
      await expect(page.getByText(reversed.journal.description, { exact: true })).toBeVisible()

      const originalLink = page.getByRole('link', { name: 'مشاهده سند اصلی' })
      await expect(originalLink).toHaveAttribute('href', `/journals/${original.id}`)
      const reversedCashRow = page.getByRole('row').filter({ hasText: cash.name })
      await expect(reversedCashRow).toContainText('بستانکار')
      await expect(reversedCashRow).toContainText(formatAmount(amount))
      const reversedIncomeRow = page.getByRole('row').filter({ hasText: income.name })
      await expect(reversedIncomeRow).toContainText('بدهکار')
      await expect(reversedIncomeRow).toContainText(formatAmount(amount))

      await originalLink.click()
      await expect(page).toHaveURL(new RegExp(`/journals/${original.id}$`))
      await expect(page.getByText(description, { exact: true })).toBeVisible()

      await fillJalaliDate(page, 'تاریخ برگشت', '2088-07-12')
      const secondReverseResponsePromise = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          response.request().method() === 'POST' &&
          url.pathname === `/v1/journals/${original.id}/reverse`
        )
      })
      await page.getByRole('button', { name: 'ثبت برگشت سند' }).click()
      const secondReverseResponse = await secondReverseResponsePromise
      expect(secondReverseResponse.status()).toBe(409)
      const secondReverseBody = (await secondReverseResponse.json()) as {
        success: boolean
        message: string
        code: number
      }
      expect(secondReverseBody.success).toBe(false)
      expect(secondReverseBody.code).toBe(409)
      expect(secondReverseBody.message).toBe('این سند قبلاً برگشت خورده است.')
      await expect(page.getByRole('alert')).toContainText('این سند قبلاً برگشت خورده است.')
      await expect(page).toHaveURL(new RegExp(`/journals/${original.id}$`))
    } finally {
      await deactivateAccounts(request, adminToken, createdAccountIds)
    }
  })
})
