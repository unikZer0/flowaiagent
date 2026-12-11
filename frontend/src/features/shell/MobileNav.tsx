import { Activity, Building2, CalendarClock, ChevronRight, Ellipsis, LayoutDashboard, LogOut, MessageCircle, Plug, ShieldCheck, Users } from "lucide-react";
import { NavLink, useLocation } from "react-router-dom";
import { FlowMark } from "../../components/FlowMark";
import { useMoreSheet } from "./useShellData";
import "./MobileNav.css";

const TABS = [
  { to: "/chat", label: "แชต", Icon: MessageCircle },
  { to: "/activity", label: "กิจกรรม", Icon: Activity },
  { to: "/approvals", label: "รออนุมัติ", Icon: ShieldCheck },
  { to: "/brief", label: "Brief", Icon: CalendarClock },
];

const MORE_LINKS = [
  { to: "/overview", label: "ภาพรวม", hint: "ดูงานล่าสุดและ Brief ของร้าน", Icon: LayoutDashboard },
  { to: "/assistants", label: "ผู้ช่วย AI", hint: "สร้างและเปิด/ปิดผู้ช่วย", Icon: Users },
  { to: "/connections", label: "การเชื่อมต่อ", hint: "LINE, Google Drive, AI Key", Icon: Plug },
];

interface MobileNavProps {
  shopName: string;
  pendingApprovals: number;
  setupIncomplete: boolean;
  demo: boolean;
  onSignOut: () => void;
}

/** Phone layout: a slim top bar and a bottom tab bar, like LINE. Hidden above 900px. */
export function MobileNav({ shopName, pendingApprovals, setupIncomplete, demo, onSignOut }: MobileNavProps) {
  const sheet = useMoreSheet();
  const { pathname } = useLocation();
  const moreActive = MORE_LINKS.some((l) => pathname.startsWith(l.to));

  return (
    <>
      <header className="m-top">
        <span className="brand-mark m-mark">
          <FlowMark size={18} />
        </span>
        <span className="m-title">Flow AI Agent<small className="brand-sub">POWERED BY AA&amp;CC</small></span>
        {demo && <span className="demo-flag m-demo">ข้อมูลตัวอย่าง</span>}
      </header>

      {sheet.mounted && <div className={`m-scrim${sheet.closing ? " is-closing" : ""}`} onClick={sheet.close} aria-hidden />}
      <div
        id="m-more"
        className={`m-sheet${sheet.open ? " is-open" : ""}${sheet.closing ? " is-closing" : ""}`}
        role="dialog"
        aria-modal="true"
        aria-label="เมนูเพิ่มเติม"
        hidden={!sheet.mounted}
      >
        <span className="m-grip" aria-hidden />
        {shopName && (
          <p className="m-shop">
            <Building2 size={18} aria-hidden /> {shopName}
          </p>
        )}
        <ul className="m-links">
          {MORE_LINKS.map(({ to, label, hint, Icon }) => (
            <li key={to}>
              <NavLink to={to} className="m-link">
                <span className="icon-chip">
                  <Icon size={20} aria-hidden />
                </span>
                <span className="m-link-text">
                  <strong>
                    {label}
                    {to === "/connections" && setupIncomplete && <span className="m-dot" aria-label="ยังตั้งค่าไม่ครบ" />}
                  </strong>
                  <span>{to === "/connections" && setupIncomplete ? "ยังตั้งค่าไม่ครบ แตะเพื่อทำต่อ" : hint}</span>
                </span>
                <ChevronRight size={18} aria-hidden className="m-chev" />
              </NavLink>
            </li>
          ))}
        </ul>
        <button type="button" className="m-signout" onClick={onSignOut}>
          <LogOut size={18} aria-hidden /> ออกจากระบบ
        </button>
      </div>

      <nav className={`m-tabs${sheet.open ? " is-sheet-open" : ""}`} aria-label="เมนูหลัก">
        {TABS.map(({ to, label, Icon }) => (
          <NavLink key={to} to={to} className="m-tab" viewTransition>
            {({ isActive }) => (
              <>
            <span className="m-tab-icon">
              {isActive && !sheet.open && <span className="m-tab-pill" aria-hidden />}
              <Icon size={22} strokeWidth={1.75} aria-hidden />
              {to === "/approvals" && pendingApprovals > 0 && (
                <span className="m-badge num" aria-label={`รอ ${pendingApprovals} รายการ`}>
                  {pendingApprovals}
                </span>
              )}
            </span>
            {label}
              </>
            )}
          </NavLink>
        ))}
        <button
          type="button"
          className={`m-tab${moreActive || sheet.open ? " active" : ""}`}
          aria-expanded={sheet.open}
          aria-controls="m-more"
          onClick={sheet.toggle}
        >
          <span className="m-tab-icon">
            {(moreActive || sheet.open) && <span className="m-tab-pill" aria-hidden />}
            <Ellipsis size={22} strokeWidth={1.75} aria-hidden />
            {setupIncomplete && <span className="m-dot m-dot-tab" aria-label="ยังตั้งค่าไม่ครบ" />}
          </span>
          เพิ่มเติม
        </button>
      </nav>
    </>
  );
}
