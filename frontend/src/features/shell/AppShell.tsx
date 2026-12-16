import {
  CalendarClock,
  LayoutDashboard,
  LogOut,
  MessageCircle,
  PanelLeftClose,
  PanelLeftOpen,
  Plug,
  Settings,
  ShieldCheck,
  Store,
  Users,
} from "lucide-react";
import { useEffect, useState } from "react";
import { FlowMark } from "../../components/FlowMark";
import { NavLink, Outlet, useLocation } from "react-router-dom";
import { useChat } from "../chat/useChat";
import { usingMocks } from "../../services/api/flowApi";
import { useSession } from "../auth/SessionProvider";
import { MobileNav } from "./MobileNav";
import { useAccountMenu, useShellData } from "./useShellData";

const NAV = [
  { to: "/overview", label: "ภาพรวม", Icon: LayoutDashboard },
  { to: "/chat", label: "แชต", Icon: MessageCircle },
  { to: "/approvals", label: "รออนุมัติ", Icon: ShieldCheck },
  { to: "/brief", label: "Brief", Icon: CalendarClock },
];

/** Set-up pages, reached from the gear at the foot of the sidebar. */
const SETTINGS = [
  { to: "/assistants", label: "ผู้ช่วย AI", Icon: Users },
  { to: "/connections", label: "การเชื่อมต่อ", Icon: Plug },
];

export function AppShell() {
  const chat = useChat();
  const { signOut } = useSession();
  const { shopName, pendingApprovals, setupIncomplete } = useShellData();
  const { pathname } = useLocation();
  const [sidebarExpanded, setSidebarExpanded] = useState(() => localStorage.getItem("flow.sidebar") === "expanded");

  useEffect(() => {
    localStorage.setItem("flow.sidebar", sidebarExpanded ? "expanded" : "collapsed");
  }, [sidebarExpanded]);

  return (
    <div className={`shell${sidebarExpanded ? " is-expanded" : ""}`}>
      <aside className={`rail${sidebarExpanded ? " is-expanded" : ""}`}>
        <div className="rail-head">
        <div className="brand">
          <span className="brand-mark">
            <FlowMark size={21} />
          </span>
          <span className="brand-name">Flow AI Agent<small className="brand-sub">POWERED BY AA&amp;CC</small></span>
        </div>
          <button
            type="button"
            className="sidebar-toggle"
            onClick={() => setSidebarExpanded((expanded) => !expanded)}
            aria-label={sidebarExpanded ? "ยุบแถบเมนู" : "ขยายแถบเมนู"}
            aria-expanded={sidebarExpanded}
            title={sidebarExpanded ? "ยุบแถบเมนู" : "ขยายแถบเมนู"}
          >
            {sidebarExpanded ? <PanelLeftClose size={19} aria-hidden /> : <PanelLeftOpen size={19} aria-hidden />}
          </button>
        </div>
        <nav className="nav" aria-label="เมนูหลัก">
          {NAV.map(({ to, label, Icon }) => (
            <NavLink key={to} to={to} title={label} aria-label={label} viewTransition>
              {({ isActive }) => (
                <>
              {isActive && <span className="nav-pill" aria-hidden />}
              <Icon size={20} strokeWidth={1.75} aria-hidden />
              <span className="nav-label">{label}</span>
              {to === "/approvals" && pendingApprovals > 0 && (
                <span className="nav-count num" aria-label={`รอ ${pendingApprovals} รายการ`}>
                  {pendingApprovals}
                </span>
              )}
                </>
              )}
            </NavLink>
          ))}
        </nav>
        <AccountMenu shopName={shopName} setupIncomplete={setupIncomplete} onSignOut={signOut} />
      </aside>
      <MobileNav
        shopName={shopName}
        pendingApprovals={pendingApprovals}
        setupIncomplete={setupIncomplete}
        demo={usingMocks}
        onSignOut={signOut}
      />
      <main className="main">
        <div key={pathname} className="page-enter">
          <Outlet context={chat} />
        </div>
      </main>
    </div>
  );
}

interface AccountMenuProps {
  shopName: string;
  setupIncomplete: boolean;
  onSignOut: () => void;
}

/** Shop name with a gear; the gear opens settings and sign-out. */
function AccountMenu({ shopName, setupIncomplete, onSignOut }: AccountMenuProps) {
  const menu = useAccountMenu();
  const { pathname } = useLocation();
  const onSettingsPage = SETTINGS.some(({ to }) => pathname.startsWith(to));
  const name = shopName || "ร้านของคุณ";
  return (
    <div className="rail-foot account" ref={menu.ref}>
      {menu.open && (
        <div className="account-menu" id="account-menu">
          <nav aria-label="ตั้งค่า">
            {SETTINGS.map(({ to, label, Icon }) => (
              <NavLink key={to} to={to} className="account-item">
                <Icon size={18} strokeWidth={1.75} aria-hidden />
                <span>{label}</span>
                {to === "/connections" && setupIncomplete && <span className="account-dot" aria-label="ยังตั้งค่าไม่ครบ" />}
              </NavLink>
            ))}
          </nav>
          <hr />
          <button type="button" className="account-item" onClick={onSignOut}>
            <LogOut size={18} strokeWidth={1.75} aria-hidden />
            <span>ออกจากระบบ</span>
          </button>
        </div>
      )}
      <button
        type="button"
        className="account-trigger"
        data-alert={setupIncomplete || undefined}
        data-current={onSettingsPage || undefined}
        aria-expanded={menu.open}
        aria-controls="account-menu"
        aria-label={`ตั้งค่า · ${name}`}
        title="ตั้งค่า"
        onClick={menu.toggle}
      >
        <span className="account-avatar" aria-hidden>
          <Store size={17} strokeWidth={1.9} />
        </span>
        <span className="account-text nav-label">
          <strong>{name}</strong>
          {usingMocks && <small>ข้อมูลตัวอย่าง</small>}
        </span>
        <span className="account-gear" aria-hidden>
          <Settings size={19} strokeWidth={1.75} />
          {setupIncomplete && <span className="account-dot" />}
        </span>
      </button>
    </div>
  );
}
