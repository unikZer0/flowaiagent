import { useEffect, useRef, type FormEvent, type ReactNode } from "react";
import {
  ArrowRight,
  ArrowUp,
  CalendarClock,
  Check,
  ExternalLink,
  FileSearch2,
  ListChecks,
  Workflow,
} from "lucide-react";
import { Link } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { EXECUTION_STATUS, StatusBadge } from "../../components/StatusBadge";
import { Thinking } from "../../components/Thinking";
import { ToolIcon } from "../../components/ToolIcon";
import { documentLink } from "../../services/documentLink";
import type { Execution } from "../../types/api";
import { isWorking, useChat } from "./useChat";
import "./Chat.css";

const SUGGESTIONS = [
  { text: "สรุปเอกสารโครงการใน Google Drive", Icon: FileSearch2 },
  { text: "มีเรื่องอะไรในเอกสารที่ต้องตัดสินใจบ้าง?", Icon: ListChecks },
  { text: "ตั้งงานสรุปเอกสารทุกวันจันทร์ 8 โมง", Icon: CalendarClock },
];

export function ChatPage() {
  const m = useChat();
  const threadEnd = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const hasMessages = m.messages.length > 0;
  const { activeAgents, selectedAgent, sending, draft } = m;

  // Keep the newest progress in view as steps arrive.
  useEffect(() => {
    threadEnd.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [m.messages, m.executions, sending]);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void m.send();
  }

  return (
    <section className={`chat-page${hasMessages ? " has-messages" : ""}`}>
      {hasMessages ? (
        <div className="chat-thread" role="log" aria-label="บทสนทนา" aria-live="polite">
          {m.messages.map((message) =>
            message.role === "user" ? (
              <article key={message.id} className="chat-message is-user">
                <div className="chat-message-content">
                  <p>{message.text}</p>
                </div>
              </article>
            ) : (
              <FlowMessage
                key={message.id}
                working={
                  "executionId" in message && !m.lost[message.executionId] && isWorking(m.executions[message.executionId])
                }
              >
                {"error" in message ? (
                  <ErrorNotice message={message.error} />
                ) : m.lost[message.executionId] && isWorking(m.executions[message.executionId]) ? (
                  <div className="chat-reply">
                    <p className="muted">ผู้ช่วยยังทำงานต่ออยู่ แต่หน้านี้ติดตามไม่ได้แล้ว</p>
                    <Link to="/activity">ดูที่หน้ากิจกรรม</Link>
                  </div>
                ) : (
                  <FlowReply execution={m.executions[message.executionId]} />
                )}
              </FlowMessage>
            ),
          )}
          {sending && (
            <FlowMessage working>
              <Thinking />
            </FlowMessage>
          )}
          <div ref={threadEnd} />
        </div>
      ) : (
        <div className="chat-welcome">
          <h1>วันนี้อยากจัดการงานอะไร?</h1>
          <p>ถาม สั่งงาน หรือมอบหมายงานให้ธุรกิจของคุณ</p>
        </div>
      )}

      {!hasMessages && m.loadingAgents ? (
        <div className="chat-agent-loading"><SkeletonList rows={1} height={48} /></div>
      ) : null}

      {!hasMessages && !m.loadingAgents && activeAgents.length === 0 && (
        <p className="chat-no-agent">ยังไม่มี Agent ที่เปิดใช้งาน · <Link to="/assistants">ไปจัดการ Agent</Link></p>
      )}

      <div className="chat-compose-wrap">
        {m.error && <ErrorNotice message={m.error} />}
        {m.agentsError && <ErrorNotice message={m.agentsError} onRetry={() => void m.reloadAgents()} />}
        <form className="chat-composer" onSubmit={submit}>
          <textarea
            ref={inputRef}
            rows={1}
            maxLength={20000}
            value={draft}
            onChange={(event) => m.setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                void m.send();
              }
            }}
            placeholder="พิมพ์คำถามหรือสิ่งที่อยากให้ช่วยทำ…"
            aria-label="พิมพ์คำถามหรือคำสั่งงาน"
            disabled={sending || activeAgents.length === 0}
          />
          <div className="chat-composer-foot">
            <span className="chat-agent-select-wrap">
              <Workflow size={16} aria-hidden />
              <select
                aria-label="เลือก Agent"
                value={selectedAgent?.id ?? ""}
                onChange={(event) => m.selectAgent(event.target.value)}
                disabled={activeAgents.length === 0}
              >
                {activeAgents.length === 0 ? <option value="">ยังไม่มี Agent</option> : null}
                {activeAgents.map((agent) => <option key={agent.id} value={agent.id}>{agent.name}</option>)}
              </select>
            </span>
            <button type="submit" className="chat-send" disabled={!draft.trim() || sending || !selectedAgent} aria-label="ส่งข้อความ">
              <ArrowUp size={21} strokeWidth={2.2} aria-hidden />
            </button>
          </div>
        </form>

        {!hasMessages && (
          <>
            <div className="chat-suggestions" aria-label="ลองเริ่มจากคำสั่งเหล่านี้">
              {SUGGESTIONS.map(({ text, Icon }) => (
                <button key={text} type="button" onClick={() => { m.setDraft(text); inputRef.current?.focus(); }}>
                  <Icon size={17} aria-hidden />
                  <span>{text}</span>
                </button>
              ))}
            </div>
          </>
        )}
      </div>
    </section>
  );
}

function FlowMessage({ working, children }: { working: boolean; children: ReactNode }) {
  return (
    <article className="chat-message is-flow">
      <span className={`chat-avatar${working ? " is-thinking" : ""}`} aria-hidden>
        <Workflow size={17} />
      </span>
      <div className="chat-message-content">{children}</div>
    </article>
  );
}

/** What the assistant is doing, then what it produced. */
function FlowReply({ execution }: { execution?: Execution }) {
  const steps = execution?.steps ?? [];
  const done = steps.filter((step) => step.state === "done");
  const trail = done.length > 0 && (
    <ul className="chat-trail" aria-label="ขั้นตอนที่ทำแล้ว">
      {done.map((step) => (
        <li key={step.id}>
          <span className="chat-trail-mark" aria-hidden>
            <Check size={12} strokeWidth={3} />
          </span>
          <ToolIcon tool={step.tool} size={15} />
          <span>
            {step.label}
            {step.detail && <span className="muted"> · {step.detail}</span>}
          </span>
        </li>
      ))}
    </ul>
  );

  if (!execution || isWorking(execution)) {
    const current = steps.find((step) => step.state === "current");
    return (
      <div className="chat-reply">
        {trail}
        <Thinking label={current?.label} />
      </div>
    );
  }

  const url = documentLink(execution.result?.url, execution.result_ref);
  return (
    <div className="chat-reply">
      {trail}
      {execution.reply && <p className="chat-reply-text">{execution.reply}</p>}
      {execution.status === "completed" && (
        <>
          {!execution.reply && <p>เสร็จแล้ว{execution.result ? " สรุปไว้ใน Google Docs ให้แล้ว" : ""}</p>}
          {execution.result &&
            (url ? (
              <a className="chat-result" href={url} target="_blank" rel="noreferrer">
                <ToolIcon tool="docs" size={18} />
                <strong>{execution.result.title}</strong>
                <ExternalLink size={16} aria-hidden />
              </a>
            ) : (
              <span className="chat-result">
                <ToolIcon tool="docs" size={18} />
                <strong>{execution.result.title}</strong>
              </span>
            ))}
        </>
      )}
      {execution.status === "waiting_for_approval" && (
        <>
          <p>เตรียมการแก้ไขไว้แล้ว จะแก้เอกสารหลังคุณอนุมัติเท่านั้น</p>
          <Link className="btn btn-primary btn-sm" to="/approvals">
            ดูสิ่งที่จะแก้ <ArrowRight size={16} aria-hidden />
          </Link>
        </>
      )}
      {execution.status === "waiting_for_information" && (
        <>
          <p>
            {execution.schedule_proposal
              ? `ผู้ช่วยเสนองานตั้งเวลา "${execution.schedule_proposal.title}" รอให้คุณยืนยัน`
              : "ผู้ช่วยรอให้คุณยืนยันก่อนเริ่ม"}
          </p>
          <Link className="btn btn-primary btn-sm" to="/brief">
            ไปยืนยัน <ArrowRight size={16} aria-hidden />
          </Link>
        </>
      )}
      {["failed", "cancelled", "needs_reconciliation"].includes(execution.status) && (
        <div className="chat-execution">
          <StatusBadge info={EXECUTION_STATUS[execution.status]} />
          <Link to="/activity">ดูรายละเอียด</Link>
        </div>
      )}
    </div>
  );
}
