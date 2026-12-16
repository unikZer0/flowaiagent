import { Bot, Loader2, MessageCircle, Plus } from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import type { Agent } from "../../types/api";
import { DEPARTMENTS } from "../departments/departments";
import { type DepartmentGroup, lacksDrive, useAssistants } from "./useAssistants";
import "./Assistants.css";

export function AssistantsPage() {
  const m = useAssistants();
  return (
    <>
      <header className="page-head">
        <div>
          <h1>ผู้ช่วย AI</h1>
          <p>เลือกแผนก แล้วกดเปิดใช้</p>
        </div>
        {!m.creating && (
          <button type="button" className="btn btn-primary" onClick={() => m.startNew("ceo", false)}>
            <Plus size={18} aria-hidden /> เพิ่มผู้ช่วย
          </button>
        )}
      </header>

      {!m.aiReady && !m.loading && (
        <p className="notice notice-info" style={{ marginBottom: 20 }}>
          ต้องใส่ AI Key ก่อน <Link to="/connections">ไปที่การเชื่อมต่อ</Link>
        </p>
      )}

      {m.creating && <NewAssistantForm m={m} />}

      {m.loading ? (
        <SkeletonList rows={3} height={96} />
      ) : m.error ? (
        <ErrorNotice message={m.error} onRetry={() => void m.reload()} />
      ) : (
        <div className="card dept-split">
          <nav className="dept-nav" aria-label="แผนก">
            {m.groups.map(({ department: d, agents }) => {
              const on = agents.filter((a) => a.active).length;
              return (
                <button
                  key={d.id}
                  type="button"
                  className="dept-nav-item"
                  aria-pressed={m.selected?.department.id === d.id}
                  onClick={() => m.select(d.id)}
                >
                  <span className="dept-nav-icon">
                    <d.Icon size={19} aria-hidden />
                  </span>
                  <span className="dept-nav-text">
                    <strong>{d.label}</strong>
                    <small>{d.summary}</small>
                  </span>
                  {on > 0 && <span className="dept-nav-count num" aria-label={`เปิดอยู่ ${on}`}>{on}</span>}
                </button>
              );
            })}
          </nav>
          {m.selected && <DepartmentSection key={m.selected.department.id} group={m.selected} m={m} />}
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
    <section className="dept-detail" aria-labelledby={headingId}>
      <header className="dept-head">
        <div className="stack" style={{ gap: 4, flex: 1, minWidth: 0 }}>
          <h2 id={headingId} className="dept-title">
            {d.label}
          </h2>
          <p className="muted">{d.summary}</p>
        </div>
        {agents.length > 0 && d.id !== "other" && (
          <button type="button" className="btn btn-ghost btn-sm dept-add" onClick={() => m.startNew(d.id, false)}>
            <Plus size={16} aria-hidden /> เพิ่มในแผนกนี้
          </button>
        )}
      </header>

      {agents.length > 0 ? (
        <ul className="assistant-list">
          {agents.map((agent) => (
            <AssistantRow
              key={agent.id}
              agent={agent}
              busy={m.toggling === agent.id}
              onToggle={() => void m.toggle(agent)}
              modelSelector={
                m.modelConnections.length > 0 && (
                  <label>
                    AI model{" "}
                    <select
                      value={agent.model_connection_id}
                      disabled={m.switchingModel !== null}
                      onChange={(event) => void m.switchModel(agent, event.target.value)}
                    >
                      {!m.modelConnections.some((connection) => connection.id === agent.model_connection_id) &&
                        <option value={agent.model_connection_id} disabled>{agent.model}</option>}
                      {m.modelConnections.map((connection) => (
                        <option key={connection.id} value={connection.id}>
                          {connection.provider === "openai" ? "OpenAI" : "Gemini"} · {connection.label}
                        </option>
                      ))}
                    </select>
                  </label>
                )
              }
              drive={
                lacksDrive(agent) && (
                  <span className="assistant-drive">
                    <span className="badge badge-warning">ยังใช้ Drive ไม่ได้</span>
                    {m.driveConnected ? (
                      <button type="button" className="link-btn" disabled={m.granting === agent.id} onClick={() => void m.grantDrive(agent)}>
                        {m.granting === agent.id ? "กำลังให้สิทธิ์…" : "ให้สิทธิ์ Drive"}
                      </button>
                    ) : (
                      <Link className="link-btn" to="/connections">
                        เชื่อม Google Drive
                      </Link>
                    )}
                  </span>
                )
              }
            />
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

      {agents.length > 0 && m.grantError && <ErrorNotice message={m.grantError} />}

      {d.example.ask && (
        <figure className="dept-chat" aria-label={`ตัวอย่างการคุยกับ${d.template.name} ใน LINE`}>
          <figcaption>ตัวอย่าง</figcaption>
          <p className="dept-chat-me">{d.example.ask}</p>
          <div className="dept-chat-ai">
            <span className="dept-chat-avatar" aria-hidden>
              <d.Icon size={15} />
            </span>
            <div>
              <small>{agents[0]?.name ?? d.template.name}</small>
              <p>{d.example.reply}</p>
            </div>
          </div>
        </figure>
      )}
    </section>
  );
}

interface AssistantRowProps {
  agent: Agent;
  busy: boolean;
  onToggle: () => void;
  /** Shown when the assistant cannot use Drive yet. */
  drive?: ReactNode;
  modelSelector?: ReactNode;
}

function AssistantRow({ agent, busy, onToggle, drive, modelSelector }: AssistantRowProps) {
  return (
    <li className="card assistant">
      <span className="icon-chip ai">
        <Bot size={20} aria-hidden />
      </span>
      <div className="stack" style={{ gap: 4, minWidth: 0, flex: 1 }}>
        <h3 className="assistant-name">{agent.name}</h3>
        <p className="assistant-brief">{agent.instructions}</p>
        {drive}
        {agent.active && (
          <Link className="link-btn assistant-chat" to={`/chat?agent=${encodeURIComponent(agent.id)}`}>
            <MessageCircle size={15} aria-hidden /> คุยกับผู้ช่วยนี้
          </Link>
        )}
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
