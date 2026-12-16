import { useCallback, useEffect, useRef, useState } from "react";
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

interface ChatSnapshot {
  agentId?: string;
  messages?: ChatMessage[];
  executions?: Record<string, Execution>;
  sessions?: Record<string, string>;
}

function readChatSnapshot(): ChatSnapshot {
  try {
    return JSON.parse(sessionStorage.getItem(CHAT_STORAGE_KEY) ?? "{}") ?? {};
  } catch {
    return {};
  }
}

function saveChatSnapshot(snapshot: ChatSnapshot, messages: ChatMessage[], executions: Record<string, Execution>) {
  let recent = messages;
  while (true) {
    const recentExecutions: Record<string, Execution> = {};
    for (const message of recent) {
      if ("executionId" in message && executions[message.executionId]) {
        recentExecutions[message.executionId] = executions[message.executionId];
      }
    }
    const value = JSON.stringify({ ...snapshot, messages: recent, executions: recentExecutions });
    try {
      sessionStorage.setItem(CHAT_STORAGE_KEY, value);
      return;
    } catch (error) {
      if (!(error instanceof DOMException) || error.name !== "QuotaExceededError") return;
    }
    if (recent.length === 0) return;
    recent = recent.slice(1);
  }
}

export function useChat() {
  const [saved] = useState(readChatSnapshot);
  const loginToken = useRef(getToken());
  const agents = useResource(() => flowApi.listAgents());
  const activeAgents = (agents.data ?? []).filter((agent) => agent.active);
  const [selectedAgentId, setSelectedAgentId] = useState(saved.agentId ?? "");
  const [draft, setDraft] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>(saved.messages ?? []);
  const [executions, setExecutions] = useState<Record<string, Execution>>(saved.executions ?? {});
  const [sending, setSending] = useState(false);
  const [confirmingTask, setConfirmingTask] = useState<string>();
  const [scheduledTaskIds, setScheduledTaskIds] = useState<string[]>(() => {
    const saved = sessionStorage.getItem("flow.chat.scheduleIds");
    return saved ? saved.split(",") : [];
  });
  const [error, setError] = useState<string | null>(null);
  /** Jobs the page could not follow; the chat stops "thinking" for them. */
  const [lost, setLost] = useState<Record<string, true>>({});
  const failures = useRef<Record<string, number>>({});
  const sessions = useRef<Record<string, string>>(saved.sessions ?? {});
  const seenScheduledRuns = useRef(new Set(Object.values(saved.executions ?? {}).filter((run) => run.task_id).map((run) => run.id)));
  const selectedAgent = activeAgents.find((agent) => agent.id === selectedAgentId) ?? activeAgents[0];
  const updateExecution = useCallback((execution: Execution) => {
    setExecutions((current) => ({ ...current, [execution.id]: execution }));
  }, []);

  useEffect(() => {
    if (!loginToken.current || getToken() !== loginToken.current) return;
    saveChatSnapshot({ agentId: selectedAgentId, sessions: sessions.current }, messages, executions);
  }, [selectedAgentId, messages, executions]);

  useEffect(() => {
    if (!selectedAgentId && activeAgents[0]) setSelectedAgentId(activeAgents[0].id);
  }, [activeAgents, selectedAgentId]);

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

  useEffect(() => {
    if (!scheduledTaskIds.length) return;
    let cancelled = false;
    let checking = false;
    async function findScheduledRuns() {
      if (checking) return;
      checking = true;
      try {
        const listed = await flowApi.listExecutions();
        const runs = listed.filter((run) => run.task_id && scheduledTaskIds.includes(run.task_id)
          && !seenScheduledRuns.current.has(run.id));
        const results = await Promise.allSettled(runs.map((run) => flowApi.getExecution(run.id)));
        if (cancelled) return;
        for (const result of results.reverse()) {
          if (result.status !== "fulfilled") continue;
          const execution = result.value;
          seenScheduledRuns.current.add(execution.id);
          setExecutions((current) => ({ ...current, [execution.id]: execution }));
          setMessages((current) => [...current, { id: execution.id, role: "flow", executionId: execution.id }]);
        }
      } catch {
        // Keep following confirmed assignments during a transient API outage.
      } finally {
        checking = false;
      }
    }
    void findScheduledRuns();
    const timer = window.setInterval(() => void findScheduledRuns(), POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [scheduledTaskIds]);

  async function confirmSchedule(execution: Execution, task: Task) {
    if (confirmingTask) return;
    setConfirmingTask(task.id);
    setError(null);
    try {
      const confirmed = await flowApi.transitionTask(task, "confirm");
      if (getToken() !== loginToken.current) return;
      setScheduledTaskIds((current) => {
        const next = [...new Set([...current, confirmed.id])];
        sessionStorage.setItem("flow.chat.scheduleIds", next.join(","));
        return next;
      });
      const nextRun = confirmed.next_run_at
        ? new Date(confirmed.next_run_at).toLocaleString("th-TH", { timeZone: confirmed.schedule.timezone })
        : "";
      setExecutions((current) => ({
        ...current,
        [execution.id]: {
          ...execution,
          status: "completed",
          schedule_proposal: undefined,
          reply: nextRun ? `ยืนยันงานแล้ว · รอบถัดไป ${nextRun} (${confirmed.schedule.timezone})` : "ยืนยันงานแล้ว",
        },
      }));
    } catch (err) {
      setError(err instanceof Error ? err.message : "ยืนยันงานไม่สำเร็จ");
    } finally {
      setConfirmingTask(undefined);
    }
  }

  async function send(text = draft) {
    const clean = text.trim();
    if (!clean || sending) return;
    if (!selectedAgent) {
      setError("เปิดใช้ผู้ช่วยก่อน แล้วค่อยเริ่มแชต");
      return;
    }
    setError(null);
    setDraft("");
    setMessages((current) => [...current, { id: crypto.randomUUID(), role: "user", text: clean }]);
    setSending(true);
    try {
      const agentId = selectedAgent.id;
      const execution = await flowApi.submitMessage(agentId, clean, sessions.current[agentId]);
      if (execution.session_id) sessions.current[agentId] = execution.session_id;
      setExecutions((current) => ({ ...current, [execution.id]: execution }));
      setMessages((current) => [...current, { id: crypto.randomUUID(), role: "flow", executionId: execution.id }]);
    } catch (err) {
      if (err instanceof ApiError && err.code === "VALIDATION_ERROR"
        && err.message.startsWith("conversation expired or was cleared")) {
        delete sessions.current[selectedAgent.id];
      }
      const message = err instanceof Error ? err.message : "ส่งข้อความไม่สำเร็จ ลองอีกครั้ง";
      setMessages((current) => [...current, { id: crypto.randomUUID(), role: "flow", error: message }]);
    } finally {
      setSending(false);
    }
  }

  return {
    loadingAgents: agents.loading,
    agentsError: agents.error,
    reloadAgents: agents.reload,
    activeAgents,
    selectedAgent,
    selectAgent: setSelectedAgentId,
    draft,
    setDraft,
    messages,
    executions,
    lost,
    sending,
    error,
    confirmingTask,
    confirmSchedule,
    updateExecution,
    send,
  };
}
