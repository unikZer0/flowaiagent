import { FileText } from "lucide-react";
import { APPROVAL_STATUS, StatusBadge } from "../../components/StatusBadge";
import { EmptyState, ErrorNotice, SkeletonApproval } from "../../components/StateViews";
import { ApprovalCard } from "./ApprovalCard";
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

