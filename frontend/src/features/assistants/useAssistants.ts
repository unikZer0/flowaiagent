import { useEffect, useRef, useState } from "react";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import type { Agent, DepartmentId } from "../../types/api";
import { aiProvider, isAiProvider } from "../connections/aiProviders";
import { deriveSetup, type SetupStatus } from "../connections/useConnections";
import { DEPARTMENTS, type Department, departmentOf } from "../departments/departments";


export interface AssistantDraft {
  name: string;
  instructions: string;
  department: DepartmentId;
}

const GMAIL_TOOL_IDS = new Set(["search_gmail_messages", "read_gmail_message", "send_gmail_message"]);

function toolConnectionIds(setup: SetupStatus, toolIds: string[]): string[] {
  const connections: string[] = [];
  if (toolIds.length > 0 && setup.google) connections.push(setup.google.id);
  if (toolIds.some((id) => GMAIL_TOOL_IDS.has(id)) && setup.gmail) connections.push(setup.gmail.id);
  return connections;
}

/** Creates an assistant with the grants the backend accepts. Shared with first-run setup. */
export async function createAssistant(input: AssistantDraft, setup: SetupStatus) {
  if (!setup.ai) throw new Error("ใส่ AI Key ที่หน้าการเชื่อมต่อก่อน");
  // Grant every available tool, along with each account it uses.
  const toolIds = setup.google || setup.gmail ? await flowApi.listTools() : [];
  return flowApi.createAgent({
    ...input,
    model_connection_id: setup.ai.id,
    // Gemini must match GEMINI_MODEL on the backend (VITE_AI_MODEL).
    model: isAiProvider(setup.ai.provider) ? aiProvider(setup.ai.provider).model : aiProvider("gemini").model,
    tool_ids: toolIds,
    connection_ids: toolConnectionIds(setup, toolIds),
  });
}

/** True when the assistant cannot use Drive or Docs yet. */
export const lacksDrive = (agent: Agent) => agent.tool_ids.length === 0;

/**
 * Gives Drive/Docs tools to assistants created before Google Drive was connected.
 * Safe to call any time; does nothing without a Google connection. Returns how many were updated.
 */
let granting: Promise<number> | null = null;
export function grantDriveTools(only?: Agent[]): Promise<number> {
  // One run at a time: two overlapping runs would update the same version and conflict.
  if (!granting) granting = runGrant(only).finally(() => (granting = null));
  return granting;
}

async function runGrant(only?: Agent[]): Promise<number> {
  const setup = deriveSetup(await flowApi.listConnections());
  if (!setup.google) return 0;
  const toolIds = await flowApi.listTools();
  if (toolIds.length === 0) return 0;
  const targets = (only ?? (await flowApi.listAgents())).filter(lacksDrive);
  for (const agent of targets) {
    await flowApi.updateAgent(agent, { tool_ids: toolIds, connection_ids: toolConnectionIds(setup, toolIds) });
  }
  return targets.length;
}

export interface DepartmentGroup {
  department: Department;
  agents: Agent[];
}

export function useAssistants() {
  const agents = useResource(() => flowApi.listAgents());
  const connections = useResource(() => flowApi.listConnections());
  const setup = deriveSetup(connections.data);
  const [creating, setCreating] = useState(false);
  const [department, setDepartment] = useState<DepartmentId>("ceo");
  const [name, setName] = useState("");
  const [instructions, setInstructions] = useState("");
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [toggling, setToggling] = useState<string | null>(null);
  const [enabling, setEnabling] = useState<DepartmentId | null>(null);
  const [selectedId, setSelectedId] = useState<DepartmentId>("ceo");
  const [groupErrors, setGroupErrors] = useState<Partial<Record<DepartmentId, string>>>({});
  const [granting, setGranting] = useState<string | null>(null);
  const [grantError, setGrantError] = useState<string | null>(null);
  const [switchingModel, setSwitchingModel] = useState<string | null>(null);
  const modelConnections = (connections.data ?? []).filter((connection) =>
    connection.status === "connected" && (connection.provider === "gemini" || connection.provider === "openai"),
  );

  async function switchModel(agent: Agent, connectionId: string) {
    const connection = modelConnections.find((item) => item.id === connectionId);
    if (!connection || !isAiProvider(connection.provider) || switchingModel) return;
    setSwitchingModel(agent.id);
    setGrantError(null);
    try {
      await flowApi.updateAgent(agent, {
        model_connection_id: connection.id,
        model: aiProvider(connection.provider).model,
      });
      await agents.reload();
    } catch (err) {
      setGrantError(err instanceof Error ? err.message : "Could not change the model");
    } finally {
      setSwitchingModel(null);
    }
  }

  // Once Drive is connected, quietly upgrade assistants that were made without it.
  const autoGranted = useRef(false);
  const needsGrant = Boolean(setup.google) && (agents.data ?? []).some(lacksDrive);
  useEffect(() => {
    if (!needsGrant || autoGranted.current) return;
    autoGranted.current = true;
    grantDriveTools()
      .then((count) => (count > 0 ? agents.reload() : undefined))
      .catch(() => undefined); // The row offers a manual button if this fails.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [needsGrant]);

  /** Manual retry for one assistant. */
  async function grantDrive(agent: Agent) {
    setGranting(agent.id);
    setGrantError(null);
    try {
      await grantDriveTools([agent]);
      await agents.reload();
    } catch (err) {
      setGrantError(err instanceof Error ? err.message : "ให้สิทธิ์ไม่สำเร็จ ลองอีกครั้ง");
    } finally {
      setGranting(null);
    }
  }

  const list = agents.data ?? [];
  const groups: DepartmentGroup[] = [...DEPARTMENTS, departmentOf("other")]
    .map((d) => ({ department: d, agents: list.filter((a) => departmentOf(a.department).id === d.id) }))
    .filter((g) => g.department.id !== "other" || g.agents.length > 0);

  function startNew(departmentId: DepartmentId = "ceo", useTemplate = true) {
    const d = departmentOf(departmentId);
    setDepartment(departmentId);
    setName(useTemplate ? d.template.name : "");
    setInstructions(useTemplate ? d.template.instructions : "");
    setFormError(null);
    setCreating(true);
  }

  function chooseDepartment(id: DepartmentId) {
    const prev = departmentOf(department).template;
    const next = departmentOf(id).template;
    // Swap in the new template only if the owner hasn't written their own text yet.
    if (!name.trim() || name === prev.name) setName(next.name);
    if (!instructions.trim() || instructions === prev.instructions) setInstructions(next.instructions);
    setDepartment(id);
  }

  async function create(input: AssistantDraft) {
    await createAssistant(input, setup);
    await agents.reload();
  }

  async function save() {
    if (!name.trim() || !instructions.trim()) {
      setFormError("ตั้งชื่อผู้ช่วย และบอกว่าจะให้ช่วยอะไร");
      return;
    }
    setSaving(true);
    setFormError(null);
    try {
      await create({ name: name.trim(), instructions: instructions.trim(), department });
      setCreating(false);
    } catch (err) {
      setFormError(err instanceof Error ? err.message : "บันทึกไม่สำเร็จ ลองอีกครั้ง");
    } finally {
      setSaving(false);
    }
  }

  /** One tap: switch on the department's ready-made assistant. */
  async function enableTemplate(d: Department) {
    setEnabling(d.id);
    setGroupErrors((e) => ({ ...e, [d.id]: undefined }));
    try {
      await create({ ...d.template, department: d.id });
    } catch (err) {
      setGroupErrors((e) => ({ ...e, [d.id]: err instanceof Error ? err.message : "เปิดใช้ไม่สำเร็จ ลองอีกครั้ง" }));
    } finally {
      setEnabling(null);
    }
  }

  async function toggle(agent: Agent) {
    setToggling(agent.id);
    try {
      await flowApi.setAgentActive(agent, !agent.active);
      await agents.reload();
    } finally {
      setToggling(null);
    }
  }

  return {
    loading: agents.loading,
    error: agents.error,
    reload: agents.reload,
    groups,
    selected: groups.find((g) => g.department.id === selectedId) ?? groups[0],
    select: setSelectedId,
    activeCount: list.filter((a) => a.active).length,
    aiReady: Boolean(setup.ai),
    driveConnected: Boolean(setup.google),
    granting,
    grantError,
    grantDrive,
    modelConnections,
    switchingModel,
    switchModel,
    creating,
    department,
    chooseDepartment,
    name,
    setName,
    instructions,
    setInstructions,
    saving,
    formError,
    toggling,
    enabling,
    groupErrors,
    startNew,
    cancel: () => setCreating(false),
    save,
    enableTemplate,
    toggle,
  };
}
