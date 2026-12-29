import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Suspense, lazy } from 'react'
import { BrowserRouter, NavLink, Route, Routes, useLocation } from 'react-router'
import { ErrorBoundary } from './components/ErrorBoundary'
import { AuthProvider, RequireAuth, useAuth } from './auth/AuthContext'
import { NotificationBell } from './components/NotificationBell'
import AuthPage from './pages/AuthPage'
import { CompaniesPage, CompanyPage } from './pages/CompaniesPage'
import GrowthPage from './pages/GrowthPage'
import SkillsPage from './pages/SkillsPage'
import StatusPage from './pages/StatusPage'

// Chart-heavy pages load on demand (Recharts, d3-force); so do the personal pages.
const SkillPage = lazy(() => import('./pages/SkillPage'))
const NetworkPage = lazy(() => import('./pages/NetworkPage'))
const ProfilePage = lazy(() => import('./pages/ProfilePage'))
const PrioritiesPage = lazy(() => import('./pages/PrioritiesPage'))
const BoardPage = lazy(() => import('./pages/BoardPage'))
const WatchlistPage = lazy(() => import('./pages/WatchlistPage'))
const DiffPage = lazy(() => import('./pages/DiffPage'))
const ProblemsPage = lazy(() => import('./pages/ProblemsPage'))
const ProblemPage = lazy(() => import('./pages/ProblemPage'))
const ProgressPage = lazy(() => import('./pages/ProgressPage'))
const PlanPage = lazy(() => import('./pages/PlanPage'))
const OaPage = lazy(() => import('./pages/OaPage'))
const MockExamsPage = lazy(() => import('./pages/MockExamPage'))
const MockExamReportPage = lazy(() => import('./pages/MockExamPage').then((m) => ({ default: m.MockExamReportPage })))
const InterviewsPage = lazy(() => import('./pages/InterviewPage'))
const InterviewRecordPage = lazy(() => import('./pages/InterviewPage').then((m) => ({ default: m.InterviewRecordPage })))

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false } },
})

const MARKET = [
  ['/', 'Skills'],
  ['/growth', 'Growth'],
  ['/network', 'Co-occurrence'],
  ['/companies', 'Companies'],
  ['/practice', 'Practice'],
] as const

const MINE = [
  ['/me', 'My skills'],
  ['/me/priorities', 'Learn next'],
  ['/me/progress', 'Progress'],
  ['/me/plan', 'Study plan'],
  ['/me/oa', 'OA profiles'],
  ['/me/mock', 'Mock exams'],
  ['/me/interviews', 'Mock interviews'],
  ['/board', 'Applications'],
  ['/watchlist', 'Watchlist'],
] as const

function Nav() {
  const { status } = useAuth()
  return (
    <nav className="topnav" aria-label="Main">
      <span className="brand">SkillRadar</span>
      {MARKET.map(([to, label]) => (
        <NavLink key={to} to={to} end={to === '/'}>
          {label}
        </NavLink>
      ))}
      <span className="grow" />
      {status === 'signed-in' && (
        // One group, so that without room for all of it, it takes a line of its own.
        <div className="mine">
          {MINE.map(([to, label]) => (
            <NavLink key={to} to={to} end={to === '/me'}>
              {label}
            </NavLink>
          ))}
          <NotificationBell />
        </div>
      )}
      {status === 'signed-out' && <NavLink to="/login">Sign in</NavLink>}
    </nav>
  )
}

/** Error boundary that resets when the user navigates to another page. */
function PageBoundary({ children }: { children: React.ReactNode }) {
  const { pathname } = useLocation()
  return <ErrorBoundary key={pathname}>{children}</ErrorBoundary>
}

const mine = (el: React.ReactNode) => <RequireAuth>{el}</RequireAuth>

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AuthProvider>
          <Nav />
          <main className="page">
            <PageBoundary>
            <Suspense fallback={<p className="muted">Loading…</p>}>
              <Routes>
                <Route path="/" element={<SkillsPage />} />
                <Route path="/skills/:id" element={<SkillPage />} />
                <Route path="/growth" element={<GrowthPage />} />
                <Route path="/network" element={<NetworkPage />} />
                <Route path="/companies" element={<CompaniesPage />} />
                <Route path="/companies/:id" element={<CompanyPage />} />
                <Route path="/practice" element={<ProblemsPage />} />
                <Route path="/practice/:slug" element={<ProblemPage />} />
                <Route path="/status" element={<StatusPage />} />
                <Route path="/login" element={<AuthPage mode="login" />} />
                <Route path="/register" element={<AuthPage mode="register" />} />
                <Route path="/me" element={mine(<ProfilePage />)} />
                <Route path="/me/priorities" element={mine(<PrioritiesPage />)} />
                <Route path="/me/progress" element={mine(<ProgressPage />)} />
                <Route path="/me/plan" element={mine(<PlanPage />)} />
                <Route path="/me/oa" element={mine(<OaPage />)} />
                <Route path="/me/mock" element={mine(<MockExamsPage />)} />
                <Route path="/me/mock/:id" element={mine(<MockExamReportPage />)} />
                <Route path="/me/interviews" element={mine(<InterviewsPage />)} />
                <Route path="/me/interviews/:id" element={mine(<InterviewRecordPage />)} />
                <Route path="/board" element={mine(<BoardPage />)} />
                <Route path="/watchlist" element={mine(<WatchlistPage />)} />
                <Route path="/jobs/:id/diff" element={mine(<DiffPage />)} />
                <Route path="*" element={<p className="muted">Page not found.</p>} />
              </Routes>
            </Suspense>
            </PageBoundary>
          </main>
        </AuthProvider>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
