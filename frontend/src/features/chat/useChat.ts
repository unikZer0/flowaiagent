import { useCallback, useEffect, useRef, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useResource } from "../../hooks/useResource";
import { ApiError, CHAT_STORAGE_KEY, getToken } from "../../services/api/apiClient";
import { flowApi, usingMocks } from "../../services/api/flowApi";
import type { Execution, Task } from "../../types/api";

export type ChatMessage =
  | { id: string; role: "user"; text: string }
  | { id: string; role: "flow"; executionId: string }
  | { id: string; role: "flow"; error: string };

/** Statuses where the assistant is still working, so the chat keeps showing it thinking. */
const WORKING: Execution["status"][] = ["queued", "running", "verifying"];
export const isWorking = (execution?: Execution) => !execution || WORKING.includes(execution.status);

const POLL_MS = usingMocks ? 900 : 2000;
/** Stop following a job after this many failed checks in a row. */
const MAX_FAILURES = 5;

/**
 * Each agent has its own conversation, so the Sales agent never sees what was said to the CEO agent.
 * The backend has no conversation endpoint yet, so threads live in this browser tab only
 * (sessionStorage: they survive moving between pages and a reload, and end when the tab closes).
 */
type Threads = Record<string, ChatMessage[]>;
const STORE_KEY = "flow.chat.v1";

interface Stored {
  threads: Threads;
  executions: Record<string, Execution>;
  agentId: string;
}

function loadStored(): Stored {
  try {
    const raw = sessionStorage.getItem(STORE_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<Stored>;
      return { threads: parsed.threads ?? {}, executions: parsed.executions ?? {}, agentId: parsed.agentId ?? "" };
    }
  } catch {
    // Unreadable or blocked storage: start with empty chats.
  }
  return { threads: {}, executions: {}, agentId: "" };
}

export function useChat() {
  const [saved] = useState(readChatSnapshot);
  const loginToken = useRef(getToken());
  const agents = useResource(() => flowApi.listAgents());
  const activeAgents = (agents.data ?? []).filter((agent) => agent.active);
  const [stored] = useState(loadStored);
  const [params, setParams] = useSearchParams();
  const [selectedAgentId, setSelectedAgentId] = useState(params.get("agent") ?? stored.agentId);
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [threads, setThreads] = useState<Threads>(stored.threads);
  const [executions, setExecutions] = useState<Record<string, Execution>>(stored.executions);
  /** Agents waiting for their message to be accepted. Each agent can be asked separately. */
  const [sendingTo, setSendingTo] = useState<Record<string, true>>({});
  const [error, setError] = useState<string | null>(null);
  /** Jobs the page could not follow; the chat stops "thinking" for them. */
  const [lost, setLost] = useState<Record<string, true>>({});
  const failures = useRef<Record<string, number>>({});
  const sessions = useRef<Record<string, string>>(saved.sessions ?? {});
  const seenScheduledRuns = useRef(new Set(Object.values(saved.executions ?? {}).filter((run) => run.task_id).map((run) => run.id)));
  const selectedAgent = activeAgents.find((agent) => agent.id === selectedAgentId) ?? activeAgents[0];
  const agentId = selectedAgent?.id ?? "";

  useEffect(() => {
    try {
      sessionStorage.setItem(STORE_KEY, JSON.stringify({ threads, executions, agentId } satisfies Stored));
    } catch {
      // Storage full or blocked: the chat still works for this visit.
    }
  }, [threads, executions, agentId]);

  // A link such as /chat?agent=<id> (from the assistants page) opens that agent's chat.
  const linkedAgent = params.get("agent");
  useEffect(() => {
    if (linkedAgent) setSelectedAgentId(linkedAgent);
  }, [linkedAgent]);

  function selectAgent(id: string) {
    setSelectedAgentId(id);
    setError(null);
    if (params.has("agent")) setParams({}, { replace: true });
  }

  // Follow every job that is still running until it finishes or needs the owner.
  const executionsRef = useRef(executions);
  executionsRef.current = executions;
  const lostRef = useRef(lost);
  lostRef.current = lost;
  const following = (e: Execution) => isWorking(e) && !lostRef.current[e.id];
  const pending = Object.values(executions)
    .filter((e) => isWorking(e) && !lost[e.id])
    .map((e) => e.id)
    .join(",");
  const refresh = useCallback(async () => {
    const ids = Object.values(executionsRef.current).filter(following).map((e) => e.id);
    const results = await Promise.all(
      ids.map((id) =>
        flowApi.getExecution(id).then(
          (execution) => ({ id, execution, gone: false }),
          // A missing endpoint will not start working on the next try.
          (err: unknown) => ({ id, execution: null, gone: err instanceof ApiError && err.code === "NOT_AVAILABLE" }),
        ),
      ),
    );
    const newlyLost: string[] = [];
    for (const { id, execution, gone } of results) {
      failures.current[id] = execution ? 0 : (failures.current[id] ?? 0) + 1;
      if (gone || failures.current[id] >= MAX_FAILURES) newlyLost.push(id);
    }
    if (newlyLost.length > 0) setLost((current) => ({ ...current, ...Object.fromEntries(newlyLost.map((id) => [id, true as const])) }));
    setExecutions((current) => {
      const next = { ...current };
      for (const { execution } of results) if (execution) next[execution.id] = execution;
      return next;
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    if (!pending) return;
    const timer = window.setInterval(() => void refresh(), POLL_MS);
    return () => window.clearInterval(timer);
  }, [pending, refresh]);

  const append = (to: string, message: ChatMessage) =>
    setThreads((current) => ({ ...current, [to]: [...(current[to] ?? []), message] }));

  const draft = drafts[agentId] ?? "";
  const setDraft = (text: string) => setDrafts((current) => ({ ...current, [agentId]: text }));

  async function send(text = draft) {
    const clean = text.trim();
    // Remember who was asked: the owner may switch agents before the reply arrives.
    const to = selectedAgent;
    if (!clean) return;
    if (!to) {
      setError("เปิดใช้ผู้ช่วยก่อน แล้วค่อยเริ่มแชต");
      return;
    }
    if (sendingTo[to.id]) return;
    setError(null);
    setDrafts((current) => ({ ...current, [to.id]: "" }));
    append(to.id, { id: crypto.randomUUID(), role: "user", text: clean });
    setSendingTo((current) => ({ ...current, [to.id]: true }));
    try {
      const execution = await flowApi.submitMessage(to.id, clean);
      setExecutions((current) => ({ ...current, [execution.id]: execution }));
      append(to.id, { id: crypto.randomUUID(), role: "flow", executionId: execution.id });
    } catch (err) {
      if (err instanceof ApiError && err.code === "VALIDATION_ERROR"
        && err.message.startsWith("conversation expired or was cleared")) {
        delete sessions.current[selectedAgent.id];
      }
      const message = err instanceof Error ? err.message : "ส่งข้อความไม่สำเร็จ ลองอีกครั้ง";
      append(to.id, { id: crypto.randomUUID(), role: "flow", error: message });
    } finally {
      setSendingTo((current) => {
        const next = { ...current };
        delete next[to.id];
        return next;
      });
    }
  }

  /** Start this agent's conversation over. Other agents' chats are untouched. */
  function clearThread() {
    if (!agentId) return;
    setThreads((current) => {
      const next = { ...current };
      delete next[agentId];
      return next;
    });
  }

  /** Whether an agent is still working on something, shown as a dot on its tab. */
  function agentBusy(id: string) {
    if (sendingTo[id]) return true;
    return (threads[id] ?? []).some(
      (message) => "executionId" in message && !lost[message.executionId] && isWorking(executions[message.executionId]),
    );
  }

  return {
    loadingAgents: agents.loading,
    agentsError: agents.error,
    reloadAgents: agents.reload,
    activeAgents,
    selectedAgent,
    selectAgent,
    agentBusy,
    draft,
    setDraft,
    messages: threads[agentId] ?? [],
    executions,
    lost,
    sending: Boolean(sendingTo[agentId]),
    error,
    confirmingTask,
    confirmSchedule,
    updateExecution,
    send,
    clearThread,
  };
}
