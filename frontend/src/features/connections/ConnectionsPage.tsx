import {
  Building2,
  Check,
  ChevronDown,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  HardDrive,
  KeyRound,
  Loader2,
  MessageCircle,
  Smartphone,
} from "lucide-react";
import { type ReactNode, useState } from "react";
import { FileSpreadsheet, Network, Sheet, Workflow } from "lucide-react";
import { ErrorNotice, SkeletonList } from "../../components/StateViews";
import { usingMocks } from "../../services/api/flowApi";
import { type ConnectionsModel, type SetupStepId, useConnections } from "./useConnections";
import "./Connections.css";

const MORE_SYSTEMS = [
  { name: "Odoo", detail: "ให้ผู้ช่วยอ่านข้อมูลยอดขาย ลูกค้า และโครงการจาก Odoo ของคุณ", Icon: Building2, tone: "odoo" },
  { name: "Google Sheets", detail: "ให้ผู้ช่วยอ่านและสรุปตารางยอดขาย สต็อก หรือรายจ่ายที่ร้านจดไว้", Icon: Sheet, tone: "drive" },
  { name: "Excel", detail: "อัปโหลดไฟล์ Excel ให้ผู้ช่วยอ่านและสรุป", Icon: FileSpreadsheet, tone: "drive" },
  { name: "Microsoft 365", detail: "OneDrive, Excel และ Outlook", Icon: HardDrive, tone: "drive" },
  { name: "Flow Series", detail: "เชื่อมกับระบบอื่นในตระกูล Flow ของ AA&CC", Icon: Workflow, tone: "ai" },
  { name: "ERP หรือระบบอื่น", detail: "เชื่อมระบบที่ร้านใช้อยู่ผ่าน API", Icon: Network, tone: "odoo" },
] as const;

export function ConnectionsPage() {
  const model = useConnections();
  const { setup } = model;
  const [open, setOpen] = useState<SetupStepId | null>(null);
  const current = open ?? setup.nextStep;

  return (
    <>
      <header className="page-head">
        <div>
          <h1>การเชื่อมต่อ</h1>
          <p>เชื่อมร้านของคุณครั้งเดียว ใช้เวลาประมาณ 5 นาที ทำได้ครบจากหน้านี้</p>
        </div>
        {!model.loading && (
          <span className={`badge ${setup.nextStep ? "badge-info" : "badge-success"}`}>
            {setup.nextStep ? `เสร็จแล้ว ${setup.doneCount} จาก ${setup.total}` : "เชื่อมครบแล้ว"}
          </span>
        )}
      </header>

      {model.loading ? (
        <SkeletonList rows={4} height={84} />
      ) : model.loadError ? (
        <ErrorNotice message={model.loadError} onRetry={() => void model.reload()} />
      ) : (
        <div className="stack" style={{ gap: 32 }}>
          <ol className="steps">
            <Step
              id="line"
              index={1}
              icon={<MessageCircle size={20} aria-hidden />}
              tone="line"
              title="เชื่อม LINE ของร้าน"
              promise="ผู้ช่วยจะคุยกับคุณผ่าน LINE Official Account ของร้าน"
              done={Boolean(setup.line)}
              doneText={setup.line ? "เชื่อม LINE แล้ว" : undefined}
              current={current}
              onToggle={setOpen}
            >
              <LinePanel model={model} />
            </Step>
            <Step
              id="phone"
              index={2}
              icon={<Smartphone size={20} aria-hidden />}
              tone="line"
              title="ผูกมือถือของคุณ"
              promise="เพื่อให้ผู้ช่วยรู้ว่าเป็นคุณ และมีแค่คุณที่สั่งงานได้"
              done={setup.phoneLinked}
              doneText="ผูกมือถือแล้ว"
              locked={!setup.line}
              lockedText="เชื่อม LINE ก่อน"
              current={current}
              onToggle={setOpen}
            >
              <PhonePanel model={model} />
            </Step>
            <Step
              id="google"
              index={3}
              icon={<HardDrive size={20} aria-hidden />}
              tone="drive"
              title="เชื่อม Google Drive"
              promise="ที่เก็บเอกสารของคุณ รายงานที่ผู้ช่วยเขียนก็จะบันทึกไว้ที่นี่"
              done={Boolean(setup.google)}
              doneText="เชื่อม Google Drive แล้ว"
              current={current}
              onToggle={setOpen}
            >
              <GooglePanel model={model} />
            </Step>
            <Step
              id="ai"
              index={4}
              icon={<KeyRound size={20} aria-hidden />}
              tone="ai"
              title="ใส่ AI Key ของคุณ"
              promise="AI ที่ใช้คิดและทำงาน คุณจ่ายค่าใช้งานกับบริษัท AI โดยตรงตามที่ใช้จริง"
              done={Boolean(setup.ai)}
              doneText={setup.ai ? `ใช้ ${setup.ai.label}` : undefined}
              current={current}
              onToggle={setOpen}
            >
              <AiPanel model={model} />
            </Step>
          </ol>

          <section className="stack" style={{ gap: 12 }} aria-labelledby="more-title">
            <h2 id="more-title" className="section-title">
              การเชื่อมต่ออื่นๆ
            </h2>
            <ul className="more-list">
              {MORE_SYSTEMS.map(({ name, detail, Icon, tone }) => (
                <li key={name} className="card more-row">
                  <span className={`icon-chip ${tone}`}>
                    <Icon size={20} aria-hidden />
                  </span>
                  <div className="stack" style={{ gap: 2 }}>
                    <strong>{name}</strong>
                    <span className="muted">{detail}</span>
                  </div>
                  <span className="badge badge-neutral">เร็วๆ นี้</span>
                </li>
              ))}
            </ul>
          </section>
        </div>
      )}
    </>
  );
}

interface StepProps {
  id: SetupStepId;
  index: number;
  icon: ReactNode;
  tone: "line" | "drive" | "ai";
  title: string;
  promise: string;
  done: boolean;
  doneText?: string;
  locked?: boolean;
  lockedText?: string;
  current: SetupStepId | null;
  onToggle: (id: SetupStepId | null) => void;
  children: ReactNode;
}

function Step(p: StepProps) {
  const expanded = p.current === p.id && !p.locked;
  const panelId = `step-${p.id}`;
  return (
    <li className={`card step${expanded ? " is-open" : ""}${p.done ? " is-done" : ""}`}>
      <button
        type="button"
        className="step-head"
        aria-expanded={expanded}
        aria-controls={panelId}
        disabled={p.locked}
        onClick={() => p.onToggle(expanded ? null : p.id)}
      >
        <span className={`step-mark${p.done ? " done" : ""}`} aria-hidden>
          {p.done ? <Check size={18} strokeWidth={2.5} /> : p.index}
        </span>
        <span className={`icon-chip ${p.tone}`}>{p.icon}</span>
        <span className="stack step-text">
          <span className="step-title">{p.title}</span>
          <span className="muted">{p.locked ? p.lockedText : p.done ? p.doneText : p.promise}</span>
        </span>
        <span className="visually-hidden">{p.done ? "เสร็จแล้ว" : `ขั้นที่ ${p.index}`}</span>
        <ChevronDown size={20} className="step-chevron" aria-hidden />
      </button>
      {expanded && (
        <div id={panelId} className="step-body">
          {p.children}
        </div>
      )}
    </li>
  );
}

function SecretField(props: { id: string; label: string; hint: string; value: string; onChange: (v: string) => void }) {
  const [shown, setShown] = useState(false);
  return (
    <div className="field">
      <label htmlFor={props.id}>{props.label}</label>
      <div className="secret">
        <input
          id={props.id}
          className="input"
          type={shown ? "text" : "password"}
          autoComplete="off"
          spellCheck={false}
          value={props.value}
          onChange={(e) => props.onChange(e.target.value)}
        />
        <button
          type="button"
          className="btn btn-ghost btn-sm"
          onClick={() => setShown((s) => !s)}
          aria-label={shown ? `ซ่อน ${props.label}` : `แสดง ${props.label}`}
        >
          {shown ? <EyeOff size={18} aria-hidden /> : <Eye size={18} aria-hidden />}
        </button>
      </div>
      <span className="hint">{props.hint}</span>
    </div>
  );
}

function SubmitButton(props: { busy: boolean; label: string; busyLabel: string; onClick: () => void }) {
  return (
    <button type="button" className="btn btn-primary" disabled={props.busy} onClick={props.onClick}>
      {props.busy && <Loader2 size={18} className="spin" aria-hidden />}
      {props.busy ? props.busyLabel : props.label}
    </button>
  );
}

function DoneRow(props: { text: string; onDisconnect?: () => void; busy: boolean }) {
  return (
    <div className="done-row">
      <span className="notice notice-success" style={{ flex: 1 }}>
        <Check size={18} aria-hidden /> {props.text}
      </span>
      {props.onDisconnect && (
        <button type="button" className="btn btn-danger btn-sm" disabled={props.busy} onClick={props.onDisconnect}>
          ยกเลิกการเชื่อมต่อ
        </button>
      )}
    </div>
  );
}

function LinePanel({ model }: { model: ConnectionsModel }) {
  const [secret, setSecret] = useState("");
  const [token, setToken] = useState("");
  if (model.setup.line) {
    const id = model.setup.line.id;
    return (
      <DoneRow
        text="ข้อความที่ส่งเข้า LINE ของร้านจะถึงผู้ช่วยแล้ว"
        busy={model.busy === "disconnect"}
        onDisconnect={() => void model.disconnect(id)}
      />
    );
  }
  return (
    <div className="panel-grid">
      <ol className="howto">
        <li>
          เปิดหน้า LINE Developers แล้วเข้าสู่ระบบด้วยบัญชี LINE ที่เป็นเจ้าของ Official Account ของร้าน
          <a className="btn btn-secondary btn-sm" href="https://developers.line.biz/console/" target="_blank" rel="noreferrer">
            เปิด LINE Developers <ExternalLink size={15} aria-hidden />
          </a>
        </li>
        <li>
          เลือกร้านของคุณ แล้วไปที่แท็บ <strong>Basic settings</strong> คัดลอก <strong>Channel secret</strong>
        </li>
        <li>
          ไปที่แท็บ <strong>Messaging API</strong> ตรง <strong>Channel access token</strong> กด{" "}
          <strong>Issue</strong> แล้วคัดลอก
        </li>
        <li>วางทั้งสองอย่างที่นี่ ที่เหลือระบบตั้งค่าให้เอง</li>
      </ol>
      <div className="stack" style={{ gap: 16 }}>
        <SecretField id="line-secret" label="Channel secret" hint="อยู่ในแท็บ Basic settings" value={secret} onChange={setSecret} />
        <SecretField id="line-token" label="Channel access token" hint="อยู่ในแท็บ Messaging API" value={token} onChange={setToken} />
        {model.errors.line && <ErrorNotice message={model.errors.line} />}
        <SubmitButton
          busy={model.busy === "line"}
          label="เชื่อม LINE"
          busyLabel="กำลังตรวจกับ LINE…"
          onClick={() => void model.connectLine(secret, token)}
        />
        <p className="hint muted">รหัสเหล่านี้ถูกเก็บอย่างปลอดภัย และจะไม่แสดงอีก</p>
      </div>
    </div>
  );
}

function PhonePanel({ model }: { model: ConnectionsModel }) {
  const [copied, setCopied] = useState(false);
  if (model.setup.phoneLinked) return <DoneRow text="มีแค่มือถือที่ผูกไว้เท่านั้นที่สั่งงานผู้ช่วยได้" busy={false} />;
  const code = model.bindingCode;
  return (
    <div className="panel-grid">
      <ol className="howto">
        <li>เปิด LINE บนมือถือ แล้วเพิ่ม Official Account ของร้านเป็นเพื่อน</li>
        <li>ส่งรหัส 6 หลักที่แสดงตรงนี้ไปในแชท</li>
        <li>จะมีข้อความตอบกลับใน LINE ว่าผูกมือถือเรียบร้อยแล้ว</li>
      </ol>
      <div className="stack" style={{ gap: 16 }}>
        {code ? (
          <>
            <div className="code-box">
              <span className="code num" aria-label={`รหัส ${code.code.split("").join(" ")}`}>
                {code.code.slice(0, 3)} {code.code.slice(3)}
              </span>
              <button
                type="button"
                className="btn btn-secondary btn-sm"
                onClick={() => {
                  void navigator.clipboard?.writeText(code.code);
                  setCopied(true);
                }}
              >
                {copied ? <Check size={16} aria-hidden /> : <Copy size={16} aria-hidden />}
                {copied ? "คัดลอกแล้ว" : "คัดลอก"}
              </button>
            </div>
            <span className="hint muted">
              รหัสนี้ใช้ได้ 10 นาที และใช้ได้ครั้งเดียว
            </span>
            {usingMocks ? (
              <SubmitButton busy={model.busy === "phone"} label="ส่งรหัสแล้ว" busyLabel="กำลังตรวจ…" onClick={() => void model.confirmPhone()} />
            ) : (
              <button type="button" className="btn btn-secondary" onClick={() => void model.reload()}>
                ส่งรหัสแล้ว
              </button>
            )}
          </>
        ) : (
          <SubmitButton busy={model.busy === "phone"} label="ขอรหัส" busyLabel="กำลังสร้างรหัส…" onClick={() => void model.getBindingCode()} />
        )}
        {model.errors.phone && <ErrorNotice message={model.errors.phone} />}
      </div>
    </div>
  );
}

function GooglePanel({ model }: { model: ConnectionsModel }) {
  if (model.setup.google) {
    const id = model.setup.google.id;
    return (
      <DoneRow
        text="ผู้ช่วยอ่านไฟล์ที่คุณอนุญาตได้ และบันทึกรายงานลง Drive ของคุณได้แล้ว"
        busy={model.busy === "disconnect"}
        onDisconnect={() => void model.disconnect(id)}
      />
    );
  }
  return (
    <div className="panel-grid">
      <ol className="howto">
        <li>กดปุ่ม แล้วจะมีหน้าของ Google เปิดขึ้นมา</li>
        <li>เลือกบัญชี Google ที่ร้านใช้</li>
        <li>กด <strong>Allow</strong> (อนุญาต) แล้วจะกลับมาหน้านี้เอง</li>
      </ol>
      <div className="stack" style={{ gap: 16 }}>
        <SubmitButton
          busy={model.busy === "google"}
          label="เชื่อม Google Drive"
          busyLabel="กำลังรอ Google…"
          onClick={() => void model.connectGoogle()}
        />
        {model.errors.google && <ErrorNotice message={model.errors.google} />}
        <p className="hint muted">ผู้ช่วยจะไม่ลบไฟล์ของคุณ และจะถามก่อนแก้ไฟล์ทุกครั้ง</p>
      </div>
    </div>
  );
}

const AI_OPTIONS = {
  gemini: { name: "Google Gemini", keyUrl: "https://aistudio.google.com/app/apikey", where: "Google AI Studio" },
  openai: { name: "OpenAI (ChatGPT)", keyUrl: "https://platform.openai.com/api-keys", where: "เว็บไซต์ OpenAI" },
} as const;

function AiPanel({ model }: { model: ConnectionsModel }) {
  const [provider, setProvider] = useState<"gemini" | "openai">("gemini");
  const [key, setKey] = useState("");
  if (model.setup.ai) {
    const id = model.setup.ai.id;
    return (
      <DoneRow
        text={`Key ของ ${model.setup.ai.label} ใช้งานได้ และถูกซ่อนไว้เพื่อความปลอดภัย`}
        busy={model.busy === "disconnect"}
        onDisconnect={() => void model.disconnect(id)}
      />
    );
  }
  const option = AI_OPTIONS[provider];
  return (
    <div className="panel-grid">
      <div className="stack" style={{ gap: 12 }}>
        <fieldset className="choice">
          <legend>คุณใช้ AI ตัวไหน?</legend>
          {(Object.keys(AI_OPTIONS) as Array<keyof typeof AI_OPTIONS>).map((id) => (
            <label key={id} className={`choice-item${provider === id ? " is-selected" : ""}`}>
              <input type="radio" name="ai" value={id} checked={provider === id} onChange={() => setProvider(id)} />
              {AI_OPTIONS[id].name}
            </label>
          ))}
        </fieldset>
        <ol className="howto">
          <li>
            ขอ Key จาก {option.where}
            <a className="btn btn-secondary btn-sm" href={option.keyUrl} target="_blank" rel="noreferrer">
              ขอ Key <ExternalLink size={15} aria-hidden />
            </a>
          </li>
          <li>คัดลอก Key ทั้งหมดแล้ววางที่นี่</li>
        </ol>
      </div>
      <div className="stack" style={{ gap: 16 }}>
        <SecretField id="ai-key" label={`Key ของ ${option.name}`} hint="ระบบจะตรวจว่าใช้ได้ก่อนบันทึก" value={key} onChange={setKey} />
        {model.errors.ai && <ErrorNotice message={model.errors.ai} />}
        <SubmitButton busy={model.busy === "ai"} label="ตรวจและบันทึก" busyLabel="กำลังตรวจ Key…" onClick={() => void model.connectAi(provider, key)} />
      </div>
    </div>
  );
}
