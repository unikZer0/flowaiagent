import { useCallback, useEffect, useRef, useState } from "react";
import { useResource } from "../../hooks/useResource";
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

export function useChat() {
  const agents = useResource(() => flowApi.listAgents());
  const activeAgents = (agents.data ?? []).filter((agent) => agent.active);
  const [selectedAgentId, setSelectedAgentId] = useState("");
  const [draft, setDraft] = useState("");
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [executions, setExecutions] = useState<Record<string, Execution>>({});
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const selectedAgent = activeAgents.find((agent) => agent.id === selectedAgentId) ?? activeAgents[0];

  useEffect(() => {
    if (!selectedAgentId && activeAgents[0]) setSelectedAgentId(activeAgents[0].id);
  }, [activeAgents, selectedAgentId]);

  // Follow every job that is still running until it finishes or needs the owner.
  const executionsRef = useRef(executions);
  executionsRef.current = executions;
  const pending = Object.values(executions).filter(isWorking).map((e) => e.id).join(",");
  const refresh = useCallback(async () => {
    const ids = Object.values(executionsRef.current).filter(isWorking).map((e) => e.id);
    const updates = await Promise.all(ids.map((id) => flowApi.getExecution(id).catch(() => null)));
    setExecutions((current) => {
      const next = { ...current };
      for (const update of updates) if (update) next[update.id] = update;
      return next;
    });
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
    sending,
    error,
    send,
  };
}
