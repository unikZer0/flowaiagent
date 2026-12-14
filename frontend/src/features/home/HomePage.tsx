import type { ReactNode } from "react";
import { ArrowRight, Check, ExternalLink, MessageCircle, Plug, Repeat, ShieldCheck, X } from "lucide-react";
import { Link } from "react-router-dom";
import { EXECUTION_STATUS, StatusBadge } from "../../components/StatusBadge";
import { EmptyState, ErrorNotice, SkeletonJob } from "../../components/StateViews";
import { ThinkingDots } from "../../components/Thinking";
import { ToolIcon } from "../../components/ToolIcon";
import { documentLink } from "../../services/documentLink";
import type { Execution, ExecutionStep } from "../../types/api";
import { DepartmentFilter, DepartmentTag } from "../departments/DepartmentTag";
import type { Department } from "../departments/departments";
import { LinePreview } from "./LinePreview";
import { isActive, useHome } from "./useHome";
import "./Home.css";

const STEP_NAMES = {
  line: "เชื่อม LINE ของร้าน",
  phone: "ผูกมือถือของคุณ",
  google: "เชื่อม Google Drive",
  ai: "ใส่ AI Key ของคุณ",
} as const;

export function HomePage() {
  const m = useHome();
  const needsSetup = m.setupLoaded && m.setup.nextStep !== null;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>กิจกรรม</h1>
          <p>ดูว่าผู้ช่วยกำลังทำอะไร</p>
        </div>
      </header>

      {needsSetup && m.setup.nextStep && (
        <section className="card setup-card" aria-labelledby="setup-title">
          <span className="icon-chip">
            <Plug size={20} aria-hidden />
          </span>
          <div className="stack" style={{ gap: 4, flex: 1 }}>
            <h2 id="setup-title" className="section-title">
              เตรียมผู้ช่วยให้พร้อมใช้งาน
            </h2>
            <p className="muted">
              เสร็จแล้ว <span className="num">{m.setup.doneCount}</span> จาก <span className="num">{m.setup.total}</span> ขั้น
              ขั้นต่อไป: {STEP_NAMES[m.setup.nextStep]}
            </p>
            <div className="setup-bar" aria-hidden>
              <span style={{ width: `${(m.setup.doneCount / m.setup.total) * 100}%` }} />
            </div>
          </div>
          <Link to="/connections" className="btn btn-primary">
            ตั้งค่าต่อ <ArrowRight size={18} aria-hidden />
          </Link>
        </section>
      )}

      {m.demo && <DemoBar onRun={m.demo} />}

      {m.loading ? (
        <SkeletonJob />
      ) : m.error ? (
        <ErrorNotice message={m.error} onRetry={() => void m.reload()} />
      ) : !m.focus ? (
        <EmptyState title="ยังไม่มีงาน">
          เปิด LINE แล้วส่งข้อความหาบัญชีของร้าน เช่น “สรุปเอกสารในโฟลเดอร์โครงการให้หน่อย”
          งานจะขึ้นที่นี่ระหว่างที่ผู้ช่วยกำลังทำ
        </EmptyState>
      ) : (
        <div className="home-grid">
          <JobPanel
            execution={m.focus}
            department={m.departmentFor(m.focus)}
            live={m.isLive}
            preview={
              <LinePreview
                execution={m.focus}
                approval={m.approvalFor(m.focus)}
                routine={m.focus.status === "waiting_for_information" ? m.pendingRoutine : undefined}
              />
            }
          />
          <RecentList
            executions={m.executions}
            selectedId={m.selectedId}
            onSelect={m.select}
            departmentFor={m.departmentFor}
            filter={
              <DepartmentFilter departments={m.usedDepartments} value={m.departmentFilter} onChange={m.setDepartmentFilter} />
            }
          />
        </div>
      )}
    </>
  );
}

interface JobPanelProps {
  execution: Execution;
  department?: Department;
  live: boolean;
  preview: React.ReactNode;
}

function JobPanel({ execution, department, live, preview }: JobPanelProps) {
  const status = EXECUTION_STATUS[execution.status];
  const resultUrl = documentLink(execution.result?.url, execution.result_ref);
  const working = ["queued", "running", "verifying"].includes(execution.status);
  return (
    <section className="card job" aria-labelledby="job-title" aria-live="polite">
      <div className="job-main">
        <div className="job-head">
          <h2 id="job-title" className="job-kicker">
            {live ? "กำลังทำอยู่ตอนนี้" : "งานล่าสุด"}
            {working && <ThinkingDots />}
          </h2>
          <span className="job-badges">
            {department && <DepartmentTag department={department} />}
            <StatusBadge info={status} />
          </span>
        </div>
        <blockquote className="job-request">
          <span className="job-source">
            {execution.channel === "routine" ? (
              <>
                <Repeat size={16} aria-hidden /> จาก Brief
              </>
            ) : (
              <>
                <MessageCircle size={16} aria-hidden /> คุณสั่งใน LINE · <TimeAgo iso={execution.created_at} />
              </>
            )}
          </span>
          <p>{execution.request ?? "งานของผู้ช่วย"}</p>
        </blockquote>

        <ol className="job-steps">
          {(execution.steps ?? []).map((step) => (
            <StepRow key={step.id} step={step} />
          ))}
        </ol>

        {execution.status === "waiting_for_approval" && (
          <Link to="/approvals" className="btn btn-primary job-cta">
            <ShieldCheck size={18} aria-hidden /> ดูสิ่งที่จะแก้
          </Link>
        )}
        {execution.status === "waiting_for_information" && (
          <Link to="/brief" className="btn btn-primary job-cta">
            <Repeat size={18} aria-hidden /> ยืนยัน Brief
          </Link>
        )}
        {execution.status === "completed" && execution.result && (
          <ResultLink url={resultUrl}>
            <span className="icon-chip drive">
              <ToolIcon tool="docs" size={20} />
            </span>
            <span className="stack" style={{ gap: 2, minWidth: 0 }}>
              <strong>{execution.result.title}</strong>
              <span className="muted">Google Docs · บันทึกใน Drive ของคุณ</span>
            </span>
            {resultUrl && <ExternalLink size={18} aria-hidden style={{ marginLeft: "auto", flex: "none" }} />}
          </ResultLink>
        )}
      </div>
      <aside className="job-line" aria-label="ใน LINE">
        <span className="job-line-label">ใน LINE</span>
        {preview}
      </aside>
    </section>
  );
}

/** The finished document. A plain card when there is no real link to open. */
function ResultLink({ url, children }: { url?: string; children: ReactNode }) {
  if (!url) return <div className="result result-static">{children}</div>;
  return (
    <a className="result" href={url} target="_blank" rel="noreferrer">
      {children}
    </a>
  );
}

function StepRow({ step }: { step: ExecutionStep }) {
  const label = { done: "เสร็จแล้ว", current: "กำลังทำ", waiting: "ยังไม่เริ่ม", failed: "มีปัญหา" }[step.state];
  return (
    <li className={`job-step is-${step.state}`}>
      <span className="job-step-mark" aria-hidden>
        {step.state === "done" ? (
          <Check size={16} strokeWidth={2.5} />
        ) : step.state === "failed" ? (
          <X size={16} strokeWidth={2.5} />
        ) : (
          <ToolIcon tool={step.tool} size={16} />
        )}
      </span>
      <span className="stack" style={{ gap: 2 }}>
        <span className="job-step-label">
          {step.label}
          <span className="visually-hidden"> ({label})</span>
        </span>
        {step.detail && step.state !== "waiting" && <span className="job-step-detail">{step.detail}</span>}
      </span>
    </li>
  );
}

interface RecentListProps {
  executions: Execution[];
  selectedId: string | null;
  onSelect: (id: string) => void;
  departmentFor: (execution: Execution) => Department | undefined;
  filter: React.ReactNode;
}

function RecentList({ executions, selectedId, onSelect, departmentFor, filter }: RecentListProps) {
  return (
    <section className="recent" aria-labelledby="recent-title">
      <div className="recent-head">
        <h2 id="recent-title" className="section-title">
          ประวัติงาน
        </h2>
        {filter}
      </div>
      <ul className="card recent-list">
        {executions.map((e) => (
          <li key={e.id}>
            <button
              type="button"
              className="recent-row"
              aria-current={e.id === selectedId ? "true" : undefined}
              onClick={() => onSelect(e.id)}
            >
              <span className="recent-text">{e.request ?? "งาน"}</span>
              <span className="recent-meta">
                {departmentFor(e) && <DepartmentTag department={departmentFor(e)!} />}
                <StatusBadge info={EXECUTION_STATUS[e.status]} />
                <span className="muted num">{isActive(e) ? "ตอนนี้" : <TimeAgo iso={e.created_at} />}</span>
              </span>
            </button>
          </li>
        ))}
      </ul>
    </section>
  );
}

function TimeAgo({ iso }: { iso: string }) {
  const minutes = Math.max(0, Math.round((Date.now() - Date.parse(iso)) / 60000));
  const text =
    minutes < 1 ? "เมื่อสักครู่" : minutes < 60 ? `${minutes} นาทีที่แล้ว` : minutes < 1440 ? `${Math.round(minutes / 60)} ชม. ที่แล้ว` : `${Math.round(minutes / 1440)} วันที่แล้ว`;
  return <time dateTime={iso}>{text}</time>;
}

function DemoBar({ onRun }: { onRun: (kind: "report" | "routine" | "approval") => void }) {
  return (
    <div className="demo-bar" role="group" aria-label="เดโม: จำลองว่ามีข้อความ LINE เข้ามา">
      <span className="demo-flag">ข้อมูลตัวอย่าง</span>
      <button type="button" className="btn btn-secondary btn-sm" onClick={() => onRun("report")}>
        1 · ทำรายงานสรุป
      </button>
      <button type="button" className="btn btn-secondary btn-sm" onClick={() => onRun("routine")}>
        2 · ทุกวันจันทร์
      </button>
      <button type="button" className="btn btn-secondary btn-sm" onClick={() => onRun("approval")}>
        3 · ขออนุมัติก่อนแก้
      </button>
    </div>
  );
}
