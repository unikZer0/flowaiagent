import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import {
  ArrowUp,
  CalendarClock,
  Check,
  Copy,
  ExternalLink,
  FileSearch2,
  ListChecks,
  Pencil,
  Workflow,
} from "lucide-react";
import { Link, useOutletContext } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { EXECUTION_STATUS, StatusBadge } from "../../components/StatusBadge";
import { Thinking } from "../../components/Thinking";
import { ToolIcon } from "../../components/ToolIcon";
import { documentLink } from "../../services/documentLink";
import type { Execution, Task } from "../../types/api";
import { ReplyText } from "./ReplyText";
import { ChatApproval } from "./ChatApproval";
import { ScheduleCard } from "./ScheduleCard";
import { isWorking, type useChat } from "./useChat";
import "./Chat.css";

const SUGGESTIONS = [
  { text: "สรุปเอกสารโครงการใน Google Drive", Icon: FileSearch2 },
  { text: "มีเรื่องอะไรในเอกสารที่ต้องตัดสินใจบ้าง?", Icon: ListChecks },
  { text: "ตั้งงานสรุปเอกสารทุกวันจันทร์ 8 โมง", Icon: CalendarClock },
];

export function ChatPage() {
  const m = useOutletContext<ReturnType<typeof useChat>>();
  const thread = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const [copyNotice, setCopyNotice] = useState<{ id: string; ok: boolean }>();
  const hasMessages = m.messages.length > 0;
  const { activeAgents, selectedAgent, sending, draft } = m;
  const waiting = sending || Object.values(m.executions).some((execution) =>
    execution.agent_id === selectedAgent?.id && isWorking(execution) && !m.lost[execution.id],
  );

  // Keep the newest progress in view as steps arrive.
  useEffect(() => {
    const scroller = thread.current;
    if (scroller) scroller.scrollTop = scroller.scrollHeight;
  }, [m.messages, m.executions, sending]);

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!waiting) void m.send();
  }

  async function copyPrompt(id: string, text: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopyNotice({ id, ok: true });
    } catch {
      setCopyNotice({ id, ok: false });
    }
  }

  function editPrompt(text: string) {
    m.setDraft(text);
    inputRef.current?.focus();
  }

  return (
    <section className={`chat-page${hasMessages ? " has-messages" : ""}`}>
      {hasMessages ? (
        <div ref={thread} className="chat-thread" role="log" aria-label="บทสนทนา" aria-live="polite">
          {m.messages.map((message) =>
            message.role === "user" ? (
              <article key={message.id} className="chat-message is-user">
                <div className="chat-message-content">
                  <p>{message.text}</p>
                </div>
                <div className="chat-message-actions">
                  <button type="button" title="Copy prompt" aria-label="Copy prompt" onClick={() => void copyPrompt(message.id, message.text)}>
                    <Copy size={16} aria-hidden />
                  </button>
                  <button type="button" title="Edit prompt" aria-label="Edit prompt" onClick={() => editPrompt(message.text)}>
                    <Pencil size={16} aria-hidden />
                  </button>
                  {copyNotice?.id === message.id && (
                    <span role="status">{copyNotice.ok ? "Copied" : "Could not copy"}</span>
                  )}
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
                  </div>
                ) : (
                  <FlowReply
                    execution={m.executions[message.executionId]}
                    confirmingTask={m.confirmingTask}
                    onConfirmSchedule={m.confirmSchedule}
                    onExecutionUpdate={m.updateExecution}
                  />
                )}
              </FlowMessage>
            ),
          )}
          {sending && (
            <FlowMessage working>
              <Thinking />
            </FlowMessage>
          )}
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
              if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault();
                if (!waiting) void m.send();
              }
            }}
            placeholder="พิมพ์คำถามหรือสิ่งที่อยากให้ช่วยทำ…"
            aria-label="พิมพ์คำถามหรือคำสั่งงาน"
            disabled={activeAgents.length === 0}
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
            <button type="submit" className="chat-send" disabled={!draft.trim() || waiting || !selectedAgent} aria-label="ส่งข้อความ">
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
interface FlowReplyProps {
  execution?: Execution;
  confirmingTask?: string;
  onConfirmSchedule: (execution: Execution, task: Task) => Promise<void>;
  onExecutionUpdate: (execution: Execution) => void;
}

function FlowReply({ execution, confirmingTask, onConfirmSchedule, onExecutionUpdate }: FlowReplyProps) {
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
      {execution.reply && !execution.schedule_proposal && <ReplyText text={execution.reply} />}
      {execution.status === "completed" && (
        <>
          {!execution.reply && <p>เสร็จแล้ว{execution.result ? " สรุปไว้ใน Google Docs ให้แล้ว" : ""}</p>}
          {(execution.result || url) &&
            (url ? (
              <a className="chat-result" href={url} target="_blank" rel="noreferrer">
                <ToolIcon tool="docs" size={18} />
                <strong>{execution.result?.title ?? "เปิดผลลัพธ์"}</strong>
                <ExternalLink size={16} aria-hidden />
              </a>
            ) : (
              <span className="chat-result">
                <ToolIcon tool="docs" size={18} />
                <strong>{execution.result?.title}</strong>
              </span>
            ))}
        </>
      )}
      {execution.status === "waiting_for_approval" && (
        <ChatApproval execution={execution} onUpdate={onExecutionUpdate} />
      )}
      {execution.status === "waiting_for_information" && execution.schedule_proposal && (
        <ScheduleCard
          task={execution.schedule_proposal}
          busy={!!confirmingTask}
          confirming={confirmingTask === execution.schedule_proposal.id}
          onConfirm={() => {
            const task = execution.schedule_proposal;
            if (task) void onConfirmSchedule(execution, task);
          }}
        />
      )}
      {["failed", "cancelled", "needs_reconciliation"].includes(execution.status) && (
        <div className="chat-execution">
          <StatusBadge info={EXECUTION_STATUS[execution.status]} />
        </div>
      )}
    </div>
  );
}
