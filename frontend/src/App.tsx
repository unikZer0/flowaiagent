import { BrowserRouter, Navigate, Route, Routes, useLocation } from "react-router-dom";
import { ApprovalsPage } from "./features/approvals/ApprovalsPage";
import { AssistantsPage } from "./features/assistants/AssistantsPage";
import { SessionProvider, useSession } from "./features/auth/SessionProvider";
import { SignInPage } from "./features/auth/SignInPage";
import { ConnectionsPage } from "./features/connections/ConnectionsPage";
import { ChatPage } from "./features/chat/ChatPage";
import { HomePage } from "./features/home/HomePage";
import { OverviewPage } from "./features/overview/OverviewPage";
import { RoutinesPage } from "./features/routines/RoutinesPage";
import { AppShell } from "./features/shell/AppShell";
import { OnboardingPage } from "./features/onboarding/OnboardingPage";
import { deriveSetup, googleReturnPath } from "./features/connections/useConnections";
import { useResource } from "./hooks/useResource";
import { flowApi } from "./services/api/flowApi";
import { ServiceStatus } from "./features/status/ServiceStatus";

/**
 * Where "/" goes. Back from Google ("/?google=connected|cancelled") returns to the page that started it;
 * otherwise owners who haven't finished setup start the guided setup, everyone else sees the overview.
 */
function Landing() {
  const google = new URLSearchParams(useLocation().search).get("google");
  const connections = useResource(() => flowApi.listConnections());
  if (google) return <Navigate to={`${googleReturnPath()}?google=${encodeURIComponent(google)}`} replace />;
  if (connections.loading) return null;
  const setupDone = !connections.error && deriveSetup(connections.data).ready;
  return <Navigate to={setupDone ? "/overview" : "/start"} replace />;
}

function AppRoutes() {
  const { signedIn } = useSession();
  if (!signedIn) return <SignInPage />;
  return (
    <Routes>
      <Route path="start" element={<OnboardingPage />} />
      <Route element={<AppShell />}>
        <Route index element={<Landing />} />
        <Route path="chat" element={<ChatPage />} />
        <Route path="overview" element={<OverviewPage />} />
        <Route path="activity" element={<HomePage />} />
        <Route path="approvals" element={<ApprovalsPage />} />
        <Route path="brief" element={<RoutinesPage />} />
        <Route path="assistants" element={<AssistantsPage />} />
        <Route path="connections" element={<ConnectionsPage />} />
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
