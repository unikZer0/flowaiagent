import { CalendarClock, Check, Loader2, Pause, Play, Timer, Trash2 } from "lucide-react";
import { useState } from "react";
import { EmptyState, ErrorNotice, SkeletonList } from "../../components/StateViews";
import { EXECUTION_STATUS, StatusBadge } from "../../components/StatusBadge";
import type { Task } from "../../types/api";
import { DepartmentTag } from "../departments/DepartmentTag";
import type { Department } from "../departments/departments";
import { useRoutines } from "./useRoutines";
import { RoutineResult } from "./RoutineResult";
import { formatRunTime, scheduleFrequency } from "./scheduleText";
import "./Routines.css";

export function RoutinesPage() {
  const m = useRoutines();
  return (
    <>
      <header className="page-head">
        <div>
          <h1>Brief</h1>
          <p>งานที่ผู้ช่วยทำให้ตามเวลา · เพิ่มได้โดยบอกใน LINE</p>
        </div>
      </header>

      {m.loading ? (
        <SkeletonList rows={2} height={96} />
      ) : m.error ? (
        <ErrorNotice message={m.error} onRetry={() => void m.reload()} />
      ) : (
        <div className="stack" style={{ gap: 32 }}>
          {m.toConfirm.length > 0 && (
            <section className="stack" style={{ gap: 12 }} aria-labelledby="confirm-title">
              <h2 id="confirm-title" className="section-title">
                รอคุณยืนยัน
              </h2>
              {m.toConfirm.map((task) => (
                <article key={task.id} className="card routine is-proposed">
                  <RoutineInfo task={task} department={m.departmentFor(task.agent_id)} />
                  <div className="routine-actions">
                    <button
                      type="button"
                      className="btn btn-primary"
                      disabled={m.busy !== null}
                      onClick={() => void m.transition(task, "confirm")}
                    >
                      {m.busy === `${task.id}:confirm` ? <Loader2 size={18} className="spin" aria-hidden /> : <Check size={18} aria-hidden />}
                      ตั้งเลย
                    </button>
                    <button
                      type="button"
                      className="btn btn-secondary"
                      disabled={m.busy !== null}
                      onClick={() => void m.transition(task, "cancel")}
                    >
                      ไว้ก่อน
                    </button>
                  </div>
                  {m.errors[task.id] && <ErrorNotice message={m.errors[task.id]} />}
                </article>
              ))}
            </section>
          )}

          <section className="stack" style={{ gap: 12 }} aria-labelledby="routines-title">
            <h2 id="routines-title" className="section-title">
              Brief ของคุณ
            </h2>
            {m.routines.length === 0 ? (
              <EmptyState title="ยังไม่มี Brief">
                บอกผู้ช่วยใน LINE ว่าจะให้ทำอะไรและเมื่อไร ผู้ช่วยจะเสนอ Brief มาให้ คุณยืนยันได้ที่นี่หรือใน
                LINE
              </EmptyState>
            ) : (
              m.routines.map((task) => (
                <article key={task.id} className={`card routine${task.status === "paused" ? " is-paused" : ""}`}>
                  <RoutineInfo task={task} department={m.departmentFor(task.agent_id)} />
                  <div className="routine-actions">
                    {task.status === "active" && task.next_run_at ? (
                      <button type="button" className="btn btn-secondary btn-sm" disabled={m.busy !== null} onClick={() => void m.transition(task, "pause")}>
                        <Pause size={16} aria-hidden /> หยุดชั่วคราว
                      </button>
                    ) : task.status === "paused" && (
                      <button type="button" className="btn btn-secondary btn-sm" disabled={m.busy !== null} onClick={() => void m.transition(task, "resume")}>
                        <Play size={16} aria-hidden /> เปิดใช้อีกครั้ง
                      </button>
                    )}
                    {task.status === "active" && task.next_run_at && (
                      <button type="button" className="btn btn-secondary btn-sm" disabled={m.busy !== null} onClick={() => void m.testRun(task)}>
                        {m.busy === `${task.id}:test` ? <Loader2 size={16} className="spin" aria-hidden /> : <Timer size={16} aria-hidden />}
                        ทดลองรันในอีก 1 นาที
                      </button>
                    )}
                    {(task.next_run_at || task.status === "paused") && (
                      <button type="button" className="btn btn-ghost btn-sm" disabled={m.busy !== null} onClick={() => void m.transition(task, "cancel")}>
                        <Trash2 size={16} aria-hidden /> ยกเลิกตารางงาน
                      </button>
                    )}
                  </div>
                  {m.testRuns[task.id] && (
                    <p className="notice notice-info" role="status">
                      <Timer size={18} aria-hidden /> ทดลองรันจะเริ่มเวลา {formatRunTime(m.testRuns[task.id], task.schedule.timezone)}
                      ดูได้ที่หน้าหลัก
                    </p>
                  )}
                  {m.errors[task.id] && <ErrorNotice message={m.errors[task.id]} />}
                </article>
              ))
            )}
          </section>
        </div>
      )}
    </>
  );
}

function RoutineInfo({ task, department }: { task: Task; department?: Department }) {
  const [open, setOpen] = useState(false);
  const lastRun = task.last_run;
  return (
    <div className="routine-info">
      <span className="icon-chip">
        <CalendarClock size={20} aria-hidden />
      </span>
      <div className="stack" style={{ gap: 4, minWidth: 0 }}>
        {department && <DepartmentTag department={department} />}
        <h3 className="routine-title">{task.title}</h3>
        <p className="routine-when">{scheduleFrequency(task)} · {task.schedule.timezone}</p>
        {(task.schedule_text || task.schedule.cron) && <p>{task.schedule_text ?? task.schedule.cron}</p>}
        <p className="muted">
          {task.status === "pending_confirmation"
            ? "รอยืนยันก่อนเริ่มงาน"
            : task.status === "paused"
              ? "หยุดไว้ชั่วคราว จะไม่ทำงานจนกว่าคุณจะเปิดอีกครั้ง"
              : task.next_run_at
                ? `ครั้งต่อไป ${formatRunTime(task.next_run_at, task.schedule.timezone)}`
                : "ไม่มีรอบถัดไป"}
        </p>
        {lastRun && (
          <>
            <p>รอบล่าสุด {formatRunTime(lastRun.at, task.schedule.timezone)} {" "}
              <StatusBadge info={EXECUTION_STATUS[lastRun.status]} />
            </p>
            {lastRun.execution_id && (
              <button type="button" className="btn btn-secondary btn-sm" aria-expanded={open} onClick={() => setOpen(!open)}>
                {open ? "ซ่อนผลล่าสุด" : "ดูผลล่าสุด"}
              </button>
            )}
            {open && lastRun.execution_id && <RoutineResult key={lastRun.execution_id} executionId={lastRun.execution_id} />}
          </>
        )}
      </div>
      <span className={`badge ${task.status === "active" ? "badge-success" : task.status === "paused" ? "badge-neutral" : "badge-warning"}`}>
        {task.status === "active" ? (task.next_run_at ? "เปิดอยู่" : "ไม่มีรอบถัดไป") : task.status === "paused" ? "หยุดชั่วคราว" : "รอคุณยืนยัน"}
      </span>
    </div>
  );
}
