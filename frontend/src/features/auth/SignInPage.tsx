import { AlertCircle, Loader2, Info } from "lucide-react";
import { Link } from "react-router-dom";
import { GoogleIcon, LineIcon } from "../../components/BrandIcons";
import { FlowMark } from "../../components/FlowMark";
import { usingMocks } from "../../services/api/flowApi";
import { useSignIn } from "./useSignIn";
import "./SignInPage.css";

export function SignInPage() {
  const m = useSignIn();
  return (
    <main className="signin">
      <div className="signin-welcome">
        <Link to="/" className="brand signin-home" aria-label="Flow AI Agent หน้าแรก">
          <span className="brand-mark">
            <FlowMark size={21} />
          </span>
          <span className="brand-text">
            Flow AI Agent<small className="brand-sub">POWERED BY AA&amp;CC</small>
          </span>
        </Link>
        <div className="signin-welcome-copy">
          <h1>งานธุรกิจ<br />จัดการได้ง่ายขึ้น</h1>
          <p>สั่งงานผ่าน LINE หรือแชต แล้วติดตามงานและผลลัพธ์ได้จากที่เดียว</p>
        </div>
      </div>

      <section className="signin-panel card" aria-labelledby="signin-title">
        <div className="signin-panel-heading">
          <h2 id="signin-title">เข้าสู่ระบบ</h2>
        </div>
        {m.expiredNotice && (
          <div className="notice notice-info" role="status">
            <AlertCircle size={18} aria-hidden />
            ระบบออกจากระบบให้เพื่อความปลอดภัย กรุณาเข้าสู่ระบบอีกครั้ง
          </div>
        )}

        {m.social === "returning" ? (
          <div className="notice notice-info" role="status">
            <Loader2 size={18} className="spin" aria-hidden />
            กำลังเข้าสู่ระบบ…
          </div>
        ) : (
          <div className="signin-social">
            <button type="button" className="btn-social is-line" disabled={m.social !== null} onClick={() => void m.startSocial("line")}>
              {m.social === "line" ? <Loader2 size={20} className="spin" aria-hidden /> : <LineIcon />}
              เข้าสู่ระบบด้วย LINE
            </button>
            <button type="button" className="btn-social is-google" disabled={m.social !== null} onClick={() => void m.startSocial("google")}>
              {m.social === "google" ? <Loader2 size={20} className="spin" aria-hidden /> : <GoogleIcon />}
              เข้าสู่ระบบด้วย Google
            </button>
          </div>
        )}

        <p className="signin-divider">
          <span>หรือใช้อีเมล</span>
        </p>

        <form className="stack" style={{ gap: 16 }} onSubmit={m.submit} noValidate>
          <div className="field">
            <label htmlFor="email">อีเมล</label>
            <input
              id="email"
              className="input"
              type="email"
              autoComplete="username"
              value={m.email}
              onChange={(e) => m.setEmail(e.target.value)}
              aria-invalid={m.error ? true : undefined}
            />
          </div>
          <div className="field">
            <label htmlFor="password">รหัสผ่าน</label>
            <input
              id="password"
              className="input"
              type="password"
              autoComplete="current-password"
              value={m.password}
              onChange={(e) => m.setPassword(e.target.value)}
              aria-invalid={m.error ? true : undefined}
            />
          </div>
          {m.error && (
            <div className="notice notice-danger" role="alert">
              <AlertCircle size={18} aria-hidden />
              {m.error}
            </div>
          )}
          <button type="submit" className="btn btn-primary" disabled={m.submitting}>
            {m.submitting && <Loader2 size={18} className="spin" aria-hidden />}
            {m.submitting ? "กำลังเข้าสู่ระบบ…" : "เข้าสู่ระบบ"}
          </button>
        </form>
        {usingMocks && (
          <div className="signin-demo-note" role="note">
            <Info size={17} aria-hidden />
            <span>โหมดตัวอย่าง: ใช้อีเมลและรหัสผ่านใดก็ได้</span>
          </div>
        )}
      </section>
    </main>
  );
}
