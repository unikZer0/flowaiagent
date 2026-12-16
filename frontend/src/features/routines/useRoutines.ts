import { useState } from "react";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import { departmentOfAgent } from "../departments/departments";
import type { Task, TaskAction } from "../../types/api";

export function useRoutines() {
  const resource = useResource(() => flowApi.listTasks(), 5000);
  const agents = useResource(() => flowApi.listAgents(), 15000);
  const departmentFor = (agentId: string | undefined) => departmentOfAgent(agents.data, agentId);
  const [busy, setBusy] = useState<string | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [testRuns, setTestRuns] = useState<Record<string, string>>({});

  async function act(task: Task, key: string, action: () => Promise<unknown>) {
    setBusy(`${task.id}:${key}`);
    setErrors((e) => ({ ...e, [task.id]: "" }));
    try {
      await action();
      await resource.reload();
    } catch (err) {
      setErrors((e) => ({ ...e, [task.id]: err instanceof Error ? err.message : "ทำไม่สำเร็จ ลองอีกครั้ง" }));
    } finally {
      setBusy(null);
    }
  }

  const tasks = resource.data ?? [];
  return {
    loading: resource.loading,
    error: resource.error,
    reload: resource.reload,
    departmentFor,
    toConfirm: tasks.filter((t) => t.status === "pending_confirmation"),
    routines: tasks.filter((t) => t.status === "active" || t.status === "paused"),
    busy,
    errors,
    testRuns,
    transition: (task: Task, action: TaskAction) => act(task, action, () => flowApi.transitionTask(task, action)),
    testRun: (task: Task) =>
      act(task, "test", async () => {
        const { run_at } = await flowApi.scheduleTestRun(task);
        setTestRuns((r) => ({ ...r, [task.id]: run_at }));
      }),
  };
}
