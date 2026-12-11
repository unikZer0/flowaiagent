import { createRoot } from "react-dom/client";
import { ServiceStatus } from "./features/status/ServiceStatus";

createRoot(document.getElementById("root")!).render(<ServiceStatus />);
