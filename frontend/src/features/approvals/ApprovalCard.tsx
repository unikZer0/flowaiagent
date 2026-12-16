import { Check, Clock, ExternalLink, Loader2, X } from "lucide-react";
import { ErrorNotice } from "../../components/StateViews";
import { documentLink } from "../../services/documentLink";
import type { Approval } from "../../types/api";
import { DepartmentTag } from "../departments/DepartmentTag";
import type { Department } from "../departments/departments";
import "./Approvals.css";

interface ApprovalCardProps {
  approval: Approval;
  department?: Department;
  busy: boolean;
  error?: string;
  onDecide: (decision: "approve" | "reject") => void;
}

export function ApprovalCard({ approval, department, busy, error, onDecide }: ApprovalCardProps) {
  const hoursLeft = Math.max(0, Math.round((Date.parse(approval.expires_at) - Date.now()) / 3_600_000));
  const changes = approval.changes ?? [];
  const docUrl = documentLink(approval.document?.url);
  const email = approval.gmail_message;
  const event = approval.calendar_event;
  const odoo = approval.odoo_task_change;
  const canApprove = changes.length > 0 || !!email || !!event || !!odoo;
  const title = odoo ? "Review Odoo task" : email ? "ตรวจอีเมลก่อนส่ง" : event ? "ตรวจนัดหมายก่อนสร้าง" : approval.document?.title ?? "ตรวจรายละเอียดก่อนอนุมัติ";
  return (
    <article className="card approval" aria-labelledby={`ap-${approval.id}`}>
      <header className="approval-head">
        <div className="stack" style={{ gap: 4 }}>
          {department && <DepartmentTag department={department} />}
          <h2 id={`ap-${approval.id}`} className="approval-title">
            {title}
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

      {email && (
        <div className="change">
          <p><strong>ถึง</strong> {email.to.join(", ")}</p>
          <p><strong>หัวข้อ</strong> {email.subject}</p>
          <p className="chat-reply-text">{email.body}</p>
        </div>
      )}
      {event && (
        <div className="change">
          <p><strong>{event.title}</strong></p>
          <p>เริ่ม {new Date(event.start).toLocaleString("th-TH", { timeZone: event.timezone })}</p>
          <p>สิ้นสุด {new Date(event.end).toLocaleString("th-TH", { timeZone: event.timezone })} ({event.timezone})</p>
          <p>{event.guests?.length ? `ส่งคำเชิญให้ ${event.guests.join(", ")}` : "ไม่มีผู้ได้รับคำเชิญ"}</p>
        </div>
      )}
      {odoo && (
        <div className="change">
          <p>{odoo.action === "create" ? `Create task in project #${odoo.project_id}` : `Update task #${odoo.record_id} - ${odoo.previous_name}`}</p>
          {odoo.name && <p>New name {odoo.name}</p>}
          {odoo.stage_id && <p>New stage #{odoo.stage_id}</p>}
        </div>
      )}
      {!canApprove && <p role="status">ยังโหลดรายละเอียดไม่ได้ กรุณารอแล้วตรวจอีกครั้ง</p>}
      {error && <ErrorNotice message={error} />}

      <footer className="approval-actions">
        <button type="button" className="btn btn-primary" disabled={busy || !canApprove} onClick={() => onDecide("approve")}>
          {busy ? <Loader2 size={18} className="spin" aria-hidden /> : <Check size={18} aria-hidden />}
          {odoo ? "Approve Odoo change" : email ? "อนุมัติและส่งอีเมล" : event ? "อนุมัติและสร้างนัดหมาย" : "อนุมัติการแก้ไข"}
        </button>
        <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => onDecide("reject")}>
          <X size={18} aria-hidden /> ไม่อนุมัติ
        </button>
        {docUrl && (
          <a className="btn btn-ghost" href={docUrl} target="_blank" rel="noreferrer">
            เปิดเอกสาร <ExternalLink size={16} aria-hidden />
          </a>
        )}
      </footer>
    </article>
  );
}
