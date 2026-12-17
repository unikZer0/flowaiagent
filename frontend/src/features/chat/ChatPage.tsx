import { useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import {
  Activity,
  ArrowUpRight,
  ArrowUp,
  CalendarClock,
  Check,
  Copy,
  ExternalLink,
  FileSearch2,
  ChevronDown,
  ListChecks,
  Pencil,
  RotateCcw,
  type LucideIcon,
} from "lucide-react";
import { Link, useOutletContext } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { EXECUTION_STATUS, StatusBadge } from "../../components/StatusBadge";
import { Thinking } from "../../components/Thinking";
import { ToolIcon } from "../../components/ToolIcon";
import { documentLink } from "../../services/documentLink";
import type { Agent, Execution, Task } from "../../types/api";
import { departmentOf } from "../departments/departments";
import { isWorking, useChat } from "./useChat";
import { ChatApproval } from "./ChatApproval";
import { ReplyText } from "./ReplyText";
import { ScheduleCard } from "./ScheduleCard";
import "./Chat.css";

const SUGGESTIONS = [
  { text: "สรุปเอกสารโครงการใน Google Drive", Icon: FileSearch2 },
  { text: "มีเรื่องอะไรในเอกสารที่ต้องตัดสินใจบ้าง?", Icon: ListChecks },
  { text: "ตั้งงานสรุปเอกสารทุกวันจันทร์ 8 โมง", Icon: CalendarClock },
];

const CEO_SUGGESTIONS = [
  { text: "วันนี้มีเรื่องอะไรที่ผมควรให้ความสำคัญก่อน?", Icon: ListChecks },
  { text: "สัปดาห์นี้มีความเสี่ยงอะไรที่ควรจับตา?", Icon: Activity },
  { text: "มีเรื่องไหนที่ต้องให้ผมตัดสินใจ?", Icon: CalendarClock },
  { text: "ผมยังไม่รู้จะถามอะไร ช่วยแนะนำคำถามที่ CEO ควรรู้จากข้อมูลที่เชื่อมไว้หน่อย", Icon: FileSearch2 },
];

export function ChatPage() {
  const m = useOutletContext<ReturnType<typeof useChat>>();
  const thread = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const [copyNotice, setCopyNotice] = useState<{ id: string; ok: boolean }>();
  const hasMessages = m.messages.length > 0;
  const { activeAgents, selectedAgent, sending, draft } = m;
  const waiting = selectedAgent ? m.agentBusy(selectedAgent.id) : sending;
  const department = selectedAgent ? departmentOf(selectedAgent.department) : undefined;
  const AgentIcon = department?.Icon ?? FileSearch2;
  // Existing AI CEO agents may have been created before department labels were added.
  const isCEO = department?.id === "ceo" ||
    (department?.id === "other" && selectedAgent?.name.trim().toLowerCase() === "ai ceo");
  const suggestions = isCEO ? CEO_SUGGESTIONS : department?.example.ask
    ? [{ text: department.example.ask, Icon: department.Icon }, ...SUGGESTIONS]
    : SUGGESTIONS;

  // Switching agents opens that agent's conversation, ready to type.
  useEffect(() => {
    if (selectedAgent) inputRef.current?.focus({ preventScroll: true });
  }, [selectedAgent?.id]);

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
      {/* Pinned at the top: the messages scroll underneath, the agent choice stays in view. */}
      {(activeAgents.length > 1 || (hasMessages && activeAgents.length > 0)) && (
        <AgentSwitcher
          agents={activeAgents}
          selectedId={selectedAgent?.id}
          busy={m.agentBusy}
          onSelect={m.selectAgent}
          onRestart={hasMessages && !sending ? m.clearThread : undefined}
        />
      )}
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
                    <span role="status">{copyNotice?.ok ? "Copied" : "Could not copy"}</span>
                  )}
                </div>
              </article>
            ) : (
              <FlowMessage
                key={message.id}
                Icon={AgentIcon}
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
                    onFollowUp={message.id === m.messages.at(-1)?.id ? (question) => void m.send(question) : undefined}
                  />
                )}
              </FlowMessage>
            ),
          )}
          {sending && (
            <FlowMessage Icon={AgentIcon} working>
              <Thinking />
            </FlowMessage>
          )}
        </div>
      ) : (
        <div className="chat-welcome">
          <h1>{selectedAgent ? `คุยกับ ${selectedAgent.name}` : "วันนี้อยากจัดการงานอะไร?"}</h1>
          <p>{department?.summary || "ถาม สั่งงาน หรือมอบหมายงานให้ธุรกิจของคุณ"}</p>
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
        {!hasMessages && (
          <>
            <div className="chat-suggestions" aria-label="ลองเริ่มจากคำสั่งเหล่านี้">
              {suggestions.map(({ text, Icon }) => (
                <button key={text} type="button" onClick={() => { m.setDraft(text); inputRef.current?.focus(); }}>
                  <Icon size={17} aria-hidden />
                  <span>{text}</span>
                </button>
              ))}
            </div>
          </>
        )}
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
            placeholder={selectedAgent ? `พิมพ์ถึง ${selectedAgent.name}…` : "พิมพ์คำถามหรือสิ่งที่อยากให้ช่วยทำ…"}
            aria-label="พิมพ์คำถามหรือคำสั่งงาน"
            disabled={activeAgents.length === 0}
          />
          <div className="chat-composer-foot">
            <span className="chat-agent-current">
              <AgentIcon size={16} aria-hidden />
              {selectedAgent ? `ส่งถึง ${selectedAgent.name}` : "ยังไม่มี Agent"}
            </span>
            <button type="submit" className="chat-send" disabled={!draft.trim() || waiting || !selectedAgent} aria-label="ส่งข้อความ">
              <ArrowUp size={21} strokeWidth={2.2} aria-hidden />
            </button>
          </div>
        </form>

      </div>
    </section>
  );
}

interface AgentSwitcherProps {
  agents: Agent[];
  selectedId?: string;
  busy: (id: string) => boolean;
  onSelect: (id: string) => void;
  /** Shown only when the open chat has messages to clear. */
  onRestart?: () => void;
}

/** How many agents show before the rest fold under "เพิ่มเติม". */
const VISIBLE_AGENTS = 4;

/**
 * One quiet pill per agent, just above the composer. Each opens that agent's own conversation;
 * a dot means it is still working. With many agents, the rest fold under "เพิ่มเติม"
 * (the open agent always stays visible).
 */
function AgentSwitcher({ agents, selectedId, busy, onSelect, onRestart }: AgentSwitcherProps) {
  const [expanded, setExpanded] = useState(false);
  const folds = agents.length > VISIBLE_AGENTS + 1;
  let shown = agents;
  if (folds && !expanded) {
    shown = agents.slice(0, VISIBLE_AGENTS);
    const selected = agents.find((agent) => agent.id === selectedId);
    if (selected && !shown.includes(selected)) shown = [...shown.slice(0, VISIBLE_AGENTS - 1), selected];
  }
  return (
    <div className="chat-agents">
      {/* With one agent there is nothing to choose, so only the restart button shows. */}
      {agents.length > 1 && (
        <div className="chat-agent-tabs" role="group" aria-label="เลือก Agent ที่จะคุยด้วย">
          {shown.map((agent) => {
            const { Icon } = departmentOf(agent.department);
            return (
              <button
                key={agent.id}
                type="button"
                className="chat-agent-tab"
                aria-pressed={agent.id === selectedId}
                onClick={() => onSelect(agent.id)}
              >
                <Icon size={16} aria-hidden />
                <span>{agent.name}</span>
                {busy(agent.id) && <span className="chat-agent-dot" role="img" aria-label="กำลังทำงาน" />}
              </button>
            );
          })}
          {folds && (
            <button type="button" className="chat-agent-more" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
              <ChevronDown size={16} aria-hidden />
              {expanded ? "ย่อ" : `เพิ่มเติม (${agents.length - shown.length})`}
            </button>
          )}
        </div>
      )}
      {onRestart && (
        <button type="button" className="chat-restart" onClick={onRestart} aria-label="เริ่มแชตใหม่กับ Agent นี้" title="เริ่มแชตใหม่">
          <RotateCcw size={16} aria-hidden />
        </button>
      )}
    </div>
  );
}

function FlowMessage({ Icon, working, children }: { Icon: LucideIcon; working: boolean; children: ReactNode }) {
  return (
    <article className="chat-message is-flow">
      <span className={`chat-avatar${working ? " is-thinking" : ""}`} aria-hidden>
        <Icon size={17} />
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
  onFollowUp?: (question: string) => void;
}

function FlowReply({ execution, confirmingTask, onConfirmSchedule, onExecutionUpdate, onFollowUp }: FlowReplyProps) {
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
    const partial = execution?.reply?.split(/(?:^|\n)FOLLOW_UP:/, 1)[0];
    return (
      <div className="chat-reply">
        {trail}
        {partial ? <ReplyText text={partial} /> : <Thinking label={current?.label} />}
      </div>
    );
  }

  const url = documentLink(execution.result?.url, execution.result_ref);
  const reply = execution.reply ?? "";
  const followUps = reply.match(/(?:^|\n)(?:FOLLOW_UP: [^\n]+\n?)+\s*$/)?.[0];
  const replyText = followUps ? reply.slice(0, -followUps.length).trimEnd() : reply;
  const questions = followUps?.trim().split("\n").map((line) => line.slice("FOLLOW_UP: ".length).trim()).slice(0, 3) ?? [];
  return (
    <div className="chat-reply">
      {trail}
      {replyText && !execution.schedule_proposal && <ReplyText text={replyText} />}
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
      {execution.status === "completed" && onFollowUp && questions.length > 0 && (
        <div className="chat-follow-ups" role="group" aria-label="คำถามแนะนำ">
          <strong>คำถามแนะนำ</strong>
          {questions.map((question, index) => (
            <button key={index} type="button" className="chat-follow-up" onClick={() => onFollowUp(question)}>
              <span>{question}</span>
              <ArrowUpRight size={16} aria-hidden />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
