import {
  ArrowRight,
  CalendarClock,
  Check,
  FileText,
  FolderSearch,
  HardDrive,
  KeyRound,
  MessageCircle,
  ShieldCheck,
  Smartphone,
  type LucideIcon,
} from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import { FlowMark } from "../../components/FlowMark";
import { DEPARTMENTS } from "../departments/departments";
import type { DepartmentId } from "../../types/api";
import "./Landing.css";

/** What each department's assistant did behind the sample reply. Demo copy, shown as an example. */
const TRAILS: Partial<Record<DepartmentId, string[]>> = {
  ceo: ["ค้นเอกสารใน Google Drive", "อ่าน 3 ไฟล์", "สรุปเรื่องที่ต้องตัดสินใจ", "สร้างรายงานใน Google Docs"],
  sales: ["ค้นไฟล์ยอดขายเมื่อวาน", "อ่านตารางยอดขาย", "เทียบกับวันก่อน"],
  project: ["อ่านแผนเปิดสาขา 2", "เจอวันที่ไม่ตรงกัน 2 จุด", "เตรียมการแก้ไข รอคุณอนุมัติ"],
  finance: ["ค้นบิลในโฟลเดอร์การเงิน", "อ่านวันครบกำหนด", "เรียงบิลที่ต้องจ่ายก่อน"],
  hr: ["อ่านตารางกะพนักงาน", "เทียบกับวันลา", "บอกช่วงที่คนไม่พอ"],
  marketing: ["อ่านยอดขายเดือนนี้", "ดูโปรที่เคยทำ", "เสนอโปรเดือนหน้า"],
};

const SHOWN = DEPARTMENTS.filter((d) => d.example.ask && TRAILS[d.id]);

const SAFETY: { Icon: LucideIcon; title: string; text: string }[] = [
  { Icon: HardDrive, title: "เอกสารอยู่ใน Drive ของคุณ", text: "ผู้ช่วยอ่านและบันทึกงานลง Google Drive ของร้าน ไม่ย้ายเอกสารไปเก็บที่อื่น" },
  { Icon: ShieldCheck, title: "ถามก่อนแก้ทุกครั้ง", text: "ก่อนแก้เอกสารเดิม ผู้ช่วยส่งสิ่งที่จะแก้มาให้ดู แก้เมื่อคุณกดอนุมัติเท่านั้น" },
  { Icon: Smartphone, title: "สั่งงานได้เฉพาะ LINE ที่ผูกไว้", text: "คนอื่นที่แอด LINE ร้านสั่งงานผู้ช่วยไม่ได้" },
  { Icon: KeyRound, title: "ใช้ AI Key ของคุณเอง", text: "ร้านใช้บัญชี AI ของตัวเอง ค่าใช้ AI จ่ายตรงกับผู้ให้บริการ" },
];

const SETUP = [
  { title: "เลือกผู้ช่วย", text: "เลือกแผนกที่อยากให้ช่วยงาน เลือกได้มากกว่าหนึ่งแผนก" },
  { title: "เชื่อมบัญชีของคุณ", text: "เชื่อม LINE ของร้าน ผูก LINE ส่วนตัว แล้วเชื่อม Google Drive และใส่ AI Key" },
  { title: "ลองสั่งงานใน LINE", text: "ส่งข้อความถึง LINE ของร้าน เช่น “วันนี้มีเรื่องอะไรที่ต้องตัดสินใจบ้าง”" },
];

export function LandingPage() {
  return (
    <div className="lp">
      <header className="lp-nav">
        <Link to="/" className="lp-brand" aria-label="Flow AI Agent หน้าแรก">
          <span className="lp-brand-mark">
            <FlowMark size={20} />
          </span>
          <span className="lp-brand-name">Flow AI Agent</span>
        </Link>
        <nav className="lp-nav-links" aria-label="หัวข้อ">
          <a href="#work">ทำอะไรได้</a>
          <a href="#safety">ความปลอดภัย</a>
          <a href="#setup">เริ่มต้น</a>
        </nav>
        <Link to="/signin" className="lp-nav-signin">
          เข้าสู่ระบบ
        </Link>
      </header>

      <main>
        <section className="lp-hero" aria-labelledby="lp-title">
          <div className="lp-hero-copy">
            <h1 id="lp-title">
              สั่งงานใน LINE
              <br />
              แล้ว AI ทำให้
            </h1>
            <p>
              ผู้ช่วย AI ของแต่ละแผนกค้นเอกสารใน Google Drive สรุป ทำรายงาน และขออนุมัติก่อนแก้
              ผ่านแชต LINE ที่คุณใช้อยู่แล้ว
            </p>
            <div className="lp-actions">
              <Link to="/signin" className="lp-btn lp-btn-light">
                เริ่มใช้งาน <ArrowRight size={18} aria-hidden />
              </Link>
              <a href="#work" className="lp-link-light">
                ดูว่าทำอะไรได้
              </a>
            </div>
          </div>
          <DepartmentDemo />
        </section>

        <section id="work" className="lp-section" aria-labelledby="lp-work">
          <h2 id="lp-work">งานที่ผู้ช่วยทำให้จริง</h2>
          <p className="lp-lead">ผู้ช่วยเลือกเองว่าจะค้น อ่าน หรือสร้างเอกสาร ตามที่คุณสั่ง ไม่ต้องตั้งขั้นตอนไว้ก่อน</p>

          <div className="lp-feature">
            <div className="lp-feature-copy">
              <h3>สั่งครั้งเดียว ได้รายงานใน Google Docs</h3>
              <p>ผู้ช่วยค้นไฟล์ที่เกี่ยวข้องใน Drive อ่าน สรุป แล้วส่งลิงก์เอกสารกลับมาใน LINE</p>
            </div>
            <figure className="lp-artifact" aria-label="ตัวอย่างรายงานที่ผู้ช่วยสร้าง">
              <ol className="lp-trail">
                <li><FolderSearch size={18} aria-hidden /> ค้นหาใน Drive · พบ 3 ไฟล์</li>
                <li><FileText size={18} aria-hidden /> อ่านแผนสาขา 2, ใบเสนอราคา, ตารางงบ</li>
                <li><Check size={18} aria-hidden /> สร้างรายงานใน Google Docs</li>
              </ol>
              <div className="lp-doc">
                <FileText size={20} aria-hidden />
                <span>
                  <strong>เรื่องที่ต้องตัดสินใจ – โครงการสาขา 2</strong>
                  <small>Google Docs · บันทึกใน Drive ของคุณ</small>
                </span>
              </div>
              <figcaption>ตัวอย่าง · AI ผู้บริหาร</figcaption>
            </figure>
          </div>

          <div className="lp-feature lp-feature-flip">
            <div className="lp-feature-copy">
              <h3>งานประจำ ตั้งเวลาด้วยประโยคเดียว</h3>
              <p>พิมพ์ว่า “สรุปให้ทุกวันจันทร์ 8 โมง” ผู้ช่วยเสนอเวลาให้ยืนยันก่อน แล้วทำให้ตามรอบ</p>
            </div>
            <figure className="lp-artifact" aria-label="ตัวอย่างการยืนยันงานตั้งเวลา">
              <div className="lp-schedule">
                <CalendarClock size={22} aria-hidden />
                <span>
                  <strong>สรุปเช้าสำหรับเจ้าของร้าน</strong>
                  <small>ทุกวันจันทร์ 08:00 น.</small>
                </span>
              </div>
              <div className="lp-mini-actions" aria-hidden>
                <span className="lp-chip">แก้เวลา</span>
                <span className="lp-chip lp-chip-solid">ยืนยัน</span>
              </div>
              <figcaption>ตัวอย่าง · AI ผู้บริหาร</figcaption>
            </figure>
          </div>

          <div className="lp-feature">
            <div className="lp-feature-copy">
              <h3>แก้เอกสารเมื่อคุณอนุมัติเท่านั้น</h3>
              <p>ผู้ช่วยเตรียมการแก้ไขไว้ให้ดูว่าข้อความเดิมคืออะไร จะเปลี่ยนเป็นอะไร แล้วรอคุณกดอนุมัติ</p>
            </div>
            <figure className="lp-artifact" aria-label="ตัวอย่างการขออนุมัติก่อนแก้เอกสาร">
              <p className="lp-diff-file">แผนเปิดสาขา 2</p>
              <p className="lp-diff lp-diff-old"><span>เดิม</span> เปิดสาขา 15 มี.ค.</p>
              <p className="lp-diff lp-diff-new"><span>ใหม่</span> เปิดสาขา 1 เม.ย. ให้ตรงกับวันส่งมอบร้าน</p>
              <div className="lp-mini-actions" aria-hidden>
                <span className="lp-chip">ไม่อนุมัติ</span>
                <span className="lp-chip lp-chip-solid">อนุมัติ</span>
              </div>
              <figcaption>ตัวอย่าง · AI โครงการ</figcaption>
            </figure>
          </div>
        </section>

        <section id="safety" className="lp-section lp-safety" aria-labelledby="lp-safety">
          <h2 id="lp-safety">ข้อมูลยังเป็นของคุณ</h2>
          <ul className="lp-safety-list">
            {SAFETY.map(({ Icon, title, text }) => (
              <li key={title}>
                <Icon size={24} aria-hidden />
                <div>
                  <h3>{title}</h3>
                  <p>{text}</p>
                </div>
              </li>
            ))}
          </ul>
        </section>

        <section id="setup" className="lp-section" aria-labelledby="lp-setup">
          <h2 id="lp-setup">เริ่มใช้ได้ใน 3 ขั้น</h2>
          <p className="lp-lead">ตั้งค่าครั้งเดียว ไม่ต้องเขียนโค้ด</p>
          <ol className="lp-steps">
            {SETUP.map((step, i) => (
              <li key={step.title}>
                <span className="lp-step-num">{i + 1}</span>
                <h3>{step.title}</h3>
                <p>{step.text}</p>
              </li>
            ))}
          </ol>
        </section>

        <section className="lp-close" aria-labelledby="lp-close">
          <h2 id="lp-close">ให้ผู้ช่วย AI เริ่มทำงานแทนคุณวันนี้</h2>
          <Link to="/signin" className="lp-btn lp-btn-light">
            เริ่มใช้งาน <ArrowRight size={18} aria-hidden />
          </Link>
        </section>
      </main>

      <footer className="lp-footer">
        <span>Flow AI Agent</span>
        <nav className="lp-legal-links" aria-label="Legal">
          <Link to="/privacy">Privacy Policy</Link>
          <Link to="/terms">Terms of Service</Link>
        </nav>
        <span>POWERED BY AA&amp;CC</span>
      </footer>
    </div>
  );
}

/** Department tabs over a LINE chat: the sample command, the reply, and the steps the assistant took. */
function DepartmentDemo() {
  const [active, setActive] = useState<DepartmentId>(SHOWN[0].id);
  // The first department shows settled; the steps replay only after the visitor picks a tab.
  const [switched, setSwitched] = useState(false);
  const dept = SHOWN.find((d) => d.id === active) ?? SHOWN[0];
  return (
    <div className="lp-demo">
      <div className="lp-tabs" role="group" aria-label="เลือกแผนก">
        {SHOWN.map((d) => (
          <button
            key={d.id}
            type="button"
            id={`lp-tab-${d.id}`}
            aria-pressed={d.id === active}
            aria-controls="lp-chat"
            className="lp-tab"
            onClick={() => {
              setActive(d.id);
              setSwitched(true);
            }}
          >
            <d.Icon size={16} aria-hidden />
            {d.label}
          </button>
        ))}
      </div>
      <div className="lp-phone" id="lp-chat" role="region" aria-live="polite" aria-atomic="true" aria-labelledby={`lp-tab-${dept.id}`}>
        <div className="lp-phone-head">
          <span className="lp-phone-avatar">
            <MessageCircle size={16} aria-hidden />
          </span>
          <strong>{dept.template.name}</strong>
        </div>
        <div className={switched ? "lp-chat is-replay" : "lp-chat"} key={dept.id}>
          <p className="lp-bubble lp-bubble-me">{dept.example.ask}</p>
          <ol className="lp-chat-trail" aria-label="สิ่งที่ผู้ช่วยทำ">
            {(TRAILS[dept.id] ?? []).map((step) => (
              <li key={step}>
                <Check size={14} aria-hidden /> {step}
              </li>
            ))}
          </ol>
          <p className="lp-bubble lp-bubble-ai">
            <span className="lp-chat-note">ข้อมูลตัวอย่าง · Sample</span>
            {dept.example.reply}
          </p>
        </div>
      </div>
    </div>
  );
}
