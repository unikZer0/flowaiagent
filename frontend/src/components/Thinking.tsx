import { useEffect, useState } from "react";
import "./Thinking.css";

/** Three bouncing dots. Decorative: pair it with text that says what is happening. */
export function ThinkingDots() {
  return (
    <span className="thinking-dots" aria-hidden>
      <i />
      <i />
      <i />
    </span>
  );
}

const PHASES = ["กำลังอ่านคำสั่ง", "กำลังคิด", "กำลังหาข้อมูล", "กำลังเรียบเรียงคำตอบ"];

/** Steps through general phases while the backend has not said what it is doing. */
function usePhase(active: boolean) {
  const [index, setIndex] = useState(0);
  useEffect(() => {
    if (!active) return;
    const timer = window.setInterval(() => setIndex((i) => Math.min(i + 1, PHASES.length - 1)), 2800);
    return () => window.clearInterval(timer);
  }, [active]);
  return PHASES[index];
}

/**
 * "The AI is working" line: a glowing orb, a shimmering label and dots.
 * Shows `label` when the current step is known, otherwise steps through general phases.
 */
export function Thinking({ label }: { label?: string }) {
  const phase = usePhase(!label);
  const text = label ?? phase;
  return (
    <span className="thinking" role="status">
      <span className="thinking-orb" aria-hidden />
      {/* key restarts the fade when the text changes */}
      <span key={text} className="thinking-label">
        {text}
      </span>
      <ThinkingDots />
    </span>
  );
}
