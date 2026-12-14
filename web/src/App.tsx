import { Loader2 } from 'lucide-react'
import { Navigate, Outlet, Route, Routes, useLocation } from 'react-router'

import { usePrefs, useSession } from './api/hooks'
import { AppShell } from './components/AppShell'
import { Late } from './components/Loading'
import { Admin } from './pages/Admin'
import { InboxPage } from './pages/Inbox'
import { AutomationPage } from './pages/Automation'
import { CaseEditor } from './pages/CaseEditor'
import { OverviewPage } from './pages/Overview'
import { Cases } from './pages/Cases'
import { SearchPage } from './pages/Search'
import { Login } from './pages/Login'
import { Projects } from './pages/Projects'
import { ProjectSettings } from './pages/ProjectSettings'
import { RunPage } from './pages/RunPage'
import { Runs } from './pages/Runs'
import { DefinitionsPage } from './pages/Definitions'
import { SharedSteps } from './pages/SharedSteps'
import { SharedStepEditor } from './pages/SharedStepEditor'
import { Help } from './pages/Help'
import { UserSettings } from './pages/UserSettings'

export default function App() {
  const session = useSession()
  usePrefs()
  // A fast start shows nothing; a slow one shows a small spinner after 0.3 s.
  if (session.isPending)
    return (
      <FullPage>
        <Late>
          <Loader2 role="status" aria-label="Loading" className="size-5 animate-spin text-muted-foreground motion-reduce:animate-none" />
        </Late>
      </FullPage>
    )
  if (session.isError)
    return <FullPage>testgem cannot reach its server. Check that the server runs, then reload.</FullPage>

  return (
    <Routes>
      <Route path="/login" element={<Login />} />
      <Route element={<SignedIn />}>
        <Route path="/" element={<Projects />} />
        <Route path="/admin" element={<Navigate to="/admin/ai" replace />} />
        <Route path="/admin/:tab" element={<Admin />} />
        <Route path="/p/:key/inbox" element={<InboxPage />} />
        <Route path="/p/:key" element={<OverviewPage />} />
        <Route path="/p/:key/cases" element={<Cases />} />
        <Route path="/p/:key/search" element={<SearchPage />} />
        <Route path="/p/:key/cases/new" element={<CaseEditor />} />
        <Route path="/p/:key/cases/:number" element={<CaseEditor />} />
        <Route path="/p/:key/runs" element={<Runs />} />
        <Route path="/p/:key/runs/:number" element={<RunPage />} />
        <Route path="/p/:key/automation" element={<AutomationPage />} />
        <Route path="/settings" element={<UserSettings />} />
        <Route path="/help" element={<Help />} />
        <Route path="/help/:topic" element={<Help />} />
        <Route path="/p/:key/shared" element={<SharedSteps />} />
        <Route path="/p/:key/shared/:number" element={<SharedStepEditor />} />
        <Route path="/p/:key/definitions" element={<DefinitionsPage />} />
        <Route path="/p/:key/settings" element={<ProjectSettings />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}

/** Sends a person who is not signed in to the sign-in page. */
function SignedIn() {
  const { data } = useSession()
  const location = useLocation()
  if (!data?.user) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  )
}

function FullPage({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-screen items-center justify-center p-6 text-sm text-muted-foreground">
      {children}
    </div>
  )
}
