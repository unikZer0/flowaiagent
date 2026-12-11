// One place for every call the screens make. The backend is the default;
// mocks must be explicitly enabled with VITE_USE_MOCKS=true.
import type {
  Agent,
  AgentInput,
  Approval,
  BindingCode,
  Company,
  Connection,
  Execution,
  LoginResult,
  Task,
  TaskAction,
} from "../../types/api";
import { ApiError, apiRequest } from "./apiClient";
import { mockApi } from "./mockStore";

export const usingMocks = import.meta.env.VITE_USE_MOCKS === "true";

const idempotent = () => ({ "Idempotency-Key": crypto.randomUUID() });

async function fromMock<T>(run: () => Promise<T>): Promise<T> {
  try {
    return await run();
  } catch (error) {
    const status = (error as { status?: number }).status ?? 500;
    throw new ApiError(status, {
      code: "DEMO_ERROR",
      message: error instanceof Error ? error.message : "เกิดข้อผิดพลาด",
      details: null,
    });
  }
}

export const flowApi = {
  login(email: string, password: string): Promise<LoginResult> {
    if (usingMocks) return fromMock(() => mockApi.login(email, password));
    return apiRequest<LoginResult>("/auth/login", {
      method: "POST",
      body: { email, password },
      auth: false,
    });
  },

  getCompany(): Promise<Company> {
    if (usingMocks) return fromMock(() => mockApi.getCompany());
    return apiRequest<Company>("/companies/current");
  },

  listConnections(): Promise<Connection[]> {
    if (usingMocks) return fromMock(() => mockApi.listConnections());
    return apiRequest<Connection[]>("/connections?limit=100");
  },

  async connectLine(channelSecret: string, accessToken: string): Promise<Connection> {
    if (usingMocks) return fromMock(() => mockApi.connectLine("Shop LINE"));
    const connection = await apiRequest<Connection>("/connections", {
      method: "POST",
      headers: idempotent(),
      body: {
        provider: "line",
        label: "Shop LINE",
        channel_secret: channelSecret,
        channel_access_token: accessToken,
      },
    });
    return apiRequest<Connection>(`/connections/${connection.id}/test`, { method: "POST" });
  },

  createBindingCode(): Promise<BindingCode> {
    if (usingMocks) return fromMock(() => mockApi.createBindingCode());
    return apiRequest<BindingCode>("/line/binding-code", { method: "POST", headers: idempotent() });
  },

  /** Demo only. With the backend, the phone is linked when the owner sends the code in LINE. */
  confirmPhoneLinked(): Promise<void> {
    if (usingMocks) return fromMock(() => mockApi.confirmPhoneLinked());
    return Promise.resolve();
  },

  async connectGoogle(): Promise<Connection | null> {
    if (usingMocks) return fromMock(() => mockApi.connectGoogle());
    const { authorization_url } = await apiRequest<{ authorization_url: string }>(
      "/connections/oauth/start",
      { method: "POST", headers: idempotent(), body: { provider: "google", label: "Google Drive" } },
    );
    window.location.assign(authorization_url);
    return null;
  },

  async connectAi(provider: "gemini" | "openai", apiKey: string): Promise<Connection> {
    if (usingMocks) return fromMock(() => mockApi.connectAi(provider, apiKey));
    const connection = await apiRequest<Connection>("/connections", {
      method: "POST",
      headers: idempotent(),
      body: { provider, label: provider === "gemini" ? "Google Gemini" : "OpenAI", api_key: apiKey },
    });
    return apiRequest<Connection>(`/connections/${connection.id}/test`, { method: "POST" });
  },

  submitMessage(agentId: string, text: string, sessionId?: string): Promise<Execution> {
    if (usingMocks) throw new ApiError(503, { code: "MOCK_MODE", message: "โหมดตัวอย่างยังไม่ได้ส่งข้อความให้ระบบทำงานจริง", details: null });
    return apiRequest<Execution>(`/agents/${agentId}/messages`, {
      method: "POST",
      headers: idempotent(),
      body: { text, ...(sessionId ? { session_id: sessionId } : {}) },
    });
  },

  disconnect(id: string): Promise<void> {
    if (usingMocks) return fromMock(() => mockApi.disconnect(id));
    return apiRequest<void>(`/connections/${id}`, { method: "DELETE" });
  },

  listAgents(): Promise<Agent[]> {
    if (usingMocks) return fromMock(() => mockApi.listAgents());
    return apiRequest<Agent[]>("/agents?limit=100");
  },

  createAgent(input: AgentInput): Promise<Agent> {
    if (usingMocks) return fromMock(() => mockApi.createAgent(input));
    return apiRequest<Agent>("/agents", { method: "POST", headers: idempotent(), body: input });
  },

  setAgentActive(agent: Agent, active: boolean): Promise<Agent | undefined> {
    if (usingMocks) return fromMock(() => mockApi.setAgentActive(agent.id, active));
    return apiRequest<Agent>(`/agents/${agent.id}/activation`, {
      method: "PATCH",
      headers: { "If-Match": `"${agent.version}"` },
      body: { active },
    });
  },

  listExecutions(): Promise<Execution[]> {
    if (usingMocks) return fromMock(() => mockApi.listExecutions());
    return apiRequest<Execution[]>("/executions?limit=20");
  },

  listTasks(): Promise<Task[]> {
    if (usingMocks) return fromMock(() => mockApi.listTasks());
    return apiRequest<Task[]>("/tasks?limit=100");
  },

  transitionTask(task: Task, action: TaskAction): Promise<Task> {
    if (usingMocks) return fromMock(() => mockApi.transitionTask(task.id, action));
    return apiRequest<Task>(`/tasks/${task.id}/transition`, {
      method: "POST",
      headers: idempotent(),
      body: { action, version: task.version },
    });
  },

  /** Runs a one-time copy of a routine one minute from now, so a pitch can show it live. */
  scheduleTestRun(task: Task): Promise<{ run_at: string }> {
    if (usingMocks) return fromMock(() => mockApi.scheduleTestRun(task.id));
    const runAt = new Date(Date.now() + 60_000).toISOString();
    return apiRequest<Task>("/tasks", {
      method: "POST",
      headers: idempotent(),
      body: {
        agent_id: task.agent_id,
        title: `${task.title} (ทดลองรัน)`,
        instruction_ref: task.instruction_ref,
        schedule: { kind: "once", run_at: runAt, timezone: task.schedule.timezone },
      },
    }).then(() => ({ run_at: runAt }));
  },

  listApprovals(): Promise<Approval[]> {
    if (usingMocks) return fromMock(() => mockApi.listApprovals());
    return apiRequest<Approval[]>("/approvals?limit=100");
  },

  decideApproval(approval: Approval, decision: "approve" | "reject"): Promise<Approval> {
    if (usingMocks) return fromMock(() => mockApi.decideApproval(approval.id, decision));
    return apiRequest<Approval>(`/approvals/${approval.id}/decision`, {
      method: "POST",
      headers: idempotent(),
      body: { decision, action_digest: approval.action_digest, version: approval.version },
    });
  },

  simulateLineRequest(kind: "report" | "routine" | "approval") {
    if (usingMocks) mockApi.simulateLineRequest(kind);
  },
};
