import {
  CalendarClock,
  FileText,
  FolderSearch,
  MessageCircle,
  ShieldCheck,
  Sparkles,
  type LucideIcon,
} from "lucide-react";
import type { ExecutionStep } from "../types/api";

export const TOOL_ICONS: Record<ExecutionStep["tool"], LucideIcon> = {
  line: MessageCircle,
  drive: FolderSearch,
  docs: FileText,
  ai: Sparkles,
  schedule: CalendarClock,
  approval: ShieldCheck,
};

interface ToolIconProps {
  tool: ExecutionStep["tool"];
  size?: number;
}

export function ToolIcon({ tool, size = 18 }: ToolIconProps) {
  const Icon = TOOL_ICONS[tool];
  return <Icon size={size} strokeWidth={1.75} aria-hidden />;
}
