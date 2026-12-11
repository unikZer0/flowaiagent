import { AlertCircle, RotateCw } from "lucide-react";
import type { ReactNode } from "react";

interface ErrorNoticeProps {
  message: string;
  onRetry?: () => void;
}

export function ErrorNotice({ message, onRetry }: ErrorNoticeProps) {
  return (
    <div className="notice notice-danger" role="alert">
      <AlertCircle size={18} aria-hidden />
      <div className="stack" style={{ gap: 8 }}>
        <span>{message}</span>
        {onRetry && (
          <button type="button" className="btn btn-danger btn-sm" style={{ width: "fit-content" }} onClick={onRetry}>
            <RotateCw size={15} aria-hidden /> ลองอีกครั้ง
          </button>
        )}
      </div>
    </div>
  );
}

function Bone({ w, h = 12, round }: { w: string | number; h?: number; round?: boolean }) {
  return <span className="skeleton" style={{ width: w, height: h, borderRadius: round ? 999 : 6 }} />;
}

interface SkeletonListProps {
  rows?: number;
  /** Minimum row height, so the placeholder matches the real card. */
  height?: number;
}

/** Placeholder rows shaped like the app's cards: icon, title, one line of detail, and a status pill. */
export function SkeletonList({ rows = 3, height = 72 }: SkeletonListProps) {
  return (
    <div className="stack skeleton-list" style={{ gap: 12 }} aria-busy="true" aria-label="กำลังโหลด">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="card skeleton-row" style={{ minHeight: height }}>
          <span className="skeleton skeleton-icon" />
          <span className="skeleton-lines">
            <Bone w={`${46 - (i % 3) * 8}%`} h={14} />
            <Bone w={`${78 - (i % 2) * 14}%`} />
          </span>
          <Bone w={72} h={24} round />
        </div>
      ))}
    </div>
  );
}

/** Placeholder for the Activity page: the job card with its step timeline and the LINE preview. */
export function SkeletonJob() {
  return (
    <div className="stack skeleton-list" style={{ gap: 24 }} aria-busy="true" aria-label="กำลังโหลด">
      <div className="card skeleton-job">
        <div className="stack" style={{ gap: 18, flex: 1 }}>
          <span className="row" style={{ justifyContent: "space-between" }}>
            <Bone w={120} h={20} />
            <Bone w={84} h={26} round />
          </span>
          <Bone w="100%" h={64} />
          {[62, 48, 70, 40].map((w, i) => (
            <span key={i} className="row" style={{ gap: 14 }}>
              <span className="skeleton skeleton-dot" />
              <Bone w={`${w}%`} h={14} />
            </span>
          ))}
        </div>
        <span className="skeleton skeleton-phone" />
      </div>
      <SkeletonList rows={2} height={56} />
    </div>
  );
}

/** Placeholder for an approval: title, then before/after pairs. */
export function SkeletonApproval() {
  return (
    <div className="card skeleton-approval" aria-busy="true" aria-label="กำลังโหลด">
      <Bone w={140} h={12} />
      <Bone w={220} h={22} />
      {[0, 1].map((i) => (
        <span key={i} className="skeleton-pair">
          <span className="skeleton" style={{ height: 72 }} />
          <span className="skeleton" style={{ height: 72 }} />
        </span>
      ))}
      <span className="row" style={{ gap: 10 }}>
        <Bone w={150} h={40} round />
        <Bone w={110} h={40} round />
      </span>
    </div>
  );
}

interface EmptyStateProps {
  title: string;
  children: ReactNode;
  action?: ReactNode;
}

export function EmptyState({ title, children, action }: EmptyStateProps) {
  return (
    <div className="card empty">
      <h3>{title}</h3>
      <p>{children}</p>
      {action}
    </div>
  );
}
