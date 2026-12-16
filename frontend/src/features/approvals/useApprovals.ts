import { useState } from "react";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import { departmentOfAgent } from "../departments/departments";
import type { Approval } from "../../types/api";

export function useApprovals() {
  const resource = useResource(() => flowApi.listApprovals(), 4000);
  const agents = useResource(() => flowApi.listAgents(), 15000);
  const departmentFor = (agentId: string | undefined) => departmentOfAgent(agents.data, agentId);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});

  const all = resource.data ?? [];
  const pending = all.filter((a) => a.status === "pending");
  const past = all.filter((a) => a.status !== "pending");

  async function decide(approval: Approval, decision: "approve" | "reject") {
    setBusyId(approval.id);
    setErrors((e) => ({ ...e, [approval.id]: "" }));
    try {
      await flowApi.decideApproval(approval, decision);
      await resource.reload();
    } catch (err) {
      setErrors((e) => ({
        ...e,
        [approval.id]: err instanceof Error ? err.message : "บันทึกคำตอบไม่สำเร็จ ลองอีกครั้ง",
      }));
    } finally {
      setBusyId(null);
    }
  }

  return {
    loading: resource.loading,
    error: resource.error,
    reload: resource.reload,
    departmentFor,
    pending,
    past,
    busyId,
    errors,
    decide,
  };
}
