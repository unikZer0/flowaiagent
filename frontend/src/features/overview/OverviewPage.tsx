import { ArrowRight, Bot, CalendarClock, ExternalLink, FileText, MessageCircle, Plug, ShieldCheck, Zap, type LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { EXECUTION_STATUS, StatusBadge } from "../../components/StatusBadge";
import { DepartmentTag } from "../departments/DepartmentTag";
import { isActive } from "../home/useHome";
import { useOverview } from "./useOverview";
import "./Overview.css";

const relativeTime = new Intl.RelativeTimeFormat("th-TH", { numeric: "always" });

function timeAgo(iso: string) {
  const minutes = Math.max(0, Math.round((Date.now() - Date.parse(iso)) / 60000));
  if (minutes < 1) return "เมื่อสักครู่";
  if (!Number.isFinite(minutes)) return "";
  if (minutes < 60) return relativeTime.format(-minutes, "minute");
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return relativeTime.format(-hours, "hour");
  return relativeTime.format(-Math.floor(hours / 24), "day");
}

export function OverviewPage() {
  const m = useOverview();

  return (
    <>
      <header className="page-head ov-header">
        <div>
          <h1>ภาพรวม</h1>
          {m.shopName && <p>{m.shopName}</p>}
        </div>
        <Link to="/chat" className="btn btn-primary ov-cta">
          <MessageCircle size={18} aria-hidden />
          สั่งงานผู้ช่วย
        </Link>
      </header>

      {m.loading ? (
        <SkeletonList rows={3} height={96} />
      ) : m.error ? (
        <ErrorNotice message={m.error} onRetry={m.reload} />
      ) : (
        <div className="ov-grid">
          <section className="ov-metrics" aria-label="ตัวเลขสรุป">
            <Metric to="/assistants" Icon={Bot} label="ผู้ช่วยที่เปิดใช้" value={m.metrics.activeAgents} of={m.metrics.totalAgents} />
            <Metric
              to="/connections"
              Icon={Plug}
              label="การเชื่อมต่อ"
              value={m.metrics.setupDone}
              of={m.metrics.setupTotal}
              note={m.setupComplete ? "ครบแล้ว" : !m.setupReady ? "ยังตั้งค่าไม่ครบ" : m.lineMissing ? "ยังไม่ได้เชื่อม LINE" : "ยังไม่ได้ผูกมือถือ"}
              warn={!m.setupReady}
            />
            <Metric
              to="/approvals"
              Icon={ShieldCheck}
              label="รออนุมัติ"
              value={m.metrics.pendingApprovals}
              note={m.metrics.pendingApprovals === 0 ? "ไม่มีเรื่องค้าง" : undefined}
              warn={m.metrics.pendingApprovals > 0}
            />
            <Metric to="/activity" Icon={Zap} label="งานวันนี้" value={m.metrics.jobsToday} />
          </section>

          <section className="card card-pad ov-brief" aria-labelledby="brief-title">
            <div className="ov-section-head">
              <h2 id="brief-title" className="section-title">
                <CalendarClock size={18} aria-hidden /> Brief ล่าสุด
              </h2>
              <Link to="/brief" className="ov-more">
                ดู Brief ทั้งหมด <ArrowRight size={15} aria-hidden />
              </Link>
            </div>
            {m.latestBrief ? (
              <div className="ov-brief-body">
                <p className="muted ov-brief-meta">
                  <span>{timeAgo(m.latestBrief.created_at)}</span>
                  {m.briefDepartment && <DepartmentTag department={m.briefDepartment} />}
                </p>
                <h3 className="ov-brief-title">{m.latestBrief.result?.title ?? m.briefTask?.title ?? "สรุปงานตามเวลา"}</h3>
                {m.briefPoints.length > 0 && (
                  <ul className="ov-brief-points">
                    {m.briefPoints.map((point) => (
                      <li key={point}>{point}</li>
                    ))}
                  </ul>
                )}
                {m.briefUrl ? (
                  <a className="btn btn-secondary btn-sm" href={m.briefUrl} target="_blank" rel="noreferrer">
                    <FileText size={16} aria-hidden /> เปิดเอกสาร <ExternalLink size={14} aria-hidden />
                  </a>
                ) : (
                  <Link to="/activity" className="ov-more">ดูกิจกรรม <ArrowRight size={15} aria-hidden /></Link>
                )}
              </div>
            ) : (
              <div className="ov-brief-empty">
                <h3>ยังไม่มีผล Brief</h3>
                <p className="muted">
                  บอกผู้ช่วยใน LINE เช่น “ทุกเช้า 8 โมง สรุปยอดขายเมื่อวานให้หน่อย”
                </p>
              </div>
            )}
            {(m.nextBriefTime || m.briefsToConfirm > 0) && (
              <p className="ov-brief-next">
                {m.nextBriefTime && <span>ครั้งถัดไป {m.nextBriefTime} น.</span>}
                {m.briefsToConfirm > 0 && (
                  <Link to="/brief" className="ov-pill-warn">
                    รอคุณยืนยัน {m.briefsToConfirm} รายการ
                  </Link>
                )}
              </p>
            )}
          </section>

          <section className="card card-pad ov-agents" aria-labelledby="agents-title">
            <div className="ov-section-head">
              <h2 id="agents-title" className="section-title">
                AI ของฉัน
              </h2>
              <Link to="/assistants" className="ov-more">
                จัดการ <ArrowRight size={15} aria-hidden />
              </Link>
            </div>
            {m.activeAgents.length === 0 ? (
              <p className="muted">ยังไม่ได้เปิดผู้ช่วย</p>
            ) : (
              <ul className="ov-agent-list">
                {m.activeAgents.map((a) => {
                  const dept = m.departmentFor(a.id);
                  const Icon = dept?.Icon ?? Bot;
                  return (
                    <li key={a.id}>
                      <span className="ov-agent-icon" aria-hidden>
                        <Icon size={18} />
                      </span>
                      <span className="ov-agent-name">{a.name}</span>
                      <span className="ov-on">เปิดใช้อยู่</span>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>

          <section className="card card-pad ov-recent" aria-labelledby="ov-recent-title">
            <div className="ov-section-head">
              <h2 id="ov-recent-title" className="section-title">
                งานล่าสุด
              </h2>
              <Link to="/activity" className="ov-more">
                ดูทั้งหมด <ArrowRight size={15} aria-hidden />
              </Link>
            </div>
            {m.recent.length === 0 ? (
              <p className="muted">ยังไม่มีงาน</p>
            ) : (
              <ul className="ov-recent-list">
                {m.recent.map((e) => (
                  <li key={e.id} className="ov-recent-row">
                    <span className="ov-recent-text">{e.request ?? e.result?.title ?? "งานของผู้ช่วย"}</span>
                    <span className="ov-recent-meta">
                      <StatusBadge info={EXECUTION_STATUS[e.status]} />
                      <span className="muted num">{isActive(e) ? "ตอนนี้" : timeAgo(e.created_at)}</span>
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      )}
    </>
  );
}

interface MetricProps {
  to: string;
  Icon: LucideIcon;
  label: string;
  value: number;
  of?: number;
  note?: ReactNode;
  warn?: boolean;
}

function Metric({ to, Icon, label, value, of, note, warn }: MetricProps) {
  return (
    <Link to={to} className={`card ov-metric${warn ? " is-warn" : ""}`}>
      <span className="ov-metric-label">
        <Icon size={17} aria-hidden /> {label}
      </span>
      <span className="ov-metric-value num">
        {value}
        {of !== undefined && <small> / {of}</small>}
      </span>
      {note && <span className="ov-metric-note">{note}</span>}
    </Link>
  );
}
