import { Bot, Check, MessageCircle } from "lucide-react";
import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { EmptyState, ErrorNotice, SkeletonList } from "../../components/StateViews";
import { useResource } from "../../hooks/useResource";
import { ApiError } from "../../services/api/apiClient";
import { flowApi, usingMocks } from "../../services/api/flowApi";
import { deriveSetup } from "../connections/useConnections";
import { clearLineChallenge, pendingLineChallenge, rememberOwnerLinked } from "./lineChallenge";
import "./LineConnect.css";

/** Opened from the button the LINE bot sends after the owner types "connect". */
export function LineConnectPage() {
  const navigate = useNavigate();
  const [challenge] = useState(pendingLineChallenge);
  const agents = useResource(() => flowApi.listAgents());
  const connections = useResource(() => flowApi.listConnections());
  const active = (agents.data ?? []).filter((agent) => agent.active);
  const [picked, setPicked] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [expired, setExpired] = useState(false);
  const chosen = picked ?? active[0]?.id ?? null;

  async function link() {
    if (!challenge || !chosen) return;
    setBusy(true);
    setError(null);
    try {
      const line = deriveSetup(connections.data).line;
      if (line) rememberOwnerLinked(line.id);
      await flowApi.linkLineAccount(challenge, chosen);
      clearLineChallenge();
      if (usingMocks) setDone(true);
    } catch (err) {
      if (err instanceof ApiError && err.code === "LINE_LINK_EXPIRED") {
        clearLineChallenge();
        setExpired(true);
      } else {
        setError(err instanceof Error ? err.message : "ผูก LINE ไม่สำเร็จ ลองอีกครั้ง");
      }
    } finally {
      setBusy(false);
    }
  }

  if (done) {
    return (
      <section className="line-connect">
        <EmptyState
          title="ผูก LINE ของคุณแล้ว"
          action={
            <button type="button" className="btn btn-primary" onClick={() => navigate("/overview")}>
              ไปหน้าภาพรวม
            </button>
          }
        >
          สั่งงานผู้ช่วยในแชท LINE ได้เลย ถ้าต้องการยกเลิก พิมพ์ disconnect
        </EmptyState>
      </section>
    );
  }

  if (expired) {
    return (
      <section className="line-connect">
        <EmptyState title="ลิงก์นี้หมดอายุแล้ว" action={<Link className="btn btn-secondary" to="/connections">ไปหน้าการเชื่อมต่อ</Link>}>
          พิมพ์ connect ในแชท LINE ของร้านอีกครั้งเพื่อรับลิงก์ใหม่ ลิงก์ใช้ได้ 10 นาที
        </EmptyState>
      </section>
    );
  }

  if (!challenge) {
    return (
      <section className="line-connect">
        <EmptyState title="ไม่พบลิงก์สำหรับผูก LINE" action={<Link className="btn btn-secondary" to="/connections">ไปหน้าการเชื่อมต่อ</Link>}>
          พิมพ์ connect ในแชท LINE ของร้าน แล้วกดปุ่มในข้อความตอบกลับภายใน 10 นาที
        </EmptyState>
      </section>
    );
  }

  return (
    <section className="line-connect">
      <header className="line-connect-head">
        <span className="line-connect-icon" aria-hidden>
          <MessageCircle size={22} />
        </span>
        <div>
          <h1>ผูก LINE ของคุณกับผู้ช่วย</h1>
          <p className="muted">เลือกผู้ช่วยที่จะตอบเมื่อคุณสั่งงานในแชท LINE ของร้าน</p>
        </div>
      </header>

      {agents.loading ? (
        <SkeletonList rows={2} height={64} />
      ) : agents.error ? (
        <ErrorNotice message={agents.error} onRetry={() => void agents.reload()} />
      ) : active.length === 0 ? (
        <EmptyState title="ยังไม่มีผู้ช่วยที่เปิดใช้" action={<Link className="btn btn-primary" to="/assistants">เปิดผู้ช่วย</Link>}>
          เปิดผู้ช่วยสักตัวก่อน แล้วกดปุ่มในข้อความ LINE อีกครั้ง
        </EmptyState>
      ) : (
        <div className="stack" style={{ gap: 16 }}>
          <div className="line-connect-list" role="radiogroup" aria-label="เลือกผู้ช่วย">
            {active.map((agent) => (
              <button
                key={agent.id}
                type="button"
                role="radio"
                aria-checked={chosen === agent.id}
                className="line-connect-option"
                onClick={() => setPicked(agent.id)}
              >
                <Bot size={20} aria-hidden />
                <span>{agent.name}</span>
                {chosen === agent.id && <Check size={18} aria-hidden className="line-connect-check" />}
              </button>
            ))}
          </div>
          {error && <ErrorNotice message={error} />}
          <button type="button" className="btn btn-primary" disabled={busy || !chosen} onClick={() => void link()}>
            {busy ? "กำลังพาไป LINE…" : "ผูก LINE"}
          </button>
          <p className="hint muted">ระบบจะพาไปยืนยันใน LINE แล้วกลับเข้าแชทเอง</p>
        </div>
      )}
    </section>
  );
}
