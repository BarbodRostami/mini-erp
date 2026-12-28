import { expect, test } from '@playwright/test'
import {
  ACCOUNTANT_PASSWORD,
  ADMIN_PASSWORD,
  ADMIN_USERNAME,
  VIEWER_PASSWORD,
  apiCreateAccount,
  apiCreateUser,
  apiLockPeriod,
  apiLogin,
  apiPostJournal,
  deactivateAccounts,
  deactivateUser,
  fillJalaliDate,
  fillJournalLine,
  formatAmount,
  jalaliForIso,
  loginViaUi,
  logoutViaUi,
  toPersianDigits,
  uniqueSuffix,
} from './support'

const REPORT_DATE = '2087-05-10'
const REPORT_BEFORE_DATE = '2087-05-09'
const REPORT_AMOUNT = 12_345_000
const LOCKED_PERIOD = '2099-12'
const LOCKED_POSTING_DATE = '2099-12-15'

interface ListResponse<T> {
  items: T[]
}

test.describe('Reports, periods and RBAC', () => {
  test('shows balanced trial balance rows, filters by Jalali date, clears the filter and opens the ledger', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix()
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    const createdAccountIds: string[] = []

    try {
      const cash = await apiCreateAccount(request, adminToken, {
        code: `r1a-${suffix}`,
        name: `E2E Report Cash ${suffix}`,
        type: 'asset',
      })
      createdAccountIds.push(cash.id)
      const income = await apiCreateAccount(request, adminToken, {
        code: `r1i-${suffix}`,
        name: `E2E Report Income ${suffix}`,
        type: 'income',
      })
      createdAccountIds.push(income.id)

      const journalDescription = `E2E report journal ${suffix}`
      const lineDescription = `E2E report debit line ${suffix}`
      const posted = await apiPostJournal(request, adminToken, {
        posting_date: REPORT_DATE,
        description: journalDescription,
        lines: [
          {
            account_id: cash.id,
            side: 'debit',
            amount_minor: REPORT_AMOUNT,
            description: lineDescription,
          },
          {
            account_id: income.id,
            side: 'credit',
            amount_minor: REPORT_AMOUNT,
            description: `E2E report credit line ${suffix}`,
          },
        ],
      })
      const journal = posted.journal

      await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await page.goto('/reports/trial-balance')
      await expect(page.getByRole('heading', { name: 'تراز آزمایشی' })).toBeVisible()

      const cashRow = page.getByRole('row').filter({ hasText: cash.name })
      await expect(cashRow).toBeVisible()
      await expect(page.getByText('متوازن', { exact: true })).toBeVisible()

      const cashCells = cashRow.getByRole('cell')
      await expect(cashCells.nth(0)).toHaveText(toPersianDigits(cash.code))
      await expect(cashCells.nth(1)).toHaveText(cash.name)
      await expect(cashCells.nth(2)).toHaveText('دارایی')
      await expect(cashCells.nth(3)).toHaveText(formatAmount(REPORT_AMOUNT))
      await expect(cashCells.nth(4)).toHaveText(formatAmount(0))
      await expect(cashCells.nth(5)).toHaveText(formatAmount(REPORT_AMOUNT))
      await expect(cashCells.nth(6).getByRole('link', { name: 'دفتر کل' })).toHaveAttribute(
        'href',
        `/accounts/${cash.id}/ledger`,
      )

      const incomeRow = page.getByRole('row').filter({ hasText: income.name })
      await expect(incomeRow).toBeVisible()
      const incomeCells = incomeRow.getByRole('cell')
      await expect(incomeCells.nth(0)).toHaveText(toPersianDigits(income.code))
      await expect(incomeCells.nth(1)).toHaveText(income.name)
      await expect(incomeCells.nth(2)).toHaveText('درآمد')
      await expect(incomeCells.nth(3)).toHaveText(formatAmount(0))
      await expect(incomeCells.nth(4)).toHaveText(formatAmount(REPORT_AMOUNT))
      await expect(incomeCells.nth(5)).toHaveText(formatAmount(-REPORT_AMOUNT))

      const totalRow = page.getByRole('row').filter({ hasText: 'جمع کل' })
      await expect(totalRow).toBeVisible()
      const totalCells = totalRow.getByRole('cell')
      await expect(totalCells.nth(0)).toHaveText('جمع کل')
      const totalDebitText = (await totalCells.nth(1).textContent())?.trim() ?? ''
      expect(totalDebitText).not.toBe('')
      expect(totalDebitText).not.toBe(formatAmount(0))
      await expect(totalCells.nth(2)).toHaveText(totalDebitText)
      await expect(totalCells.nth(3)).toHaveText(formatAmount(0))

      const filteredResponsePromise = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          url.pathname === '/v1/reports/trial-balance' &&
          url.searchParams.get('as_of_date') === REPORT_BEFORE_DATE &&
          response.status() === 200
        )
      })
      const asOfInput = page.getByLabel('تا تاریخ')
      await asOfInput.fill(jalaliForIso(REPORT_BEFORE_DATE))
      await asOfInput.blur()
      await filteredResponsePromise

      await expect(cashRow).toHaveCount(0)
      await expect(incomeRow).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'پاک کردن' })).toBeVisible()

      const clearedResponsePromise = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          url.pathname === '/v1/reports/trial-balance' &&
          !url.searchParams.has('as_of_date') &&
          response.status() === 200
        )
      })
      await page.getByRole('button', { name: 'پاک کردن' }).click()
      await clearedResponsePromise
      await expect(cashRow).toBeVisible()
      await expect(incomeRow).toBeVisible()
      await expect(page.getByRole('button', { name: 'پاک کردن' })).toHaveCount(0)
      await expect(asOfInput).toHaveValue('')

      await cashRow.getByRole('link', { name: 'دفتر کل' }).click()
      await expect(page).toHaveURL(new RegExp(`/accounts/${cash.id}/ledger$`))
      await expect(page.getByRole('heading', { name: 'دفتر کل حساب' })).toBeVisible()
      await expect(page.getByText(cash.name, { exact: true })).toBeVisible()
      await expect(page.getByText(toPersianDigits(cash.code), { exact: true })).toBeVisible()

      const opening = page.getByText('مانده ابتدایی', { exact: true }).locator('xpath=..')
      await expect(opening).toContainText(formatAmount(0))
      const closing = page.getByText('مانده پایانی', { exact: true }).locator('xpath=..')
      await expect(closing).toContainText(formatAmount(REPORT_AMOUNT))

      const entryRow = page.getByRole('row').filter({ hasText: journalDescription })
      await expect(entryRow).toHaveCount(1)
      const entryCells = entryRow.getByRole('cell')
      await expect(entryCells.nth(0)).toHaveText(jalaliForIso(REPORT_DATE))
      const journalLink = entryCells.nth(1).getByRole('link')
      await expect(journalLink).toHaveText(toPersianDigits(journal.number))
      await expect(journalLink).toHaveAttribute('href', `/journals/${journal.id}`)
      await expect(entryCells.nth(2)).toHaveText(journalDescription)
      await expect(entryCells.nth(3)).toHaveText(lineDescription)
      await expect(entryCells.nth(4)).toHaveText('بدهکار')
      await expect(entryCells.nth(5)).toHaveText(formatAmount(REPORT_AMOUNT))
      await expect(entryCells.nth(6)).toHaveText(formatAmount(REPORT_AMOUNT))
    } finally {
      await deactivateAccounts(request, adminToken, createdAccountIds)
    }
  })

  test('shows dashboard KPIs and recent journals, and lets admin lock a future period from the dashboard', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix()
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    const createdAccountIds: string[] = []

    try {
      const cash = await apiCreateAccount(request, adminToken, {
        code: `d1a-${suffix}`,
        name: `E2E Dashboard Cash ${suffix}`,
        type: 'asset',
      })
      createdAccountIds.push(cash.id)
      const income = await apiCreateAccount(request, adminToken, {
        code: `d1i-${suffix}`,
        name: `E2E Dashboard Income ${suffix}`,
        type: 'income',
      })
      createdAccountIds.push(income.id)

      const journalDescription = `E2E dashboard journal ${suffix}`
      const amount = 4_321_000
      const posted = await apiPostJournal(request, adminToken, {
        posting_date: '2087-06-10',
        description: journalDescription,
        lines: [
          { account_id: cash.id, side: 'debit', amount_minor: amount },
          { account_id: income.id, side: 'credit', amount_minor: amount },
        ],
      })
      const journal = posted.journal

      await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await expect(page.getByRole('heading', { name: 'داشبورد' })).toBeVisible()
      await expect(page.getByText('مدیر', { exact: true })).toBeVisible()

      const trialBalanceKpi = page.getByRole('region', { name: 'تراز آزمایشی' })
      await expect(trialBalanceKpi).toContainText('جمع بدهکار')
      await expect(trialBalanceKpi).toContainText('جمع بستانکار')
      const kpiAmounts = trialBalanceKpi.locator('p.tabular-nums')
      await expect(kpiAmounts).toHaveCount(2)
      const kpiDebitText = (await kpiAmounts.nth(0).textContent())?.trim() ?? ''
      expect(kpiDebitText).not.toBe('')
      expect(kpiDebitText).not.toBe(formatAmount(0))
      await expect(kpiAmounts.nth(1)).toHaveText(kpiDebitText)
      await expect(trialBalanceKpi.getByText('متوازن', { exact: true })).toBeVisible()

      await expect(page.getByRole('region', { name: 'حساب‌های فعال' })).toContainText(
        'حساب فعال',
      )
      await expect(page.getByRole('region', { name: 'دوره‌های قفل‌شده' })).toContainText(
        'دوره قفل‌شده',
      )

      const recentJournals = page.getByRole('region', { name: 'اسناد اخیر' })
      const recentRow = recentJournals.getByRole('row').filter({ hasText: journalDescription })
      await expect(recentRow).toBeVisible()
      const recentCells = recentRow.getByRole('cell')
      await expect(recentCells.nth(0)).toHaveText(toPersianDigits(journal.number))
      await expect(recentCells.nth(1)).toHaveText(jalaliForIso('2087-06-10'))
      await expect(recentCells.nth(2)).toHaveText(journalDescription)
      await expect(recentCells.nth(3)).toHaveText(formatAmount(amount))
      const detailsLink = recentCells.nth(4).getByRole('link', { name: 'جزئیات' })
      await expect(detailsLink).toHaveAttribute('href', `/journals/${journal.id}`)

      const locksRegion = page.getByRole('region', { name: 'قفل دوره‌ها' })
      const periodInput = locksRegion.getByLabel('دوره جدید')
      await expect(periodInput).toBeVisible()
      const lockButton = locksRegion.getByRole('button', { name: 'قفل دوره' })
      await expect(lockButton).toBeVisible()

      const lockResponsePromise = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          response.request().method() === 'POST' &&
          url.pathname === '/v1/period-locks' &&
          response.ok()
        )
      })
      await periodInput.fill('۲۰۹۹-۱۲')
      await lockButton.click()
      const lockResponse = await lockResponsePromise
      const lockBody = (await lockResponse.json()) as { period: string }
      expect(lockBody.period).toBe(LOCKED_PERIOD)

      await expect(
        locksRegion.getByText(
          `دوره ${toPersianDigits(LOCKED_PERIOD)} با موفقیت قفل شد.`,
        ),
      ).toBeVisible()
      const lockedRow = locksRegion
        .getByRole('row')
        .filter({ hasText: toPersianDigits(LOCKED_PERIOD) })
      await expect(lockedRow).toBeVisible()
      await expect(lockedRow.getByRole('cell').nth(0)).toHaveText(
        toPersianDigits(LOCKED_PERIOD),
      )

      const locksResponse = await request.get('/v1/period-locks', {
        headers: { Authorization: `Bearer ${adminToken}` },
      })
      expect(locksResponse.ok()).toBe(true)
      const locks = (await locksResponse.json()) as ListResponse<{ period: string }>
      await expect(page.getByRole('region', { name: 'دوره‌های قفل‌شده' })).toContainText(
        `${toPersianDigits(locks.items.length)} دوره قفل‌شده`,
      )
    } finally {
      await deactivateAccounts(request, adminToken, createdAccountIds)
    }
  })

  test('rejects posting a journal in a locked period from the UI with the PERIOD_LOCKED message', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix()
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    const createdAccountIds: string[] = []

    try {
      await apiLockPeriod(request, adminToken, LOCKED_PERIOD)
      const cash = await apiCreateAccount(request, adminToken, {
        code: `p1a-${suffix}`,
        name: `E2E Locked Cash ${suffix}`,
        type: 'asset',
      })
      createdAccountIds.push(cash.id)
      const income = await apiCreateAccount(request, adminToken, {
        code: `p1i-${suffix}`,
        name: `E2E Locked Income ${suffix}`,
        type: 'income',
      })
      createdAccountIds.push(income.id)

      await loginViaUi(page, ADMIN_USERNAME, ADMIN_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await page.goto('/journals/new')
      await expect(page.getByRole('heading', { name: 'ثبت سند جدید' })).toBeVisible()

      await fillJalaliDate(page, 'تاریخ سند', LOCKED_POSTING_DATE)
      await page.getByLabel('شرح (اختیاری)').fill(`E2E locked journal ${suffix}`)
      await fillJournalLine(page, 1, {
        accountId: cash.id,
        side: 'debit',
        amount: '100000',
      })
      await fillJournalLine(page, 2, {
        accountId: income.id,
        side: 'credit',
        amount: '100000',
      })

      await expect(page.getByText('متوازن', { exact: true })).toBeVisible()
      const submit = page.getByRole('button', { name: 'ثبت سند', exact: true })
      await expect(submit).toBeEnabled()

      const postResponsePromise = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          response.request().method() === 'POST' &&
          url.pathname === '/v1/journals'
        )
      })
      await submit.click()
      const postResponse = await postResponsePromise
      expect(postResponse.status()).toBe(409)
      const postBody = (await postResponse.json()) as {
        success: boolean
        message: string
        code: number
      }
      expect(postBody.success).toBe(false)
      expect(postBody.code).toBe(409)
      expect(postBody.message).toBe('دوره مالی قفل شده است.')

      await expect(page.getByRole('alert')).toContainText('دوره مالی قفل شده است.')
      await expect(page).toHaveURL(/\/journals\/new$/)
      await expect(submit).toBeEnabled()
    } finally {
      await deactivateAccounts(request, adminToken, createdAccountIds)
    }
  })

  test('hides the period lock form from accountant and creation controls from viewer', async ({
    page,
    request,
  }) => {
    const suffix = uniqueSuffix().toLowerCase()
    const adminToken = await apiLogin(request, ADMIN_USERNAME, ADMIN_PASSWORD)
    const createdUserIds: string[] = []

    try {
      const accountantUsername = `e2e-acc-${suffix}`
      const viewerUsername = `e2e-view-${suffix}`
      const accountant = await apiCreateUser(request, adminToken, {
        username: accountantUsername,
        password: ACCOUNTANT_PASSWORD,
        display_name: `E2E Accountant ${suffix}`,
        role: 'accountant',
      })
      createdUserIds.push(accountant.id)
      const viewer = await apiCreateUser(request, adminToken, {
        username: viewerUsername,
        password: VIEWER_PASSWORD,
        display_name: `E2E Viewer ${suffix}`,
        role: 'viewer',
      })
      createdUserIds.push(viewer.id)

      await loginViaUi(page, accountantUsername, ACCOUNTANT_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await expect(page.getByRole('heading', { name: 'داشبورد' })).toBeVisible()
      await expect(page.getByText('حسابدار', { exact: true })).toBeVisible()
      await expect(page.getByRole('region', { name: 'قفل دوره‌ها' })).toBeVisible()
      await expect(page.getByLabel('دوره جدید')).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'قفل دوره' })).toHaveCount(0)
      await expect(page.getByRole('link', { name: 'ثبت سند جدید' })).toBeVisible()

      await logoutViaUi(page)

      await loginViaUi(page, viewerUsername, VIEWER_PASSWORD)
      await expect(page).toHaveURL(/\/$/)
      await expect(page.getByRole('heading', { name: 'داشبورد' })).toBeVisible()
      await expect(page.getByText('بیننده', { exact: true })).toBeVisible()
      await expect(page.getByRole('link', { name: 'ثبت سند جدید' })).toHaveCount(0)
      await expect(page.getByLabel('دوره جدید')).toHaveCount(0)
      await expect(page.getByRole('button', { name: 'قفل دوره' })).toHaveCount(0)

      await page.goto('/journals/new')
      await expect(
        page.getByText('شما به این صفحه دسترسی ندارید. ثبت سند جدید فقط برای مدیر و حسابدار مجاز است.'),
      ).toBeVisible()
      await expect(page.getByRole('button', { name: 'ثبت سند', exact: true })).toHaveCount(0)
      await expect(page.getByLabel('شرح (اختیاری)')).toHaveCount(0)

      await page.goto('/accounts')
      await expect(page.getByRole('heading', { name: 'حساب‌ها' })).toBeVisible()
      await expect(page.getByRole('button', { name: 'حساب جدید' })).toHaveCount(0)
      await expect(page.getByRole('columnheader', { name: 'عملیات' })).toHaveCount(0)

      await page.goto('/journals')
      await expect(page.getByRole('heading', { name: 'اسناد حسابداری' })).toBeVisible()
      await expect(page.getByRole('link', { name: 'ثبت سند جدید' })).toHaveCount(0)
    } finally {
      for (const userId of createdUserIds) {
        await deactivateUser(request, adminToken, userId)
      }
    }
  })
})
