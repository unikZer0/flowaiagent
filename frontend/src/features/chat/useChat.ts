import { useCallback, useEffect, useRef, useState } from "react";
import { useResource } from "../../hooks/useResource";
import { ApiError } from "../../services/api/apiClient";
import { flowApi, usingMocks } from "../../services/api/flowApi";
import type { Execution } from "../../types/api";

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

export function useChat() {
  const agents = useResource(() => flowApi.listAgents());
  const activeAgents = (agents.data ?? []).filter((agent) => agent.active);
  const [selectedAgentId, setSelectedAgentId] = useState("");
  const [draft, setDraft] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [executions, setExecutions] = useState<Record<string, Execution>>({});
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  /** Jobs the page could not follow; the chat stops "thinking" for them. */
  const [lost, setLost] = useState<Record<string, true>>({});
  const failures = useRef<Record<string, number>>({});
  const selectedAgent = activeAgents.find((agent) => agent.id === selectedAgentId) ?? activeAgents[0];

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
      const execution = await flowApi.submitMessage(selectedAgent.id, clean);
      setExecutions((current) => ({ ...current, [execution.id]: execution }));
      setMessages((current) => [...current, { id: crypto.randomUUID(), role: "flow", executionId: execution.id }]);
    } catch (err) {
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
    send,
  };
}
