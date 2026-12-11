import { useState } from "react";

export function ServiceStatus() {
  const [status, setStatus] = useState("");
  const [checking, setChecking] = useState(false);

  async function check() {
    setChecking(true);
    setStatus("Checking…");
    try {
      const response = await fetch("/healthz", { cache: "no-store" });
      setStatus(response.ok ? "Backend, PostgreSQL, and Redis are ready." : "The backend or its storage is unavailable.");
    } catch {
      setStatus("The backend could not be reached.");
    } finally {
      setChecking(false);
    }
  }

  return (
    <main>
      <h1>Flow AI Workforce</h1>
      <button type="button" disabled={checking} onClick={() => void check()}>
        Check service status
      </button>
      <p role="status">{status}</p>
    </main>
  );
}
