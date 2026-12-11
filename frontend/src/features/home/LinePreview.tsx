import { Bot, FileText } from "lucide-react";
import type { Approval, Execution, Task } from "../../types/api";

interface LinePreviewProps {
  execution: Execution;
  approval?: Approval;
  routine?: Task;
}

/** How the owner sees this job in their LINE chat. Mirrors the LINE messages the backend sends. */
export function LinePreview({ execution, approval, routine }: LinePreviewProps) {
  return (
    <figure className="line-phone" aria-label="สิ่งที่คุณเห็นใน LINE">
      <figcaption className="line-top">
        <span className="line-avatar">
          <Bot size={16} aria-hidden />
        </span>
        Flow AI
      </figcaption>
      <div className="line-chat">
        {execution.request && execution.channel !== "routine" && (
          <p className="bubble bubble-me">{execution.request}</p>
        )}
        <AssistantMessage execution={execution} approval={approval} routine={routine} />
      </div>
    </figure>
  );
}

function AssistantMessage({ execution, approval, routine }: LinePreviewProps) {
  switch (execution.status) {
    case "queued":
    case "running":
    case "verifying":
      return <p className="bubble">รับทราบครับ กำลังทำให้อยู่ เสร็จแล้วจะส่งผลกลับมาที่นี่</p>;
    case "waiting_for_approval":
      return (
        <div className="flex-card">
          <div className="flex-head warn">อนุมัติการแก้ไขนี้ไหม?</div>
          <div className="flex-body">
            <strong>{approval?.document?.title ?? "เอกสารของคุณ"}</strong>
            <span>{approval?.summary ?? "ขออนุญาตแก้ไขเอกสารนี้"}</span>
          </div>
          <div className="flex-actions">
            <span className="flex-btn primary">อนุมัติ</span>
            <span className="flex-btn">ไม่อนุมัติ</span>
            <span className="flex-link">ดูรายละเอียด</span>
          </div>
        </div>
      );
    case "waiting_for_information":
      return (
        <div className="flex-card">
          <div className="flex-head">ตั้ง Brief นี้ไหม?</div>
          <div className="flex-body">
            <strong>{routine?.title ?? "Brief ใหม่"}</strong>
            <span>{routine?.schedule_text ?? "ตามเวลาที่ตั้ง"}</span>
          </div>
          <div className="flex-actions">
            <span className="flex-btn primary">ตั้งเลย</span>
            <span className="flex-btn">ไว้ก่อน</span>
          </div>
        </div>
      );
    case "completed":
      return execution.result ? (
        <div className="flex-card">
          <div className="flex-head ok">เสร็จแล้ว</div>
          <div className="flex-body">
            <span className="flex-doc">
              <FileText size={18} aria-hidden />
              <strong>{execution.result.title}</strong>
            </span>
            <span>บันทึกไว้ใน Google Drive ของคุณแล้ว</span>
          </div>
          <div className="flex-actions">
            <span className="flex-btn primary">เปิดเอกสาร</span>
          </div>
        </div>
      ) : (
        <p className="bubble">เรียบร้อยครับ {execution.steps?.at(-1)?.detail ?? ""}</p>
      );
    case "failed":
    case "needs_reconciliation": {
      const failed = execution.steps?.find((s) => s.state === "failed");
      return <p className="bubble">ขออภัย ทำไม่สำเร็จ {failed?.detail ?? "กรุณาลองอีกครั้ง"}</p>;
    }
    case "cancelled":
      return <p className="bubble">หยุดแล้วครับ ไม่มีอะไรถูกแก้ไข</p>;
  }
}
