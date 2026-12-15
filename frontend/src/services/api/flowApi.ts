// One place for every call the screens make. The backend is the default;
// mocks must be explicitly enabled with VITE_USE_MOCKS=true.
import type {
  Agent,
  AiConnectionInput,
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

export type SocialProvider = "line" | "google";

// The API does not store an agent's department yet, so the browser remembers it.
const DEPARTMENTS_KEY = "flow.agentDepartments";
function savedDepartments(): Record<string, Agent["department"]> {
  try {
    return JSON.parse(localStorage.getItem(DEPARTMENTS_KEY) ?? "{}");
  } catch {
    return {};
  }
}
function rememberDepartment(agentId: string, department: Agent["department"]) {
  if (!department) return;
  localStorage.setItem(DEPARTMENTS_KEY, JSON.stringify({ ...savedDepartments(), [agentId]: department }));
}

const idempotent = () => ({ "Idempotency-Key": crypto.randomUUID() });

/** Tool ids the backend accepts on an agent (GET /tools). Used when mocks are on. */
export const MOCK_TOOL_IDS = ["search_drive_files", "read_drive_file", "create_google_document", "prepare_google_update"];

/**
 * Lists the backend has not shipped yet answer 404/405. Treat them as empty so the
 * screens still work against a partial backend, and log once for the developer.
 */
const reportedMissing = new Set<string>();
async function listOrEmpty<T>(path: string): Promise<T[]> {
  try {
    return await apiRequest<T[]>(path);
  } catch (error) {
    if (error instanceof ApiError && error.code === "NOT_AVAILABLE") {
      const endpoint = path.split("?")[0];
      if (!reportedMissing.has(endpoint)) {
        reportedMissing.add(endpoint);
        console.info(`[flow] ${endpoint} is not on the backend yet; showing an empty list.`);
      }
      return [];
    }
    throw error;
  }
}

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

  /**
   * Sign in with Google or LINE. Proposed API (not in contract V1.6): the backend returns an
   * authorization URL, and after consent redirects to FRONTEND_BASE_URL/?login_code=… (or
   * ?login=failed|cancelled). The one-time code is then exchanged, so no token appears in the URL.
   */
  async startSocialLogin(provider: SocialProvider): Promise<void> {
    if (usingMocks) {
      window.location.assign(`/?login_code=demo-${provider}`);
      return;
    }
    const { authorization_url } = await apiRequest<{ authorization_url: string }>("/auth/oauth/start", {
      method: "POST",
      auth: false,
      body: { provider },
    });
    window.location.assign(authorization_url);
  },

  exchangeLoginCode(code: string): Promise<LoginResult> {
    if (usingMocks) return fromMock(() => mockApi.login("owner@example.com", code));
    return apiRequest<LoginResult>("/auth/oauth/exchange", { method: "POST", auth: false, body: { code } });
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
        // Not on the backend yet: it accepts only Gemini keys and rejects these fields with 400.
        provider: "line",
        label: "Shop LINE",
        channel_secret: channelSecret,
        channel_access_token: accessToken,
      },
    }).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 400) {
        throw new ApiError(400, { code: "NOT_AVAILABLE", message: "ระบบยังไม่รองรับการเชื่อม LINE แบบนี้", details: null });
      }
      throw error;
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

  async connectAi(provider: AiConnectionInput["provider"], label: string, apiKey: string): Promise<Connection> {
    if (usingMocks) return fromMock(() => mockApi.connectAi(provider, label, apiKey));
    const connection = await apiRequest<Connection>("/connections", {
      method: "POST",
      headers: idempotent(),
      body: { provider, label, api_key: apiKey },
    });
    return apiRequest<Connection>(`/connections/${connection.id}/test`, { method: "POST" });
  },

  submitMessage(agentId: string, text: string, sessionId?: string): Promise<Execution> {
    if (usingMocks) return fromMock(() => mockApi.submitMessage(agentId, text));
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

  async listAgents(): Promise<Agent[]> {
    if (usingMocks) return fromMock(() => mockApi.listAgents());
    const agents = await apiRequest<Agent[]>("/agents?limit=100");
    const departments = savedDepartments();
    return agents.map((agent) => ({ ...agent, department: agent.department ?? departments[agent.id] }));
  },

  /** Tools this company may grant; empty until Google Drive is connected. */
  async listTools(): Promise<string[]> {
    if (usingMocks) return MOCK_TOOL_IDS;
    const tools = await apiRequest<{ id: string }[]>("/tools?limit=100");
    return tools.map((tool) => tool.id);
  },

  async createAgent(input: AgentInput): Promise<Agent> {
    if (usingMocks) return fromMock(() => mockApi.createAgent(input));
    const { department, ...body } = input;
    const agent = await apiRequest<Agent>("/agents", { method: "POST", headers: idempotent(), body });
    rememberDepartment(agent.id, department);
    return { ...agent, department };
  },

  /** Replaces an agent's configuration (PUT, If-Match version). Sends only the fields the backend accepts. */
  async updateAgent(agent: Agent, changes: Partial<AgentInput>): Promise<Agent> {
    const next = { ...agent, ...changes };
    const body = {
      name: next.name,
      instructions: next.instructions,
      model_connection_id: next.model_connection_id,
      model: next.model,
      tool_ids: next.tool_ids,
      connection_ids: next.connection_ids,
    };
    if (usingMocks) return fromMock(() => mockApi.updateAgent(agent.id, body));
    const updated = await apiRequest<Agent>(`/agents/${agent.id}`, {
      method: "PUT",
      headers: { "If-Match": `"${agent.version}"` },
      body,
    });
    return { ...updated, department: agent.department };
  },

  setAgentActive(agent: Agent, active: boolean): Promise<Agent | undefined> {
    if (usingMocks) return fromMock(() => mockApi.setAgentActive(agent.id, active));
    return apiRequest<Agent>(`/agents/${agent.id}/activation`, {
      method: "PATCH",
      headers: { "If-Match": `"${agent.version}"` },
      body: { active },
    });
  },

  getExecution(id: string): Promise<Execution> {
    if (usingMocks) return fromMock(() => mockApi.getExecution(id));
    return apiRequest<Execution>(`/executions/${id}`);
  },

  listExecutions(): Promise<Execution[]> {
    if (usingMocks) return fromMock(() => mockApi.listExecutions());
    return listOrEmpty<Execution>("/executions?limit=20");
  },

  listTasks(): Promise<Task[]> {
    if (usingMocks) return fromMock(() => mockApi.listTasks());
    return listOrEmpty<Task>("/tasks?limit=100");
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
    })
      // New tasks wait for confirmation; confirm right away so the test run starts on time.
      .then((created) =>
        apiRequest<Task>(`/tasks/${created.id}/transition`, {
          method: "POST",
          headers: idempotent(),
          body: { action: "confirm", version: created.version },
        }),
      )
      .then(() => ({ run_at: runAt }));
  },

  listApprovals(): Promise<Approval[]> {
    if (usingMocks) return fromMock(() => mockApi.listApprovals());
    return listOrEmpty<Approval>("/approvals?limit=100");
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
