import { ErrorNotice, SkeletonApproval } from "../../components/StateViews";
import type { Execution } from "../../types/api";
import { ApprovalCard } from "../approvals/ApprovalCard";
import { useChatApproval } from "./useChatApproval";

interface ChatApprovalProps {
  execution: Execution;
  onUpdate: (updated: Execution) => void;
}

export function ChatApproval({ execution, onUpdate }: ChatApprovalProps) {
  const approval = useChatApproval(execution, onUpdate);
  if (approval.loading) return <SkeletonApproval />;
  if (approval.loadError || !approval.approval) {
    return <ErrorNotice message={approval.loadError ?? "โหลดรายละเอียดการอนุมัติไม่ได้"} onRetry={() => void approval.reload()} />;
  }
  if (approval.approval.status === "expired") return <p role="status">คำขออนุมัติหมดอายุแล้ว</p>;
  if (approval.approval.status !== "pending") return <p role="status">บันทึกคำตอบแล้ว</p>;
  return (
    <ApprovalCard
      approval={approval.approval}
      busy={approval.busy}
      error={approval.decisionError}
      onDecide={(decision) => void approval.decide(decision)}
    />
  );
}
