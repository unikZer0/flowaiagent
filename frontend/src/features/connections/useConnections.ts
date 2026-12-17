import { type AiProviderId, aiProvider, isAiProvider } from "./aiProviders";
import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useResource } from "../../hooks/useResource";
import { grantDriveTools } from "../assistants/useAssistants";
import { flowApi, usingMocks } from "../../services/api/flowApi";
import { ownerLinkedHere, rememberOwnerLinked } from "../lineConnect/lineChallenge";
import type { Connection } from "../../types/api";

export type SetupStepId = "line" | "phone" | "google" | "ai";

/** Where to come back to after Google's consent page ("/connections" or "/start"). */
const GOOGLE_RETURN_KEY = "flow.googleReturn";
/** Read during render, so it must not change anything; the result handler clears it. */
export function googleReturnPath(): string {
  return sessionStorage.getItem(GOOGLE_RETURN_KEY) === "/start" ? "/start" : "/connections";
}

export type GoogleResult = "connected" | "cancelled" | "failed";

export interface SetupStatus {
  line: Connection | undefined;
  phoneLinked: boolean;
  google: Connection | undefined;
  gmail: Connection | undefined;
  ai: Connection | undefined;
  doneCount: number;
  total: number;
  nextStep: SetupStepId | null;
  /** Assistants can work: an AI key and Google Drive are connected. LINE is extra on top. */
  ready: boolean;
  /** The first missing step that `ready` needs, if any. */
  nextRequired: "google" | "ai" | null;
}

export function deriveSetup(connections: Connection[] | null): SetupStatus {
  const list = connections ?? [];
  const ok = (c: Connection) => c.status === "connected";
  const line = list.find((c) => c.provider === "line" && ok(c));
  const phoneLinked = Boolean(line?.capabilities.includes("owner_linked")) || ownerLinkedHere(line?.id);
  const google = list.find((c) => c.provider === "google" && ok(c));
  const gmail = list.find((c) => c.provider === "gmail" && ok(c));
  const ai = list.find((c) => isAiProvider(c.provider) && ok(c));
  const done = [Boolean(line), phoneLinked, Boolean(google), Boolean(ai)];
  const order: SetupStepId[] = ["line", "phone", "google", "ai"];
  const nextIndex = done.findIndex((d) => !d);
  return {
    line,
    phoneLinked,
    google,
    gmail,
    ai,
    doneCount: done.filter(Boolean).length,
    total: done.length,
    nextStep: nextIndex === -1 ? null : order[nextIndex],
    ready: Boolean(google && ai),
    nextRequired: !google ? "google" : !ai ? "ai" : null,
  };
}

export function useConnections() {
  const resource = useResource(() => flowApi.listConnections());
  const setup = deriveSetup(resource.data);
  const [busy, setBusy] = useState<SetupStepId | "disconnect" | null>(null);
  const [errors, setErrors] = useState<Partial<Record<SetupStepId, string>>>({});
  const [searchParams, setSearchParams] = useSearchParams();
  const [googleResult, setGoogleResult] = useState<GoogleResult | null>(null);

  // Coming back from Google sign-in: remember the result once, then clean the address bar.
  const googleParam = searchParams.get("google");
  useEffect(() => {
    if (!googleParam) return;
    sessionStorage.removeItem(GOOGLE_RETURN_KEY);
    const result: GoogleResult = googleParam === "connected" || googleParam === "cancelled" ? googleParam : "failed";
    setGoogleResult(result);
    setSearchParams({}, { replace: true });
    void resource.reload().then(() => {
      // Assistants made before Drive was connected get the Drive tools now.
      if (result === "connected") void grantDriveTools();
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [googleParam]);

  async function run(step: SetupStepId | "disconnect", action: () => Promise<unknown>) {
    setBusy(step);
    if (step !== "disconnect") setErrors((e) => ({ ...e, [step]: undefined }));
    try {
      await action();
      await resource.reload();
    } catch (err) {
      const message = err instanceof Error ? err.message : "เกิดข้อผิดพลาด ลองอีกครั้ง";
      if (step !== "disconnect") setErrors((e) => ({ ...e, [step]: message }));
    } finally {
      setBusy(null);
    }
  }

  return {
    loading: resource.loading,
    loadError: resource.error,
    reload: resource.reload,
    setup,
    busy,
    errors,
    googleResult,
    dismissGoogleResult: () => setGoogleResult(null),
    connectLine: (secret: string, token: string) => {
      if (!secret.trim() || !token.trim()) {
        setErrors((e) => ({ ...e, line: "วางรหัสจาก LINE ให้ครบทั้ง 2 ช่องก่อน" }));
        return Promise.resolve();
      }
      return run("line", () => flowApi.connectLine(secret.trim(), token.trim()));
    },
    confirmPhone: () =>
      run("phone", async () => {
        if (usingMocks) await flowApi.confirmPhoneLinked();
        else if (setup.line) rememberOwnerLinked(setup.line.id);
      }),
    connectGoogle: () => {
      sessionStorage.setItem(GOOGLE_RETURN_KEY, window.location.pathname);
      return run("google", () => flowApi.connectGoogle());
    },
    connectAi: (provider: AiProviderId, key: string) => {
      if (!key.trim()) {
        setErrors((e) => ({ ...e, ai: "วาง Key ของคุณก่อน" }));
        return Promise.resolve();
      }
      return run("ai", () => flowApi.connectAi(provider, aiProvider(provider).name, key));
    },
    disconnect: (id: string) => run("disconnect", () => flowApi.disconnect(id)),
  };
}

export type ConnectionsModel = ReturnType<typeof useConnections>;
