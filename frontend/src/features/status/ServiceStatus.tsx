import { useState } from "react";

export function ServiceStatus() {
  const [status, setStatus] = useState("");
  const [checking, setChecking] = useState(false);

  async function check() {
    setChecking(true);
    setStatus("กำลังตรวจสอบ…");
    try {
      const response = await fetch("/healthz", { cache: "no-store" });
      setStatus(response.ok ? "ระบบ Backend, PostgreSQL และ Redis พร้อมใช้งาน" : "ระบบ Backend หรือฐานข้อมูลยังไม่พร้อมใช้งาน");
    } catch {
      setStatus("เชื่อมต่อระบบ Backend ไม่ได้");
    } finally {
      setChecking(false);
    }
  }

  return (
    <main>
      <h1>Flow AI Agent</h1>
      <button type="button" disabled={checking} onClick={() => void check()}>
        ตรวจสอบสถานะระบบ
      </button>
      <p role="status">{status}</p>
    </main>
  );
}
