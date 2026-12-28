import { BrowserRouter, Route, Routes } from 'react-router-dom'
import { AuthProvider } from '@/auth/AuthContext'
import ProtectedRoute from '@/auth/ProtectedRoute'
import AccountLedgerPage from '@/pages/AccountLedgerPage'
import AccountsPage from '@/pages/AccountsPage'
import DashboardPage from '@/pages/DashboardPage'
import JournalCreatePage from '@/pages/JournalCreatePage'
import JournalDetailPage from '@/pages/JournalDetailPage'
import JournalsPage from '@/pages/JournalsPage'
import LoginPage from '@/pages/LoginPage'
import NotFoundPage from '@/pages/NotFoundPage'
import TrialBalancePage from '@/pages/TrialBalancePage'

export function AppRoutes() {
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route element={<ProtectedRoute />}>
        <Route index element={<DashboardPage />} />
        <Route path="/accounts" element={<AccountsPage />} />
        <Route path="/accounts/:id/ledger" element={<AccountLedgerPage />} />
        <Route path="/journals" element={<JournalsPage />} />
        <Route path="/journals/new" element={<JournalCreatePage />} />
        <Route path="/journals/:id" element={<JournalDetailPage />} />
        <Route path="/reports/trial-balance" element={<TrialBalancePage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  )
}

export default function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <AppRoutes />
      </AuthProvider>
    </BrowserRouter>
  )
}
