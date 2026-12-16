import {
  AlertTriangle,
  CheckCircle2,
  CircleDashed,
  CircleSlash,
  Clock,
  HelpCircle,
  Loader2,
  type LucideIcon,
  ShieldCheck,
  XCircle,
} from "lucide-react";
import type { ApprovalStatus, ExecutionStatus } from "../types/api";

type Tone = "neutral" | "info" | "success" | "warning" | "danger";

interface StatusInfo {
  label: string;
  tone: Tone;
  Icon: LucideIcon;
  spin?: boolean;
}

export const EXECUTION_STATUS: Record<ExecutionStatus, StatusInfo> = {
  queued: { label: "กำลังจะเริ่ม", tone: "neutral", Icon: Clock },
  running: { label: "กำลังทำ", tone: "info", Icon: Loader2, spin: true },
  waiting_for_information: { label: "รอคำตอบจากคุณ", tone: "warning", Icon: HelpCircle },
  waiting_for_approval: { label: "รอคุณอนุมัติ", tone: "warning", Icon: ShieldCheck },
  verifying: { label: "กำลังตรวจผล", tone: "info", Icon: Loader2, spin: true },
  completed: { label: "เสร็จแล้ว", tone: "success", Icon: CheckCircle2 },
  failed: { label: "ทำไม่สำเร็จ", tone: "danger", Icon: XCircle },
  cancelled: { label: "หยุดแล้ว", tone: "neutral", Icon: CircleSlash },
  needs_reconciliation: { label: "ต้องตรวจสอบ", tone: "danger", Icon: AlertTriangle },
};

export const APPROVAL_STATUS: Record<ApprovalStatus, StatusInfo> = {
  pending: { label: "รอคุณอนุมัติ", tone: "warning", Icon: ShieldCheck },
  approved: { label: "อนุมัติแล้ว", tone: "success", Icon: CheckCircle2 },
  consumed: { label: "อนุมัติและแก้เสร็จแล้ว", tone: "success", Icon: CheckCircle2 },
  rejected: { label: "ไม่อนุมัติ", tone: "neutral", Icon: CircleSlash },
  expired: { label: "หมดเวลา", tone: "neutral", Icon: CircleDashed },
};

interface StatusBadgeProps {
  info: StatusInfo;
}

export function StatusBadge({ info }: StatusBadgeProps) {
  const { Icon } = info;
  return (
    <span className={`badge badge-${info.tone}`}>
      <Icon size={15} strokeWidth={2} className={info.spin ? "spin" : undefined} aria-hidden />
      {info.label}
    </span>
  );
}
