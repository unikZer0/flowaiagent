import { Check, Clock, ExternalLink, FileText, Loader2, X } from "lucide-react";
import { APPROVAL_STATUS, StatusBadge } from "../../components/StatusBadge";
import { EmptyState, ErrorNotice, SkeletonApproval } from "../../components/StateViews";
import { documentLink } from "../../services/documentLink";
import type { Approval } from "../../types/api";
import { DepartmentTag } from "../departments/DepartmentTag";
import type { Department } from "../departments/departments";
import { useApprovals } from "./useApprovals";
import "./Approvals.css";

export function ApprovalsPage() {
  const m = useApprovals();
  return (
    <>
      <header className="page-head">
        <div>
          <h1>รออนุมัติ</h1>
          <p>ผู้ช่วยจะแก้เอกสารหลังคุณอนุมัติเท่านั้น</p>
        </div>
      </header>

      {m.loading ? (
        <SkeletonApproval />
      ) : m.error ? (
        <ErrorNotice message={m.error} onRetry={() => void m.reload()} />
      ) : (
        <div className="stack" style={{ gap: 36 }}>
          {m.pending.length === 0 ? (
            <EmptyState title="ไม่มีรายการรออนุมัติ">
              เมื่อผู้ช่วยต้องการแก้เอกสารของคุณ จะถามคุณที่นี่และใน LINE ก่อนเสมอ
            </EmptyState>
          ) : (
            m.pending.map((approval) => (
              <ApprovalCard
                key={approval.id}
                approval={approval}
                department={m.departmentFor(approval.agent_id)}
                busy={m.busyId === approval.id}
                error={m.errors[approval.id]}
                onDecide={(d) => void m.decide(approval, d)}
              />
            ))
          )}

          {m.past.length > 0 && (
            <section className="stack" style={{ gap: 12 }} aria-labelledby="past-title">
              <h2 id="past-title" className="section-title">
                ตอบแล้ว
              </h2>
              <ul className="card past-list">
                {m.past.map((a) => (
                  <li key={a.id}>
                    <FileText size={18} aria-hidden className="muted" />
                    <span className="past-title">{a.document?.title ?? a.action_type}</span>
                    <StatusBadge info={APPROVAL_STATUS[a.status]} />
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      )}
    </>
  );
}

interface ApprovalCardProps {
  approval: Approval;
  department?: Department;
  busy: boolean;
  error?: string;
  onDecide: (decision: "approve" | "reject") => void;
}

function ApprovalCard({ approval, department, busy, error, onDecide }: ApprovalCardProps) {
  const hoursLeft = Math.max(0, Math.round((Date.parse(approval.expires_at) - Date.now()) / 3_600_000));
  const changes = approval.changes ?? [];
  const docUrl = documentLink(approval.document?.url);
  return (
    <article className="card approval" aria-labelledby={`ap-${approval.id}`}>
      <header className="approval-head">
        <div className="stack" style={{ gap: 4 }}>
          {department && <DepartmentTag department={department} />}
          <span className="muted approval-kicker">อนุมัติการแก้ไขนี้ไหม?</span>
          <h2 id={`ap-${approval.id}`} className="approval-title">
            {approval.document?.title ?? "เอกสารของคุณ"}
          </h2>
          {approval.summary && <p className="approval-summary">{approval.summary}</p>}
        </div>
        <span className="badge badge-warning">
          <Clock size={15} aria-hidden />
          <span className="num">เหลือเวลาตอบ {hoursLeft} ชั่วโมง</span>
        </span>
      </header>

      {changes.length > 0 && (
        <ol className="changes">
          {changes.map((c, i) => (
            <li key={i} className="change">
              <span className="change-section">{c.section}</span>
              <div className="change-pair">
                <div className="change-before">
                  <span className="change-tag">ตอนนี้</span>
                  <p>{c.before}</p>
                </div>
                <div className="change-after">
                  <span className="change-tag">หลังแก้</span>
                  <p>{c.after}</p>
                </div>
              </div>
            </li>
          ))}
        </ol>
      )}

      {error && <ErrorNotice message={error} />}

      <footer className="approval-actions">
        <button type="button" className="btn btn-primary" disabled={busy} onClick={() => onDecide("approve")}>
          {busy ? <Loader2 size={18} className="spin" aria-hidden /> : <Check size={18} aria-hidden />}
          อนุมัติ{changes.length > 0 ? `ทั้ง ${changes.length} จุด` : "การแก้ไขนี้"}
        </button>
        <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => onDecide("reject")}>
          <X size={18} aria-hidden /> ไม่อนุมัติ
        </button>
        {docUrl && (
          <a className="btn btn-ghost" href={docUrl} target="_blank" rel="noreferrer">
            เปิดเอกสาร <ExternalLink size={16} aria-hidden />
          </a>
        )}
        <span className="muted approval-note">ถ้าไม่อนุมัติ เอกสารจะไม่ถูกแก้ไขเลย</span>
      </footer>
    </article>
  );
}
