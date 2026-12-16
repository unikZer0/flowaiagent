import type { Task } from "../../types/api";

export function formatRunTime(value: string, timezone: string): string {
  return new Intl.DateTimeFormat("th-TH", {
    dateStyle: "medium",
    timeStyle: "medium",
    timeZone: timezone,
  }).format(new Date(value));
}

export function scheduleFrequency(task: Task): string {
  return task.schedule.kind === "once" ? "ครั้งเดียว" : "ทำซ้ำ";
}
