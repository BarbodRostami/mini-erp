import { BrowserRouter, Route, Routes } from 'react-router-dom'

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route
          path="*"
          element={
            <main dir="rtl" className="flex min-h-screen items-center justify-center bg-background p-6 text-text">
              <section className="w-full max-w-md rounded-lg border border-border bg-surface p-8 text-center shadow-sm">
                <h1 className="text-2xl font-bold">سامانه حسابداری</h1>
                <p className="mt-3 text-muted">
                  اسکلت اپ وب آماده است. صفحات واقعی در فازهای بعدی اضافه می‌شوند.
                </p>
              </section>
            </main>
          }
        />
      </Routes>
    </BrowserRouter>
  )
}
