import { type AiProviderId, aiProvider, isAiProvider } from "./aiProviders";
import { useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import type { BindingCode, Connection } from "../../types/api";

export type SetupStepId = "line" | "phone" | "google" | "ai";

export interface SetupStatus {
  line: Connection | undefined;
  phoneLinked: boolean;
  google: Connection | undefined;
  ai: Connection | undefined;
  doneCount: number;
  total: number;
  nextStep: SetupStepId | null;
}

export function deriveSetup(connections: Connection[] | null): SetupStatus {
  const list = connections ?? [];
  const ok = (c: Connection) => c.status === "connected";
  const line = list.find((c) => c.provider === "line" && ok(c));
  const phoneLinked = Boolean(line?.capabilities.includes("owner_linked"));
  const google = list.find((c) => c.provider === "google" && ok(c));
  const ai = list.find((c) => isAiProvider(c.provider) && ok(c));
  const done = [Boolean(line), phoneLinked, Boolean(google), Boolean(ai)];
  const order: SetupStepId[] = ["line", "phone", "google", "ai"];
  const nextIndex = done.findIndex((d) => !d);
  return {
    line,
    phoneLinked,
    google,
    ai,
    doneCount: done.filter(Boolean).length,
    total: done.length,
    nextStep: nextIndex === -1 ? null : order[nextIndex],
  };
}

export function useConnections() {
  const resource = useResource(() => flowApi.listConnections());
  const setup = deriveSetup(resource.data);
  const [busy, setBusy] = useState<SetupStepId | "disconnect" | null>(null);
  const [errors, setErrors] = useState<Partial<Record<SetupStepId, string>>>({});
  const [bindingCode, setBindingCode] = useState<BindingCode | null>(null);
  const [searchParams, setSearchParams] = useSearchParams();
  const [googleResult, setGoogleResult] = useState<"connected" | "failed" | null>(null);

  // Coming back from Google sign-in: remember the result once, then clean the address bar.
  const googleParam = searchParams.get("google");
  useEffect(() => {
    if (!googleParam) return;
    setGoogleResult(googleParam === "connected" ? "connected" : "failed");
    setSearchParams({}, { replace: true });
    void resource.reload();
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
    bindingCode,
    googleResult,
    dismissGoogleResult: () => setGoogleResult(null),
    connectLine: (secret: string, token: string) => {
      if (!secret.trim() || !token.trim()) {
        setErrors((e) => ({ ...e, line: "วางรหัสจาก LINE ให้ครบทั้ง 2 ช่องก่อน" }));
        return Promise.resolve();
      }
      return run("line", () => flowApi.connectLine(secret.trim(), token.trim()));
    },
    getBindingCode: () => run("phone", async () => setBindingCode(await flowApi.createBindingCode())),
    confirmPhone: () => run("phone", () => flowApi.confirmPhoneLinked()),
    connectGoogle: () => run("google", () => flowApi.connectGoogle()),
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
