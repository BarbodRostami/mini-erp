import { Link } from 'react-router-dom'

export default function NotFoundPage() {
  return (
    <section className="mx-auto flex max-w-md flex-col items-center gap-3 rounded-xl border border-border bg-surface p-8 text-center shadow-card">
      <p aria-hidden="true" className="text-4xl font-bold text-danger">
        ۴۰۴
      </p>
      <h1 className="text-xl font-bold text-text">صفحه مورد نظر پیدا نشد</h1>
      <p className="text-sm text-muted">مسیری که وارد کرده‌اید وجود ندارد یا جابه‌جا شده است.</p>
      <Link
        to="/"
        className="mt-2 rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-contrast transition-colors hover:bg-primary-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-background"
      >
        بازگشت به داشبورد
      </Link>
    </section>
  )
}
