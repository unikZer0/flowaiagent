import { ArrowLeft, ArrowRight, Check, Loader2, MessageCircle } from "lucide-react";
import { Link } from "react-router-dom";
import { FlowMark } from "../../components/FlowMark";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { ConnectionSteps, GoogleResultNotice } from "../connections/ConnectionsPage";
import { DEPARTMENTS } from "../departments/departments";
import { STEP_LABELS, useOnboarding } from "./useOnboarding";
import "../connections/Connections.css";
import "./Onboarding.css";

export function OnboardingPage() {
  const m = useOnboarding();

  return (
    <div className="onb">
      <header className="onb-top">
        <span className="brand">
          <span className="brand-mark">
            <FlowMark size={19} />
          </span>
          <span className="brand-text">
            Flow AI Agent<small className="brand-sub">POWERED BY AA&amp;CC</small>
          </span>
        </span>
        <Link to="/overview" className="btn btn-ghost btn-sm">
          ข้ามไปก่อน
        </Link>
      </header>

      <main className="onb-main">
        <ol className="onb-progress" aria-label="ขั้นตอน">
          {STEP_LABELS.map((label, i) => (
            <li key={label} className={i < m.step ? "is-done" : i === m.step ? "is-current" : ""} aria-current={i === m.step ? "step" : undefined}>
              <span className="onb-dot">{i < m.step ? <Check size={14} aria-hidden /> : i + 1}</span>
              {label}
            </li>
          ))}
        </ol>

        {m.step === 0 && (
          <section className="onb-panel page-enter" aria-labelledby="onb-pick">
            <h1 id="onb-pick">อยากให้ผู้ช่วยช่วยเรื่องไหน?</h1>
            <p className="onb-sub">เลือกได้หลายแผนก เปลี่ยนทีหลังได้</p>
            <div className="onb-depts">
              {DEPARTMENTS.map((d) => {
                const on = m.picked.includes(d.id);
                return (
                  <button key={d.id} type="button" className="onb-dept" aria-pressed={on} onClick={() => m.togglePick(d.id)}>
                    <span className="onb-dept-icon">
                      <d.Icon size={22} aria-hidden />
                    </span>
                    <strong>{d.label}</strong>
                    <small>{d.summary}</small>
                    <span className="onb-check" aria-hidden>
                      {on && <Check size={14} />}
                    </span>
                  </button>
                );
              })}
            </div>
            <div className="onb-actions">
              <button type="button" className="btn btn-primary" disabled={m.picked.length === 0} onClick={() => m.setStep(1)}>
                ถัดไป <ArrowRight size={18} aria-hidden />
              </button>
            </div>
          </section>
        )}

        {m.step === 1 && (
          <section className="onb-panel page-enter" aria-labelledby="onb-connect">
            <h1 id="onb-connect">เชื่อมร้านของคุณ</h1>
            <p className="onb-sub">
              เสร็จแล้ว {m.connections.setup.doneCount} จาก {m.connections.setup.total}
            </p>
            {m.connections.loading ? (
              <SkeletonList rows={4} height={84} />
            ) : (
              <div className="stack" style={{ gap: 16 }}>
                <GoogleResultNotice result={m.connections.googleResult} />
                <ConnectionSteps model={m.connections} />
              </div>
            )}
            <div className="onb-actions">
              <button type="button" className="btn btn-ghost" onClick={() => m.setStep(0)}>
                <ArrowLeft size={18} aria-hidden /> ย้อนกลับ
              </button>
              <button type="button" className={`btn ${m.setupDone ? "btn-primary" : "btn-secondary"}`} onClick={() => void m.finish()}>
                {m.setupDone ? "ถัดไป" : "ไว้ทำทีหลัง"} <ArrowRight size={18} aria-hidden />
              </button>
            </div>
          </section>
        )}

        {m.step === 2 && (
          <section className="onb-panel onb-done page-enter" aria-labelledby="onb-ready">
            {m.finishing ? (
              <p className="onb-sub">
                <Loader2 size={18} className="spin" aria-hidden /> กำลังเปิดผู้ช่วย…
              </p>
            ) : (
              <>
                <span className="onb-done-mark" aria-hidden>
                  <Check size={30} />
                </span>
                <h1 id="onb-ready">{m.aiReady ? "พร้อมแล้ว!" : "เกือบพร้อมแล้ว"}</h1>
                {m.finishError && <ErrorNotice message={m.finishError} />}
                {m.aiReady ? (
                  <div className="onb-try">
                    <span className="onb-sub">ลองพิมพ์ใน LINE ว่า</span>
                    <p>
                      <MessageCircle size={18} aria-hidden /> “{m.tryThis}”
                    </p>
                  </div>
                ) : (
                  <p className="onb-sub">ใส่ AI Key ที่หน้าการเชื่อมต่อ แล้วผู้ช่วยจะเริ่มทำงาน</p>
                )}
                <div className="onb-actions is-center">
                  {!m.aiReady && (
                    <Link to="/connections" className="btn btn-secondary">
                      ไปที่การเชื่อมต่อ
                    </Link>
                  )}
                  <Link to="/overview" className="btn btn-primary">
                    ไปที่ภาพรวม <ArrowRight size={18} aria-hidden />
                  </Link>
                </div>
              </>
            )}
          </section>
        )}
      </main>
    </div>
  );
}
