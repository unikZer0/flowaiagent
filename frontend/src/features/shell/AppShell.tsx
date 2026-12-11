import { Activity, Building2, CalendarClock, LayoutDashboard, LogOut, MessageCircle, PanelLeftClose, PanelLeftOpen, Plug, ShieldCheck, Users } from "lucide-react";
import { useEffect, useState } from "react";
import { FlowMark } from "../../components/FlowMark";
import { NavLink, Outlet, useLocation } from "react-router-dom";
import { usingMocks } from "../../services/api/flowApi";
import { useSession } from "../auth/SessionProvider";
import { MobileNav } from "./MobileNav";
import { useShellData } from "./useShellData";

const NAV = [
  { to: "/overview", label: "ภาพรวม", Icon: LayoutDashboard },
  { to: "/chat", label: "แชต", Icon: MessageCircle },
  { to: "/activity", label: "กิจกรรม", Icon: Activity },
  { to: "/approvals", label: "รออนุมัติ", Icon: ShieldCheck },
  { to: "/brief", label: "Brief", Icon: CalendarClock },
  { to: "/assistants", label: "AI ของธุรกิจ", Icon: Users },
  { to: "/connections", label: "การเชื่อมต่อ", Icon: Plug },
];

export function AppShell() {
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
        <div className="rail-foot">
          {shopName && <span className="shop-name" title={shopName}><Building2 size={17} aria-hidden /><span className="nav-label">{shopName}</span></span>}
          {usingMocks && <span className="demo-flag" title="ข้อมูลตัวอย่าง"><span className="nav-label">ข้อมูลตัวอย่าง</span></span>}
          <button type="button" className="btn btn-ghost btn-sm rail-signout" title="ออกจากระบบ" onClick={signOut}>
            <LogOut size={16} aria-hidden /> <span className="nav-label">ออกจากระบบ</span>
          </button>
        </div>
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
          <Outlet />
        </div>
      </main>
    </div>
  );
}
