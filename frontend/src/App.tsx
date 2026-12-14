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
import { ServiceStatus } from "./features/status/ServiceStatus";

/** The backend returns from Google sign-in to "/?google=connected|failed"; show that on the connections page. */
function RootRedirect() {
  const google = new URLSearchParams(useLocation().search).get("google");
  return <Navigate to={google ? `/connections?google=${encodeURIComponent(google)}` : "/chat"} replace />;
}

function AppRoutes() {
  const { signedIn } = useSession();
  if (!signedIn) return <SignInPage />;
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<RootRedirect />} />
        <Route path="chat" element={<ChatPage />} />
        <Route path="overview" element={<OverviewPage />} />
        <Route path="activity" element={<HomePage />} />
        <Route path="approvals" element={<ApprovalsPage />} />
        <Route path="brief" element={<RoutinesPage />} />
        <Route path="assistants" element={<AssistantsPage />} />
        <Route path="connections" element={<ConnectionsPage />} />
        <Route path="status" element={<ServiceStatus />} />
        <Route path="*" element={<Navigate to="/chat" replace />} />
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
