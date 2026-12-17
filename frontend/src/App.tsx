import { BrowserRouter, Navigate, Route, Routes, useLocation } from "react-router-dom";
import { ApprovalsPage } from "./features/approvals/ApprovalsPage";
import { AssistantsPage } from "./features/assistants/AssistantsPage";
import { SessionProvider, useSession } from "./features/auth/SessionProvider";
import { SignInPage } from "./features/auth/SignInPage";
import { LandingPage } from "./features/landing/LandingPage";
import { LegalPage } from "./features/landing/LegalPage";
import { ConnectionsPage } from "./features/connections/ConnectionsPage";
import { ChatPage } from "./features/chat/ChatPage";
import { OverviewPage } from "./features/overview/OverviewPage";
import { RoutinesPage } from "./features/routines/RoutinesPage";
import { AppShell } from "./features/shell/AppShell";
import { OnboardingPage } from "./features/onboarding/OnboardingPage";
import { deriveSetup, googleReturnPath } from "./features/connections/useConnections";
import { useResource } from "./hooks/useResource";
import { flowApi } from "./services/api/flowApi";
import { ServiceStatus } from "./features/status/ServiceStatus";
import { LineConnectPage } from "./features/lineConnect/LineConnectPage";
import { captureLineChallenge, pendingLineChallenge } from "./features/lineConnect/lineChallenge";

captureLineChallenge();

/**
 * Where "/" goes. Back from Google ("/?google=connected|cancelled") returns to the page that started it;
 * A pending "connect" link from the LINE bot goes to the LINE linking page;
 * otherwise owners who haven't finished setup start the guided setup, everyone else sees the overview.
 */
function Landing() {
  const google = new URLSearchParams(useLocation().search).get("google");
  const connections = useResource(() => flowApi.listConnections());
  if (pendingLineChallenge()) return <Navigate to="/line-connect" replace />;
  if (google) return <Navigate to={`${googleReturnPath()}?google=${encodeURIComponent(google)}`} replace />;
  if (connections.loading) return null;
  const setupDone = !connections.error && deriveSetup(connections.data).ready;
  return <Navigate to={setupDone ? "/overview" : "/start"} replace />;
}

/**
 * Signed out: "/" is the public landing page and every other path signs in.
 * A Google/LINE sign-in returning to "/?login=…" or a pending LINE link still needs the sign-in page.
 */
function SignedOutRoutes() {
  const { pathname, search } = useLocation();
  const returningFromSignIn = new URLSearchParams(search).has("login");
  if (pathname === "/" && !returningFromSignIn && !pendingLineChallenge()) return <LandingPage />;
  return <SignInPage />;
}

function AppRoutes() {
  const { signedIn } = useSession();
  const { pathname } = useLocation();
  const publicPath = pathname.replace(/\/+$/, "");
  if (publicPath === "/privacy") return <LegalPage page="privacy" />;
  if (publicPath === "/terms") return <LegalPage page="terms" />;
  if (!signedIn) return <SignedOutRoutes />;
  return (
    <Routes>
      <Route path="start" element={<OnboardingPage />} />
      <Route element={<AppShell />}>
        <Route index element={<Landing />} />
        <Route path="chat" element={<ChatPage />} />
        <Route path="overview" element={<OverviewPage />} />
        <Route path="approvals" element={<ApprovalsPage />} />
        <Route path="brief" element={<RoutinesPage />} />
        <Route path="assistants" element={<AssistantsPage />} />
        <Route path="connections" element={<ConnectionsPage />} />
        <Route path="line-connect" element={<LineConnectPage />} />
        <Route path="status" element={<ServiceStatus />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}

export function App() {
  return (
    <SessionProvider>
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </SessionProvider>
  );
}
