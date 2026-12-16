import { type FormEvent, useEffect, useRef, useState } from "react";
import { ApiError } from "../../services/api/apiClient";
import { flowApi, type SocialProvider } from "../../services/api/flowApi";
import { useSession } from "./SessionProvider";

/** Thai message for ?login=<provider>_<reason> coming back from the backend. */
function socialError(login: string): string {
  const name = login.startsWith("line") ? "LINE" : "Google";
  if (login.endsWith("_unavailable")) return `ยังเข้าสู่ระบบด้วย ${name} ไม่ได้ ใช้อีเมลไปก่อน`;
  if (login === "google_workspace_failed") return "บัญชี Google นี้ยังไม่ได้รับสิทธิ์ใช้งาน ลองบัญชีอื่น";
  return `เข้าสู่ระบบด้วย ${name} ไม่สำเร็จ ลองอีกครั้ง`;
}

export function useSignIn() {
  const { signIn, signInWithProvider, expiredNotice } = useSession();
  const [social, setSocial] = useState<SocialProvider | "returning" | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Back from Google/LINE: "?login=google" means a ticket is waiting; "?login=google_failed" etc. explain why not.
  const handledReturn = useRef(false);
  useEffect(() => {
    if (handledReturn.current) return;
    handledReturn.current = true;
    const login = new URLSearchParams(window.location.search).get("login");
    if (!login) return;
    window.history.replaceState(null, "", window.location.pathname + window.location.hash);
    if (login === "google" || login === "line") {
      setSocial("returning");
      signInWithProvider(login)
        .catch(() => setError("เข้าสู่ระบบไม่สำเร็จ ลองอีกครั้ง"))
        .finally(() => setSocial(null));
      return;
    }
    setError(socialError(login));
  }, [signInWithProvider]);

  function startSocial(provider: SocialProvider) {
    setError(null);
    setSocial(provider);
    flowApi.startSocialLogin(provider);
  }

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

  return {
    email,
    setEmail,
    password,
    setPassword,
    submitting,
    error,
    submit,
    expiredNotice,
    social,
    startSocial,
  };
}
