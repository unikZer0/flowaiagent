import { type FormEvent, useState } from "react";
import { ApiError } from "../../services/api/apiClient";
import { type DemoPreset, getDemoPreset, setDemoPreset } from "../../services/api/mockStore";
import { useSession } from "./SessionProvider";

export function useSignIn() {
  const { signIn, expiredNotice } = useSession();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setError(null);
    if (!email.trim() || !password) {
      setError("กรุณากรอกอีเมลและรหัสผ่าน");
      return;
    }
    setSubmitting(true);
    try {
      await signIn(email.trim(), password);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setError("อีเมลหรือรหัสผ่านไม่ถูกต้อง ลองตรวจแล้วกรอกใหม่อีกครั้ง");
      } else if (err instanceof ApiError && err.status === 429) {
        setError("ลองหลายครั้งเกินไป รอสักครู่แล้วลองใหม่");
      } else {
        setError(err instanceof Error ? err.message : "เข้าสู่ระบบไม่สำเร็จ ลองอีกครั้ง");
      }
    } finally {
      setSubmitting(false);
    }
  }

  // Demo data is built when the app loads, so switching the starting point reloads the page.
  const preset = getDemoPreset();
  function choosePreset(next: DemoPreset) {
    if (next === preset) return;
    setDemoPreset(next);
    window.location.reload();
  }

  return { email, setEmail, password, setPassword, submitting, error, submit, expiredNotice, preset, choosePreset };
}
