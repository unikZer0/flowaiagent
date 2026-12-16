import { CalendarClock } from "lucide-react";
import type { Task } from "../../types/api";
import { formatRunTime, scheduleFrequency } from "../routines/scheduleText";
import "../routines/Routines.css";

interface ScheduleCardProps {
  task: Task;
  busy: boolean;
  confirming: boolean;
  onConfirm: () => void;
}

export function ScheduleCard({ task, busy, confirming, onConfirm }: ScheduleCardProps) {
  const delay = task.delay_after_confirmation_seconds ?? 0;
  const time = task.next_run_at;
  return (
    <article className="card routine is-proposed chat-schedule" aria-label="รายละเอียดงานตั้งเวลา">
      <div className="routine-info">
        <span className="icon-chip"><CalendarClock size={20} aria-hidden /></span>
        <div className="stack" style={{ gap: 6, minWidth: 0 }}>
          <h3 className="routine-title">{task.title}</h3>
          {task.proposed_instructions && <p>{task.proposed_instructions}</p>}
          <p>{scheduleFrequency(task)} · {task.schedule.timezone}</p>
          {delay > 0 ? (
            <p>เริ่มหลังยืนยัน {delay % 60 === 0 ? `${delay / 60} นาที` : `${delay} วินาที`}</p>
          ) : time ? (
            <p>รอบถัดไป {formatRunTime(time, task.schedule.timezone)}</p>
          ) : null}
          {task.schedule.cron && <p className="muted">{task.schedule_text ?? task.schedule.cron}</p>}
        </div>
      </div>
      <div className="routine-actions">
        <button type="button" className="btn btn-primary btn-sm" disabled={busy} onClick={onConfirm}>
          {confirming ? "กำลังยืนยัน…" : "ยืนยันตารางงาน"}
        </button>
      </div>
    </article>
  );
}
