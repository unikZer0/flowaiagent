import { useEffect, useState } from "react";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import type { Execution } from "../../types/api";

export function useChatApproval(execution: Execution, onUpdate: (updated: Execution) => void) {
  const resource = useResource(() => flowApi.getApproval(execution.id), 4000);
  const [busy, setBusy] = useState(false);
  const [decisionError, setDecisionError] = useState<string>();
  const approval = resource.data;

  useEffect(() => {
    if (!approval || approval.status === "pending" || approval.status === "expired") return;
    let active = true;
    void flowApi.getExecution(execution.id).then((updated) => {
      if (active) onUpdate(updated);
    }).catch(() => {});
    return () => { active = false; };
  }, [approval, execution.id, onUpdate]);

  async function decide(decision: "approve" | "reject") {
    if (!approval || approval.status !== "pending" || busy) return;
    setBusy(true);
    setDecisionError(undefined);
    try {
      await flowApi.decideApproval(approval, decision);
      onUpdate({
        ...execution,
        status: decision === "approve" ? "queued" : "cancelled",
        reply: undefined,
      });
    } catch (error) {
      setDecisionError(error instanceof Error ? error.message : "บันทึกคำตอบไม่สำเร็จ");
      await resource.reload();
    } finally {
      setBusy(false);
    }
  }

  return { approval, loading: resource.loading, loadError: resource.error, reload: resource.reload, busy, decisionError, decide };
}
