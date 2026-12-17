// Demo data for building and pitching the UI before the backend exists.
// Everything here is synthetic and labelled "Demo data" in the app.
import type {
  Agent,
  Approval,
  BindingCode,
  Company,
  Connection,
  Execution,
  ExecutionStep,
  Task,
  TaskAction,
} from "../../types/api";

const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString();
const nextMorning = () => {
  const d = new Date();
  d.setDate(d.getDate() + (d.getHours() >= 8 ? 1 : 0));
  d.setHours(8, 0, 0, 0);
  return d.toISOString();
};
const minutesFromNow = (m: number) => new Date(Date.now() + m * 60_000).toISOString();

// Sample data is for UI work only; it starts fully connected.
const READY_CONNECTIONS: Connection[] = [
  { id: "cn-line", provider: "line", label: "LINE ร้านบ้านชานมไข่มุก", status: "connected", capabilities: ["receive_messages", "send_messages", "owner_linked"] },
  { id: "cn-google", provider: "google", label: "Google Drive", status: "connected", capabilities: ["drive.read", "docs.write"] },
  { id: "cn-ai", provider: "gemini", label: "Google Gemini", status: "connected", capabilities: ["model"] },
];

let idCounter = 100;
const nextId = (prefix: string) => `${prefix}-${++idCounter}`;

interface Store {
  company: Company;
  connections: Connection[];
  agents: Agent[];
  executions: Execution[];
  tasks: Task[];
  approvals: Approval[];
}

const store: Store = {
  company: { id: "co-1", name: "ร้านบ้านชานมไข่มุก", timezone: "Asia/Bangkok" },
  connections: READY_CONNECTIONS.map((c) => ({ ...c, capabilities: [...c.capabilities] })),
  agents: [
    {
      id: "ag-1",
      name: "AI ผู้บริหาร",
      department: "ceo",
      instructions:
        "สรุปภาพรวมธุรกิจจากเอกสารใน Google Drive ให้สั้น และบอกให้ชัดว่าเรื่องไหนที่เจ้าของต้องตัดสินใจ",
      model_connection_id: "",
      model: "gemini-2.5-flash",
      tool_ids: ["search_drive_files", "read_drive_file", "create_google_document", "prepare_google_update"],
      connection_ids: [],
      active: true,
      version: 1,
    },
    {
      id: "ag-2",
      name: "AI โครงการ",
      department: "project",
      instructions:
        "ติดตามแผนงานและเอกสารโครงการ หาวันที่ที่ไม่ตรงกัน งานที่ล่าช้า และเสนอวิธีแก้ ถามก่อนแก้เอกสารทุกครั้ง",
      model_connection_id: "",
      model: "gemini-2.5-flash",
      tool_ids: ["search_drive_files", "read_drive_file", "create_google_document", "prepare_google_update"],
      connection_ids: [],
      active: true,
      version: 1,
    },
    {
      id: "ag-3",
      name: "AI ขาย",
      department: "sales",
      instructions: "สรุปยอดขายและใบเสนอราคาจากไฟล์ในโฟลเดอร์ขาย แจ้งลูกค้าที่ควรติดตาม",
      model_connection_id: "",
      model: "gemini-2.5-flash",
      tool_ids: ["search_drive_files", "read_drive_file", "create_google_document"],
      connection_ids: [],
      active: false,
      version: 1,
    },
  ],
  executions: [
    {
      id: "ex-41",
      agent_id: "ag-1",
      task_id: null,
      status: "completed",
      created_at: minutesAgo(52),
      result_ref: "drive:doc:report-41",
      error_code: null,
      channel: "line",
      request:
        "อ่านเอกสารโครงการใน Drive บอกว่ามีเรื่องอะไรที่ต้องตัดสินใจ แล้วทำรายงานสรุปให้หน่อย",
      result: {
        title: "เรื่องที่ต้องตัดสินใจ – โครงการสาขา 2 (สรุป)",
        url: "https://docs.google.com/document/d/demo-report",
      },
      steps: [
        { id: "s1", tool: "line", label: "ได้รับข้อความจาก LINE แล้ว", state: "done", at: minutesAgo(52) },
        { id: "s2", tool: "drive", label: "ค้นหาใน Drive ของคุณ", detail: "พบไฟล์โครงการ 3 ไฟล์", state: "done", at: minutesAgo(52) },
        { id: "s3", tool: "drive", label: "อ่านไฟล์", detail: "แผนสาขา 2, ใบเสนอราคาซัพพลายเออร์, ตารางงบประมาณ", state: "done", at: minutesAgo(51) },
        { id: "s4", tool: "ai", label: "สรุปเรื่องที่คุณต้องตัดสินใจ", detail: "4 เรื่อง", state: "done", at: minutesAgo(51) },
        { id: "s5", tool: "docs", label: "เขียนรายงานใน Google Docs", state: "done", at: minutesAgo(50) },
        { id: "s6", tool: "line", label: "ส่งลิงก์ให้คุณใน LINE", state: "done", at: minutesAgo(50) },
      ],
    },
    {
      id: "ex-40",
      agent_id: "ag-2",
      task_id: null,
      status: "failed",
      created_at: minutesAgo(190),
      result_ref: null,
      error_code: "CONNECTION_INVALID",
      channel: "line",
      request: "สรุปรายการราคาซัพพลายเออร์ของสัปดาห์ที่แล้วให้หน่อย",
      steps: [
        { id: "s1", tool: "line", label: "ได้รับข้อความจาก LINE แล้ว", state: "done", at: minutesAgo(190) },
        { id: "s2", tool: "drive", label: "เปิด Drive ของคุณไม่ได้", detail: "สิทธิ์เข้าถึง Google หมดอายุ เชื่อม Google Drive ใหม่ แล้วสั่งอีกครั้ง", state: "failed", at: minutesAgo(190) },
      ],
    },
    {
      id: "ex-38",
      agent_id: "ag-1",
      task_id: "tk-1",
      status: "completed",
      created_at: minutesAgo(310),
      result_ref: "drive:doc:brief-38",
      error_code: null,
      channel: "routine",
      request: "สรุปเช้าสำหรับเจ้าของร้าน (ทุกวัน เวลา 08:00 น.)",
      result: {
        title: "Brief เช้านี้ – ร้านบ้านชานมไข่มุก",
        url: "https://docs.google.com/document/d/demo-brief",
        summary: "ยอดขายเมื่อวาน 18,450 บาท · วัตถุดิบใกล้หมด 2 รายการ (ไข่มุก, นมสด) · รอคุณอนุมัติ 1 เรื่อง",
      },
      steps: [
        { id: "s1", tool: "schedule", label: "เริ่มตามเวลาที่ตั้งไว้", state: "done", at: minutesAgo(310) },
        { id: "s2", tool: "drive", label: "อ่านยอดขายและสต็อกเมื่อวาน", detail: "2 ไฟล์", state: "done", at: minutesAgo(310) },
        { id: "s3", tool: "ai", label: "สรุปเรื่องสำคัญ", detail: "3 เรื่อง", state: "done", at: minutesAgo(309) },
        { id: "s4", tool: "docs", label: "เขียน Brief ใน Google Docs", state: "done", at: minutesAgo(309) },
        { id: "s5", tool: "line", label: "ส่งให้คุณใน LINE", state: "done", at: minutesAgo(309) },
      ],
    },
  ],
  tasks: [
    {
      id: "tk-1",
      agent_id: "ag-1",
      title: "สรุปเช้าสำหรับเจ้าของร้าน",
      instruction_ref: "drive:doc:instructions-1",
      schedule: { kind: "recurring", cron: "0 8 * * *", timezone: "Asia/Bangkok" },
      schedule_text: "ทุกวัน เวลา 08:00 น.",
      status: "active",
      next_run_at: nextMorning(),
      version: 2,
      last_run: null,
    },
    {
      id: "tk-7",
      agent_id: "ag-2",
      title: "สรุปความคืบหน้าโครงการประจำสัปดาห์",
      instruction_ref: "drive:doc:instructions-7",
      schedule: { kind: "recurring", cron: "0 8 * * 1", timezone: "Asia/Bangkok" },
      schedule_text: "ทุกวันจันทร์ เวลา 08:00 น.",
      status: "pending_confirmation",
      next_run_at: null,
      version: 1,
      last_run: null,
    },
    {
      id: "tk-3",
      agent_id: "ag-2",
      title: "ตรวจเอกสารสิ้นเดือน",
      instruction_ref: "drive:doc:instructions-3",
      schedule: { kind: "recurring", cron: "0 18 28 * *", timezone: "Asia/Bangkok" },
      schedule_text: "ทุกวันที่ 28 เวลา 18:00 น.",
      status: "paused",
      next_run_at: null,
      version: 3,
      last_run: { at: minutesAgo(60 * 24 * 13), status: "completed" },
    },
  ],
  approvals: [
    {
      id: "ap-12",
      execution_id: "ex-39",
      agent_id: "ag-2",
      action_type: "docs.update",
      proposal_ref: "drive:proposal:12",
      action_digest: "sha256:demo12",
      status: "pending",
      expires_at: minutesFromNow(60 * 70),
      version: 1,
      requested_at: minutesAgo(8),
      document: { title: "แผนเปิดสาขา 2", url: "https://docs.google.com/document/d/demo-plan" },
      summary: "เสนอแก้ 3 จุด เพื่อให้แผนชัดขึ้น และแก้วันที่ที่ไม่ตรงกับใบเสนอราคา",
      changes: [
        {
          section: "ระยะเวลา",
          before: "ตกแต่งร้านเสร็จ 15 มกราคม",
          after: "ตกแต่งร้านเสร็จ 22 มกราคม (ใบเสนอราคาระบุว่าใช้เวลา 3 สัปดาห์นับจาก 1 มกราคม)",
        },
        {
          section: "งบประมาณ",
          before: "อุปกรณ์: ประมาณ 180,000 บาท",
          after: "อุปกรณ์: 186,500 บาท (เครื่องซีลแก้ว 42,000 + ตู้เย็น 61,500 + ชุดเครื่องปั่น 83,000)",
        },
        {
          section: "พนักงาน",
          before: "จ้างพนักงานก่อนเปิดร้าน",
          after: "จ้างพนักงาน 2 คนภายใน 8 มกราคม เพื่อให้ฝึกงาน 1 สัปดาห์ก่อนเปิดร้าน",
        },
      ],
    },
  ],
};

const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value)) as T;
/** Set localStorage "flow.mockDelay" (e.g. 8) to slow demo responses and see loading states. */
const delayFactor = () => Number(localStorage.getItem("flow.mockDelay") ?? 1) || 1;
const wait = (ms = 350) => new Promise((resolve) => setTimeout(resolve, ms * delayFactor()));

export const mockApi = {
  async login(email: string, password: string) {
    await wait();
    if (!email.includes("@") || password.length < 1) {
      throw Object.assign(new Error("ข้อมูลเข้าสู่ระบบไม่ถูกต้อง"), { status: 401 });
    }
    return { access_token: "demo-token", token_type: "Bearer" as const, expires_in: 86400 };
  },

  async getCompany() {
    await wait(150);
    return clone(store.company);
  },

  async listConnections() {
    await wait(200);
    return clone(store.connections);
  },

  async connectLine(label: string) {
    await wait(900);
    const connection: Connection = {
      id: nextId("cn"),
      provider: "line",
      label,
      status: "connected",
      capabilities: ["receive_messages", "send_messages"],
    };
    store.connections = store.connections.filter((c) => c.provider !== "line").concat(connection);
    return clone(connection);
  },

  async createBindingCode(): Promise<BindingCode> {
    await wait(300);
    return { code: String(Math.floor(100000 + Math.random() * 900000)), expires_at: minutesFromNow(10) };
  },

  async confirmPhoneLinked() {
    await wait(500);
    const line = store.connections.find((c) => c.provider === "line");
    if (line && !line.capabilities.includes("owner_linked")) line.capabilities.push("owner_linked");
  },

  async connectGoogle() {
    await wait(1100);
    const connection: Connection = {
      id: nextId("cn"),
      provider: "google",
      label: "Google Drive",
      status: "connected",
      capabilities: ["drive.read", "docs.write"],
    };
    store.connections = store.connections.filter((c) => c.provider !== "google").concat(connection);
    return clone(connection);
  },

  async connectAi(provider: Connection["provider"], label: string, apiKey: string) {
    await wait(1000);
    if (apiKey.trim().length < 12) {
      throw Object.assign(new Error("Key นี้ใช้ไม่ได้ ลองคัดลอก Key ทั้งหมดแล้ววางใหม่อีกครั้ง"), {
        status: 422,
      });
    }
    const connection: Connection = {
      id: nextId("cn"),
      provider,
      label,
      status: "connected",
      capabilities: ["model"],
    };
    store.connections = store.connections
      .filter((c) => !c.capabilities.includes("model"))
      .concat(connection);
    return clone(connection);
  },

  async disconnect(id: string) {
    await wait(400);
    store.connections = store.connections.filter((c) => c.id !== id);
  },

  async listAgents() {
    await wait(200);
    return clone(store.agents);
  },

  async createAgent(input: Partial<Agent> & Pick<Agent, "name" | "instructions">) {
    await wait(500);
    const agent: Agent = {
      ...store.agents[0],
      tool_ids: [],
      connection_ids: [],
      ...input,
      id: nextId("ag"),
      active: true,
      version: 1,
    };
    store.agents.push(agent);
    return clone(agent);
  },

  async updateAgent(id: string, body: Partial<Agent>) {
    await wait(300);
    const agent = store.agents.find((a) => a.id === id);
    if (!agent) throw Object.assign(new Error("ไม่พบผู้ช่วยนี้"), { status: 404 });
    Object.assign(agent, body, { version: agent.version + 1 });
    return clone(agent);
  },

  async setAgentActive(id: string, active: boolean) {
    await wait(300);
    const agent = store.agents.find((a) => a.id === id);
    if (agent) {
      agent.active = active;
      agent.version += 1;
    }
    return clone(agent);
  },

  async listExecutions() {
    await wait(150);
    return clone(
      [...store.executions].sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at)),
    );
  },

  async listTasks() {
    await wait(200);
    return clone(store.tasks.filter((t) => t.status !== "cancelled"));
  },

  async transitionTask(id: string, action: TaskAction) {
    await wait(400);
    const task = store.tasks.find((t) => t.id === id);
    if (!task) throw Object.assign(new Error("ไม่พบ Brief นี้แล้ว"), { status: 404 });
    const next: Record<TaskAction, Task["status"]> = {
      confirm: "active",
      resume: "active",
      pause: "paused",
      cancel: "cancelled",
    };
    task.status = next[action];
    task.version += 1;
    task.next_run_at = task.status === "active" ? nextMonday8() : null;
    if (action === "confirm") {
      store.executions
        .filter((e) => e.status === "waiting_for_information" && e.steps?.some((s) => s.tool === "schedule"))
        .forEach((e) => {
          e.steps?.forEach((s) => (s.state = "done"));
          e.steps?.push({ id: "st-cf", tool: "schedule", label: "บันทึก Brief แล้ว", detail: task.schedule_text, state: "done", at: new Date().toISOString() });
          e.status = "completed";
        });
    }
    return clone(task);
  },

  /** Creates a one-time copy of a routine that runs in one minute (for live demos). */
  async scheduleTestRun(id: string) {
    await wait(400);
    const task = store.tasks.find((t) => t.id === id);
    if (!task) throw Object.assign(new Error("ไม่พบ Brief นี้แล้ว"), { status: 404 });
    const runAt = new Date(Date.now() + 60_000).toISOString();
    setTimeout(() => {
      const execution: Execution = {
        id: nextId("ex"),
        agent_id: task.agent_id,
        task_id: task.id,
        status: "queued",
        created_at: new Date().toISOString(),
        result_ref: null,
        error_code: null,
        channel: "routine",
        request: `${task.title} (${task.schedule_text ?? "Brief"})`,
        steps: [
          { tool: "schedule", label: "เริ่มตามเวลาที่ตั้งไว้" },
          { tool: "drive", label: "ตรวจว่าเอกสารไหนเปลี่ยน", detail: "มี 2 ไฟล์ที่เปลี่ยนตั้งแต่สัปดาห์ก่อน" },
          { tool: "ai", label: "สรุปเรื่องสำคัญ" },
          { tool: "docs", label: "เขียนสรุปประจำสัปดาห์" },
          { tool: "line", label: "ส่งให้คุณใน LINE" },
        ].map((step, index) => ({ ...step, tool: step.tool as ExecutionStep["tool"], id: `st-${index}`, state: "waiting" as const })),
      };
      store.executions.unshift(execution);
      advance(execution, 0, "report");
    }, 60_000);
    return { run_at: runAt };
  },

  async listApprovals() {
    await wait(200);
    return clone(store.approvals);
  },

  async decideApproval(id: string, decision: "approve" | "reject") {
    await wait(600);
    const approval = store.approvals.find((a) => a.id === id);
    if (!approval) throw Object.assign(new Error("ไม่พบคำขอนี้แล้ว"), { status: 404 });
    if (approval.status !== "pending") {
      throw Object.assign(new Error("มีคนตอบคำขอนี้ไปแล้ว"), { status: 409 });
    }
    approval.status = decision === "approve" ? "approved" : "rejected";
    approval.version += 1;
    const execution = store.executions.find((e) => e.id === approval.execution_id);
    if (execution?.steps) {
      execution.steps.forEach((step) => (step.state = "done"));
      if (decision === "approve") {
        execution.steps.push({ id: "st-ok", tool: "docs", label: "แก้เอกสารหลังคุณอนุมัติแล้ว", detail: `แก้ ${approval.changes?.length ?? 0} จุด`, state: "done", at: new Date().toISOString() });
        execution.status = "completed";
        execution.result_ref = approval.proposal_ref;
        execution.result = approval.document;
      } else {
        execution.steps.push({ id: "st-no", tool: "approval", label: "คุณไม่อนุมัติ จึงไม่มีการแก้ไขใดๆ", state: "done", at: new Date().toISOString() });
        execution.status = "cancelled";
      }
    }
    return clone(approval);
  },

  /** Demo only: plays a LINE request through the same steps the real agent reports. */
  simulateLineRequest(kind: "report" | "routine" | "approval") {
    startScript(kind, kind === "report" ? "ag-1" : "ag-2", "line");
  },

  /** A web chat message runs the Drive → Docs script, so the "thinking" UI can be built without a backend. */
  async submitMessage(agentId: string, text: string) {
    await wait(500);
    const execution = startScript("report", agentId, "web", text);
    return clone(execution);
  },

  async getExecution(id: string) {
    await wait(120);
    const execution = store.executions.find((e) => e.id === id);
    if (!execution) throw Object.assign(new Error("ไม่พบงานนี้"), { status: 404 });
    return clone(execution);
  },
};

function startScript(kind: "report" | "routine" | "approval", agentId: string, channel: "line" | "web", request?: string) {
  const script = DEMO_SCRIPTS[kind];
  const execution: Execution = {
    id: nextId("ex"),
    agent_id: agentId,
    task_id: null,
    status: "queued",
    created_at: new Date().toISOString(),
    result_ref: null,
    error_code: null,
    channel,
    request: request ?? script.request,
    // A web message neither comes in nor goes out through LINE.
    steps: script.steps
      .filter((step) => channel !== "web" || step.tool !== "line")
      .map((step, index) => ({ ...step, id: `st-${index}`, state: "waiting" })),
  };
  store.executions.unshift(execution);
  advance(execution, 0, kind);
  return execution;
}

type ScriptStep = Omit<ExecutionStep, "id" | "state" | "at">;

const DEMO_SCRIPTS: Record<"report" | "routine" | "approval", { request: string; steps: ScriptStep[] }> = {
  report: {
    request:
      "ช่วยอ่านเอกสารโครงการที่อยู่ใน Google Drive วิเคราะห์ว่ามีเรื่องอะไรที่ผมต้องตัดสินใจ แล้วสร้างรายงานสรุปให้หน่อย",
    steps: [
      { tool: "line", label: "ได้รับข้อความจาก LINE แล้ว" },
      { tool: "drive", label: "ค้นหาใน Drive ของคุณ", detail: "พบไฟล์โครงการ 3 ไฟล์" },
      { tool: "drive", label: "อ่านไฟล์", detail: "แผนสาขา 2, ใบเสนอราคาซัพพลายเออร์, ตารางงบประมาณ" },
      { tool: "ai", label: "วิเคราะห์เรื่องที่ต้องตัดสินใจ", detail: "พบ 4 เรื่อง" },
      { tool: "docs", label: "สร้างรายงานใน Google Docs" },
      { tool: "line", label: "ส่งลิงก์ให้คุณใน LINE" },
    ],
  },
  routine: {
    request: "ทุกวันจันทร์ตอน 8 โมงเช้า ช่วยตรวจสอบเอกสารโครงการที่มีการอัปเดต แล้วสรุปเรื่องสำคัญให้ผมด้วย",
    steps: [
      { tool: "line", label: "ได้รับข้อความจาก LINE แล้ว" },
      { tool: "schedule", label: "เสนอ Brief", detail: "ทุกวันจันทร์ เวลา 08:00 น." },
      { tool: "approval", label: "รอคุณยืนยัน Brief" },
    ],
  },
  approval: {
    request: "ช่วยตรวจสอบเอกสารแผนงานนี้ เสนอสิ่งที่ควรปรับปรุง และถามผมก่อนแก้ไขเอกสารต้นฉบับ",
    steps: [
      { tool: "line", label: "ได้รับข้อความจาก LINE แล้ว" },
      { tool: "drive", label: "อ่านแผนงาน", detail: "แผนเปิดสาขา 2" },
      { tool: "ai", label: "หาจุดที่ควรปรับปรุง", detail: "3 จุด" },
      { tool: "approval", label: "ขออนุมัติจากคุณก่อนแก้เอกสาร" },
    ],
  },
};

function advance(execution: Execution, index: number, kind: "report" | "routine" | "approval") {
  const steps = execution.steps ?? [];
  setTimeout(() => {
    execution.status = "running";
    steps.forEach((step, i) => {
      if (i < index) step.state = "done";
      if (i === index) {
        step.state = "current";
        step.at = new Date().toISOString();
      }
    });
    const last = index === steps.length - 1;
    if (last && kind === "approval") {
      execution.status = "waiting_for_approval";
      const sample = store.approvals.find((a) => a.id === "ap-12");
      if (sample) {
        store.approvals.unshift({
          ...clone(sample),
          id: nextId("ap"),
          execution_id: execution.id,
          agent_id: execution.agent_id,
          status: "pending",
          version: 1,
          requested_at: new Date().toISOString(),
          expires_at: minutesFromNow(60 * 72),
        });
      }
      return;
    }
    if (last && kind === "routine") {
      execution.status = "waiting_for_information";
      store.tasks.unshift({
        id: nextId("tk"),
        agent_id: "ag-2",
        title: "สรุปเอกสารโครงการทุกวันจันทร์",
        instruction_ref: "drive:doc:instructions-new",
        schedule: { kind: "recurring", cron: "0 8 * * 1", timezone: "Asia/Bangkok" },
        schedule_text: "ทุกวันจันทร์ เวลา 08:00 น.",
        status: "pending_confirmation",
        next_run_at: null,
        version: 1,
        last_run: null,
      });
      return;
    }
    if (last) {
      setTimeout(() => {
        steps[index].state = "done";
        execution.status = "completed";
        execution.result_ref = "drive:doc:report-new";
        execution.result = execution.task_id
          ? { title: "สรุปความคืบหน้าโครงการประจำสัปดาห์", url: "https://docs.google.com/document/d/demo-weekly" }
          : { title: "เรื่องที่ต้องตัดสินใจ – โครงการสาขา 2 (สรุป)", url: "https://docs.google.com/document/d/demo-report" };
      }, 1600);
      return;
    }
    advance(execution, index + 1, kind);
  }, index === 0 ? 600 : 1900);
}

function nextMonday8() {
  const d = new Date();
  const day = d.getDay();
  const add = ((8 - day) % 7) || 7;
  d.setDate(d.getDate() + add);
  d.setHours(8, 0, 0, 0);
  return d.toISOString();
}
