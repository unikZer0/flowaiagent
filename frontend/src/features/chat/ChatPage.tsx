import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  ArrowUp,
  CalendarClock,
  FileSearch2,
  Info,
  ListChecks,
  Workflow,
} from "lucide-react";
import { Link } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { StatusBadge, EXECUTION_STATUS } from "../../components/StatusBadge";
import { useResource } from "../../hooks/useResource";
import { usingMocks, flowApi } from "../../services/api/flowApi";
import type { Execution } from "../../types/api";
import "./Chat.css";

type ChatMessage = {
  id: string;
  role: "user" | "flow";
  text: string;
  execution?: Execution;
  demoNotice?: boolean;
};

const SUGGESTIONS = [
  { text: "สรุปเอกสารโครงการใน Google Drive", Icon: FileSearch2 },
  { text: "มีเรื่องอะไรในเอกสารที่ต้องตัดสินใจบ้าง?", Icon: ListChecks },
  { text: "ตั้งงานสรุปเอกสารทุกวันจันทร์ 8 โมง", Icon: CalendarClock },
];

export function ChatPage() {
  const agentsResource = useResource(() => flowApi.listAgents());
  const activeAgents = (agentsResource.data ?? []).filter((agent) => agent.active);
  const [selectedAgentId, setSelectedAgentId] = useState("");
  const [draft, setDraft] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const threadEnd = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const selectedAgent = activeAgents.find((agent) => agent.id === selectedAgentId) ?? activeAgents[0];
  const hasMessages = messages.length > 0;

  useEffect(() => {
    if (!selectedAgentId && activeAgents[0]) setSelectedAgentId(activeAgents[0].id);
  }, [activeAgents, selectedAgentId]);

  useEffect(() => {
    threadEnd.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [messages]);

  async function send(text = draft) {
    const clean = text.trim();
    if (!clean || sending) return;
    if (!selectedAgent) {
      setError("ต้องเปิดใช้งาน Agent ก่อน จึงจะเริ่มแชตได้");
      return;
    }

    setError(null);
    setDraft("");
    setMessages((current) => [...current, { id: crypto.randomUUID(), role: "user", text: clean }]);
    setSending(true);

    if (usingMocks) {
      window.setTimeout(() => {
        setMessages((current) => [
          ...current,
          {
            id: crypto.randomUUID(),
            role: "flow",
            text: "ข้อความนี้แสดงในโหมด Frontend เท่านั้น ยังไม่ได้ส่งให้ AI หรือเชื่อมข้อมูลจริง",
            demoNotice: true,
          },
        ]);
        setSending(false);
      }, 450);
      return;
    }

    try {
      const execution = await flowApi.submitMessage(selectedAgent.id, clean);
      setMessages((current) => [
        ...current,
        {
          id: crypto.randomUUID(),
          role: "flow",
          text: "รับข้อความแล้ว กำลังดำเนินการ",
          execution,
        },
      ]);
    } catch (err) {
      setError(err instanceof Error ? err.message : "ส่งข้อความไม่สำเร็จ ลองอีกครั้ง");
    } finally {
      setSending(false);
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void send();
  }

  return (
    <section className={`chat-page${hasMessages ? " has-messages" : ""}`}>
      <div className="chat-ambient" aria-hidden />
      {hasMessages ? (
        <div className="chat-thread" role="log" aria-label="บทสนทนา" aria-live="polite">
          {messages.map((message) => (
            <article key={message.id} className={`chat-message is-${message.role}`}>
              {message.role === "flow" && (
                <span className="chat-avatar" aria-hidden>
                  <Workflow size={17} />
                </span>
              )}
              <div className={`chat-message-content${message.demoNotice ? " is-demo" : ""}`}>
                <p>{message.text}</p>
                {message.demoNotice && <span className="chat-demo-note"><Info size={14} aria-hidden /> ตัวอย่างบนหน้าเว็บ</span>}
                {message.execution && (
                  <div className="chat-execution">
                    <StatusBadge info={EXECUTION_STATUS[message.execution.status]} />
                    <Link to="/activity">ดูความคืบหน้า <ArrowUp size={14} aria-hidden /></Link>
                  </div>
                )}
              </div>
            </article>
          ))}
          {sending && <p className="chat-sending">กำลังส่ง…</p>}
          <div ref={threadEnd} />
        </div>
      ) : (
        <div className="chat-welcome">
          <h1>วันนี้อยากจัดการงานอะไร?</h1>
          <p>ถาม สั่งงาน หรือมอบหมายงานให้ธุรกิจของคุณ</p>
        </div>
      )}

      {!hasMessages && agentsResource.loading ? (
        <div className="chat-agent-loading"><SkeletonList rows={1} height={48} /></div>
      ) : null}

      {!hasMessages && !agentsResource.loading && activeAgents.length === 0 && (
        <p className="chat-no-agent">ยังไม่มี Agent ที่เปิดใช้งาน · <Link to="/assistants">ไปจัดการ Agent</Link></p>
      )}

      <div className="chat-compose-wrap">
        {error && <ErrorNotice message={error} />}
        {agentsResource.error && <ErrorNotice message={agentsResource.error} onRetry={() => void agentsResource.reload()} />}
        <form className="chat-composer" onSubmit={submit}>
          <textarea
            ref={inputRef}
            rows={1}
            maxLength={20000}
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                void send();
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
                onChange={(event) => setSelectedAgentId(event.target.value)}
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
                <button key={text} type="button" onClick={() => { setDraft(text); inputRef.current?.focus(); }}>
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
