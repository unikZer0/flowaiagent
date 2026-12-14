import { useState } from "react";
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

/** Creates an assistant with the grants the backend accepts. Shared with first-run setup. */
export async function createAssistant(input: AssistantDraft, setup: SetupStatus) {
  if (!setup.ai) throw new Error("ใส่ AI Key ที่หน้าการเชื่อมต่อก่อน");
  // Grant every tool the backend offers. It lists none until Google Drive is connected,
  // and tools need exactly one Google connection alongside them.
  const toolIds = setup.google ? await flowApi.listTools() : [];
  return flowApi.createAgent({
    ...input,
    model_connection_id: setup.ai.id,
    // Gemini must match GEMINI_MODEL on the backend (VITE_AI_MODEL).
    model: isAiProvider(setup.ai.provider) ? aiProvider(setup.ai.provider).model : aiProvider("gemini").model,
    tool_ids: toolIds,
    connection_ids: toolIds.length > 0 && setup.google ? [setup.google.id] : [],
  });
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
