import { useEffect, useRef, useState } from "react";
import { useLocation } from "react-router-dom";
import { useResource } from "../../hooks/useResource";
import { flowApi } from "../../services/api/flowApi";
import { deriveSetup } from "../connections/useConnections";

export function useShellData() {
  const company = useResource(() => flowApi.getCompany());
  const approvals = useResource(() => flowApi.listApprovals(), 5000);
  const connections = useResource(() => flowApi.listConnections(), 15000);
  const pendingApprovals = approvals.data?.filter((a) => a.status === "pending").length ?? 0;
  const setupIncomplete = !connections.loading && !deriveSetup(connections.data).ready;
  return { shopName: company.data?.name ?? "", pendingApprovals, setupIncomplete };
}

/** Open/close state for the account menu at the foot of the sidebar. Closes on outside click, Escape or navigation. */
export function useAccountMenu() {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const { pathname } = useLocation();

  useEffect(() => setOpen(false), [pathname]);

  useEffect(() => {
    if (!open) return;
    const onPointer = (e: PointerEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        ref.current?.querySelector<HTMLButtonElement>(".account-trigger")?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  return { open, ref, toggle: () => setOpen((o) => !o) };
}

/** Open/close state for the mobile "More" sheet. Plays a short exit before unmounting; closes on navigation or Escape. */
export function useMoreSheet() {
  const [open, setOpen] = useState(false);
  const [closing, setClosing] = useState(false);
  const { pathname } = useLocation();

  const close = () => {
    if (!open) return;
    setOpen(false);
    setClosing(true);
    window.setTimeout(() => setClosing(false), 160);
  };

  useEffect(() => {
    setOpen(false);
    setClosing(false);
  }, [pathname]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setOpen(false);
        setClosing(true);
        window.setTimeout(() => setClosing(false), 160);
      }
    };
    document.addEventListener("keydown", onKey);
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = "";
    };
  }, [open]);

  return {
    open,
    closing,
    mounted: open || closing,
    toggle: () => (open ? close() : (setClosing(false), setOpen(true))),
    close,
  };
}
