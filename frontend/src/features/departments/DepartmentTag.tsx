import type { Department } from "./departments";
import "./Departments.css";

export function DepartmentTag({ department }: { department: Department }) {
  const { Icon } = department;
  return (
    <span className="dept-tag">
      <Icon size={14} strokeWidth={2} aria-hidden />
      {department.label}
    </span>
  );
}

interface DepartmentFilterProps {
  departments: Department[];
  value: string;
  onChange: (id: string) => void;
}

/** Chips to show one department's work. Only renders when there is more than one department to choose from. */
export function DepartmentFilter({ departments, value, onChange }: DepartmentFilterProps) {
  if (departments.length < 2) return null;
  return (
    <div className="dept-filter" role="group" aria-label="กรองตามแผนก">
      <button type="button" className="dept-chip" aria-pressed={value === "all"} onClick={() => onChange("all")}>
        ทั้งหมด
      </button>
      {departments.map((d) => (
        <button key={d.id} type="button" className="dept-chip" aria-pressed={value === d.id} onClick={() => onChange(d.id)}>
          <d.Icon size={15} aria-hidden />
          {d.label}
        </button>
      ))}
    </div>
  );
}
