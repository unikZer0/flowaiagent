import { Bot, Loader2, Plus } from "lucide-react";
import { Link } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import type { Agent } from "../../types/api";
import { DEPARTMENTS } from "../departments/departments";
import { type DepartmentGroup, useAssistants } from "./useAssistants";
import "./Assistants.css";

export function AssistantsPage() {
  const m = useAssistants();
  return (
    <>
      <header className="page-head">
        <div>
          <h1>ผู้ช่วย AI</h1>
          <p>แบ่งตามแผนก แต่ละแผนกมีผู้ช่วยสำเร็จรูปให้กดเปิดใช้ได้เลย และแก้คำสั่งเองได้ทีหลัง</p>
        </div>
        {!m.creating && (
          <button type="button" className="btn btn-primary" onClick={() => m.startNew("ceo", false)}>
            <Plus size={18} aria-hidden /> เพิ่มผู้ช่วย
          </button>
        )}
      </header>

      {!m.aiReady && !m.loading && (
        <p className="notice notice-info" style={{ marginBottom: 20 }}>
          ผู้ช่วยต้องมี AI Key ถึงจะทำงานได้ <Link to="/connections">ใส่ได้ที่หน้าการเชื่อมต่อ</Link>
        </p>
      )}

      {m.creating && <NewAssistantForm m={m} />}

      {m.loading ? (
        <SkeletonList rows={3} height={96} />
      ) : m.error ? (
        <ErrorNotice message={m.error} onRetry={() => void m.reload()} />
      ) : (
        <div className="dept-groups">
          {m.groups.map((g) => (
            <DepartmentSection key={g.department.id} group={g} m={m} />
          ))}
        </div>
      )}
    </>
  );
}

type Model = ReturnType<typeof useAssistants>;

function DepartmentSection({ group, m }: { group: DepartmentGroup; m: Model }) {
  const { department: d, agents } = group;
  const headingId = `dept-${d.id}`;
  return (
    <section className="dept-group" aria-labelledby={headingId}>
      <header className="dept-head">
        <span className="icon-chip">
          <d.Icon size={20} aria-hidden />
        </span>
        <h2 id={headingId} className="section-title">
          {d.label}
        </h2>
        <span className="muted num">{agents.length > 0 ? `${agents.length} ผู้ช่วย` : "ยังไม่ได้เปิดใช้"}</span>
        {agents.length > 0 && d.id !== "other" && (
          <button type="button" className="btn btn-ghost btn-sm dept-add" onClick={() => m.startNew(d.id, false)}>
            <Plus size={16} aria-hidden /> เพิ่มในแผนกนี้
          </button>
        )}
      </header>

      {agents.length > 0 ? (
        <ul className="assistant-list">
          {agents.map((agent) => (
            <AssistantRow key={agent.id} agent={agent} busy={m.toggling === agent.id} onToggle={() => void m.toggle(agent)} />
          ))}
        </ul>
      ) : (
        <div className="card dept-template">
          <div className="stack" style={{ gap: 4, minWidth: 0, flex: 1 }}>
            <strong>{d.template.name}</strong>
            <p className="muted">{d.template.instructions}</p>
          </div>
          <div className="dept-template-actions">
            <button type="button" className="btn btn-primary btn-sm" disabled={m.enabling !== null} onClick={() => void m.enableTemplate(d)}>
              {m.enabling === d.id && <Loader2 size={16} className="spin" aria-hidden />}
              เปิดใช้
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => m.startNew(d.id)}>
              แก้ก่อนเปิดใช้
            </button>
          </div>
          {m.groupErrors[d.id] && (
            <div style={{ flexBasis: "100%" }}>
              <ErrorNotice message={m.groupErrors[d.id]!} />
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function AssistantRow({ agent, busy, onToggle }: { agent: Agent; busy: boolean; onToggle: () => void }) {
  return (
    <li className="card assistant">
      <span className="icon-chip ai">
        <Bot size={20} aria-hidden />
      </span>
      <div className="stack" style={{ gap: 4, minWidth: 0, flex: 1 }}>
        <h3 className="assistant-name">{agent.name}</h3>
        <p className="assistant-brief">{agent.instructions}</p>
      </div>
      <label className="switch">
        <input type="checkbox" role="switch" checked={agent.active} disabled={busy} onChange={onToggle} />
        <span className="switch-track" aria-hidden />
        <span>{agent.active ? "เปิด" : "ปิด"}</span>
      </label>
    </li>
  );
}

function NewAssistantForm({ m }: { m: Model }) {
  return (
    <section className="card card-pad new-assistant" aria-labelledby="new-title">
      <h2 id="new-title" className="section-title">
        ผู้ช่วยใหม่
      </h2>
      <fieldset className="choice dept-choice">
        <legend>แผนก</legend>
        {DEPARTMENTS.map((d) => (
          <label key={d.id} className={`choice-item${m.department === d.id ? " is-selected" : ""}`}>
            <input type="radio" name="dept" value={d.id} checked={m.department === d.id} onChange={() => m.chooseDepartment(d.id)} />
            <d.Icon size={16} aria-hidden />
            {d.label}
          </label>
        ))}
      </fieldset>
      <div className="field">
        <label htmlFor="as-name">ชื่อ</label>
        <input id="as-name" className="input" value={m.name} onChange={(e) => m.setName(e.target.value)} maxLength={200} />
      </div>
      <div className="field">
        <label htmlFor="as-help">จะให้ช่วยอะไร?</label>
        <textarea
          id="as-help"
          className="textarea"
          value={m.instructions}
          onChange={(e) => m.setInstructions(e.target.value)}
          maxLength={20000}
        />
        <span className="hint">เขียนเหมือนตอนอธิบายงานให้พนักงานใหม่</span>
      </div>
      {m.formError && <ErrorNotice message={m.formError} />}
      <div className="row" style={{ gap: 10 }}>
        <button type="button" className="btn btn-primary" disabled={m.saving} onClick={() => void m.save()}>
          {m.saving && <Loader2 size={18} className="spin" aria-hidden />}
          {m.saving ? "กำลังบันทึก…" : "บันทึกผู้ช่วย"}
        </button>
        <button type="button" className="btn btn-ghost" onClick={m.cancel}>
          ยกเลิก
        </button>
      </div>
    </section>
  );
}
