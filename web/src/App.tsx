import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Suspense, lazy } from 'react'
import { BrowserRouter, NavLink, Route, Routes } from 'react-router'
import { CompaniesPage, CompanyPage } from './pages/CompaniesPage'
import GrowthPage from './pages/GrowthPage'
import SkillsPage from './pages/SkillsPage'
import StatusPage from './pages/StatusPage'

// Chart-heavy pages load on demand (Recharts, d3-force).
const SkillPage = lazy(() => import('./pages/SkillPage'))
const NetworkPage = lazy(() => import('./pages/NetworkPage'))

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false } },
})

const NAV = [
  ['/', 'Skills'],
  ['/growth', 'Growth'],
  ['/network', 'Co-occurrence'],
  ['/companies', 'Companies'],
  ['/status', 'System'],
] as const

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <nav className="topnav" aria-label="Main">
          <span className="brand">SkillRadar</span>
          {NAV.map(([to, label]) => (
            <NavLink key={to} to={to} end={to === '/'}>
              {label}
            </NavLink>
          ))}
        </nav>
        <main className="page">
          <Suspense fallback={<p className="muted">Loading…</p>}>
          <Routes>
            <Route path="/" element={<SkillsPage />} />
            <Route path="/skills/:id" element={<SkillPage />} />
            <Route path="/growth" element={<GrowthPage />} />
            <Route path="/network" element={<NetworkPage />} />
            <Route path="/companies" element={<CompaniesPage />} />
            <Route path="/companies/:id" element={<CompanyPage />} />
            <Route path="/status" element={<StatusPage />} />
            <Route path="*" element={<p className="muted">Page not found.</p>} />
          </Routes>
          </Suspense>
        </main>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
