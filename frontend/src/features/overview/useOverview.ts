import { useResource } from "../../hooks/useResource";
import { flowApi, usingMocks } from "../../services/api/flowApi";
import { deriveSetup } from "../connections/useConnections";
import { type Department, departmentOfAgent } from "../departments/departments";

const briefTime = new Intl.DateTimeFormat("th-TH", { timeZone: "Asia/Bangkok", dateStyle: "medium", timeStyle: "short" });

function documentUrl(value?: string) {
  if (usingMocks || !value) return undefined;
  try {
    const url = new URL(value);
    return url.protocol === "https:" ? url.href : undefined;
  } catch {
    return undefined;
  }
}

/** Everything the overview needs, derived from the existing list endpoints. */
export function useOverview() {
  const company = useResource(() => flowApi.getCompany());
  const agents = useResource(() => flowApi.listAgents(), 15000);
  const connections = useResource(() => flowApi.listConnections(), 15000);
  const approvals = useResource(() => flowApi.listApprovals(), 5000);
  const tasks = useResource(() => flowApi.listTasks(), 10000);
  const executions = useResource(() => flowApi.listExecutions(), 5000);

  const agentList = agents.data ?? [];
  const runs = [...(executions.data ?? [])].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at));
  const taskList = tasks.data ?? [];
  const tasksById = new Map(taskList.map((task) => [task.id, task]));
  const setup = deriveSetup(connections.data);
  const activeAgents = agentList.filter((agent) => agent.active);

  const departmentFor = (agentId: string): Department | undefined => departmentOfAgent(agents.data, agentId);

  const latestBrief = runs.find((run) => {
    const task = run.task_id ? tasksById.get(run.task_id) : undefined;
    return run.status === "completed" && (task ? task.schedule.kind === "recurring" : run.channel === "routine");
  });
  const briefTask = latestBrief?.task_id ? tasksById.get(latestBrief.task_id) : undefined;
  const nextBrief = taskList
    .filter((task) => task.status === "active" && task.schedule.kind === "recurring" && task.next_run_at)
    .map((task) => Date.parse(task.next_run_at ?? ""))
    .filter((time) => Number.isFinite(time))
    .sort((a, b) => a - b)[0];
  const briefsToConfirm = taskList.filter(
    (task) => task.status === "pending_confirmation" && task.schedule.kind === "recurring",
  ).length;

  const resources = [agents, connections, approvals, tasks, executions];
  return {
    loading: resources.some((resource) => resource.loading),
    error: resources.find((resource) => resource.error)?.error,
    reload: () => {
      for (const resource of resources) void resource.reload();
    },
    shopName: company.data?.name ?? "",
    metrics: {
      activeAgents: activeAgents.length,
      totalAgents: agentList.length,
      setupDone: setup.doneCount,
      setupTotal: setup.total,
      pendingApprovals: approvals.data?.filter((a) => a.status === "pending").length ?? 0,
      jobsToday: runs.filter((run) => new Date(run.created_at).toDateString() === new Date().toDateString()).length,
    },
    setupComplete: setup.nextStep === null,
    activeAgents,
    departmentFor,
    latestBrief,
    briefTask,
    briefDepartment: latestBrief ? departmentFor(latestBrief.agent_id) : undefined,
    briefUrl: documentUrl(latestBrief?.result?.url),
    briefPoints: latestBrief?.result?.summary?.split(" · ").filter(Boolean) ?? [],
    nextBriefTime: nextBrief === undefined ? undefined : briefTime.format(nextBrief),
    briefsToConfirm,
    recent: runs.slice(0, 3),
  };
}
