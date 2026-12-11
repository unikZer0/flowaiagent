import { useState } from "react";
import { useResource } from "../../hooks/useResource";
import { flowApi, usingMocks } from "../../services/api/flowApi";
import type { Approval, Execution, Task } from "../../types/api";
import { deriveSetup } from "../connections/useConnections";
import { type Department, departmentOfAgent } from "../departments/departments";

const ACTIVE: Execution["status"][] = [
  "queued",
  "running",
  "verifying",
  "waiting_for_approval",
  "waiting_for_information",
];

export function isActive(execution: Execution) {
  return ACTIVE.includes(execution.status);
}

export function useHome() {
  const executions = useResource(() => flowApi.listExecutions(), usingMocks ? 1000 : 3000);
  const connections = useResource(() => flowApi.listConnections(), 10000);
  const approvals = useResource(() => flowApi.listApprovals(), 4000);
  const tasks = useResource(() => flowApi.listTasks(), 4000);
  const agents = useResource(() => flowApi.listAgents(), 15000);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [departmentFilter, setDepartmentFilter] = useState("all");

  const all = executions.data ?? [];
  const departmentFor = (execution: Execution): Department | undefined =>
    departmentOfAgent(agents.data, execution.agent_id);
  const usedDepartments = [
    ...new Map(all.map(departmentFor).filter((d): d is Department => Boolean(d)).map((d) => [d.id, d])).values(),
  ];
  const list = departmentFilter === "all" ? all : all.filter((e) => departmentFor(e)?.id === departmentFilter);
  const live = list.find(isActive);
  const focus: Execution | undefined =
    list.find((e) => e.id === selectedId) ?? live ?? list[0];

  const approvalFor = (execution: Execution): Approval | undefined =>
    approvals.data?.find((a) => a.execution_id === execution.id);
  const pendingRoutine: Task | undefined = tasks.data?.find((t) => t.status === "pending_confirmation");

  return {
    loading: executions.loading,
    error: executions.error,
    reload: executions.reload,
    executions: list,
    departmentFor,
    usedDepartments,
    departmentFilter,
    setDepartmentFilter,
    focus,
    isLive: Boolean(focus && isActive(focus)),
    select: setSelectedId,
    selectedId: focus?.id ?? null,
    setup: deriveSetup(connections.data),
    setupLoaded: !connections.loading,
    approvalFor,
    pendingRoutine,
    demo: usingMocks
      ? (kind: "report" | "routine" | "approval") => {
          flowApi.simulateLineRequest(kind);
          setSelectedId(null);
          setDepartmentFilter("all");
          window.setTimeout(() => void executions.reload(), 50);
        }
      : null,
  };
}
