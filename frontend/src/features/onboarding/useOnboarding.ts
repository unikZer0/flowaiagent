import { useEffect, useState } from "react";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import type { DepartmentId } from "../../types/api";
import { createAssistant, grantDriveTools } from "../assistants/useAssistants";
import { useConnections } from "../connections/useConnections";
import { departmentOf } from "../departments/departments";

export type OnboardingStep = 0 | 1 | 2;
export const STEP_LABELS = ["เลือกผู้ช่วย", "เชื่อมต่อ", "พร้อมใช้"] as const;

// Survives the trip to Google's consent page, so setup resumes where the owner left it.
const PROGRESS_KEY = "flow.onboarding";
function savedProgress(): { step: OnboardingStep; picked: DepartmentId[] } | null {
  try {
    const saved = JSON.parse(sessionStorage.getItem(PROGRESS_KEY) ?? "null");
    return saved && (saved.step === 0 || saved.step === 1) && Array.isArray(saved.picked) ? saved : null;
  } catch {
    return null;
  }
}

/** First-run setup: pick assistants, connect, then switch the picked assistants on. */
export function useOnboarding() {
  const connections = useConnections();
  const agents = useResource(() => flowApi.listAgents());
  const [step, setStep] = useState<OnboardingStep>(() => savedProgress()?.step ?? 0);
  const [picked, setPicked] = useState<DepartmentId[]>(() => savedProgress()?.picked ?? ["ceo"]);

  useEffect(() => {
    if (step === 2) sessionStorage.removeItem(PROGRESS_KEY);
    else sessionStorage.setItem(PROGRESS_KEY, JSON.stringify({ step, picked }));
  }, [step, picked]);
  const [finishing, setFinishing] = useState(false);
  const [finishError, setFinishError] = useState<string | null>(null);

  const togglePick = (id: DepartmentId) =>
    setPicked((list) => (list.includes(id) ? list.filter((d) => d !== id) : [...list, id]));

  /** Turns on a ready-made assistant for each picked department that has none yet. */
  async function finish() {
    setStep(2);
    const setup = connections.setup;
    if (!setup.ai) return;
    setFinishing(true);
    setFinishError(null);
    try {
      const existing = new Set((agents.data ?? []).map((a) => departmentOf(a.department).id));
      for (const id of picked) {
        if (existing.has(id)) continue;
        const d = departmentOf(id);
        await createAssistant({ ...d.template, department: id }, setup);
      }
      // Assistants that already existed without Drive get it too.
      await grantDriveTools();
      await agents.reload();
    } catch (err) {
      setFinishError(err instanceof Error ? err.message : "เปิดผู้ช่วยไม่สำเร็จ ลองอีกครั้ง");
    } finally {
      setFinishing(false);
    }
  }

  const first = departmentOf(picked[0] ?? "ceo");

  return {
    step,
    setStep,
    picked,
    togglePick,
    connections,
    setupDone: connections.setup.ready,
    aiReady: Boolean(connections.setup.ai),
    finish,
    finishing,
    finishError,
    tryThis: first.example.ask,
  };
}
