import { useEffect, useState } from "react";
import { api } from "./api";
import { Icon } from "./icons";
import { Store } from "./pages/store";
import { RequireAdmin } from "./pages/login";
import { Requests, Clients, Payments, Support } from "./pages/platform";
import { Overview, QA, Unanswered, Members, Menus } from "./pages/client";

type Group = "store" | "platform" | "client";

type Item = { key: string; label: string; icon: string };

// Three audiences, each with its own group in the sidebar, so it is always clear who a page is for.
const groups: { key: Group; title: string; caption: string; icon: string; items: Item[] }[] = [
  {
    key: "store",
    title: "หน้าร้าน",
    caption: "สิ่งที่ลูกค้าเห็นตอนขอใช้บริการ",
    icon: "store",
    items: [{ key: "store", label: "ขอใช้บริการ", icon: "store" }],
  },
  {
    key: "platform",
    title: "ส่วนกลาง",
    caption: "สำหรับทีมงาน (ต้องล็อกอิน)",
    icon: "inbox",
    items: [
      { key: "requests", label: "คำขอใช้บริการ", icon: "inbox" },
      { key: "support", label: "ข้อความถึงทีมงาน", icon: "chat" },
      { key: "clients", label: "ลูกค้า", icon: "users" },
      { key: "payments", label: "การชำระเงิน", icon: "wallet" },
    ],
  },
  {
    key: "client",
    title: "ลูกค้า",
    caption: "ตัวอย่างหน้าของลูกค้า (ข้อมูลจำลอง)",
    icon: "users",
    items: [
      { key: "overview", label: "ภาพรวม", icon: "home" },
      { key: "qa", label: "คลัง Q&A", icon: "help" },
      { key: "unanswered", label: "คำถามที่ตอบไม่ได้", icon: "alert" },
      { key: "members", label: "สมาชิกและทีม", icon: "users" },
      { key: "menus", label: "เมนูงานเลขา a–f", icon: "grid" },
    ],
  },
];

const pages: Record<string, () => JSX.Element> = {
  store: Store,
  requests: Requests,
  clients: Clients,
  payments: Payments,
  support: Support,
  overview: Overview,
  qa: QA,
  unanswered: Unanswered,
  members: Members,
  menus: Menus,
};

// Counts of things the team has to act on, shown as badges. Silent when not logged in.
function useBadges() {
  const [badges, setBadges] = useState<Record<string, number>>({});
  useEffect(() => {
    let stop = false;
    const load = async () => {
      const next: Record<string, number> = {};
      try {
        const r = await api<{ status: string }[]>("/api/platform/requests");
        next.requests = r.filter((x) => x.status === "creating_oa").length;
        const s = await api<{ status: string; last_sender: string | null }[]>("/api/platform/support");
        next.support = s.filter((x) => x.status === "open" && x.last_sender !== "team").length;
      } catch {
        /* not logged in or backend down: no badges */
      }
      if (!stop) setBadges(next);
    };
    load();
    const t = setInterval(load, 20000);
    return () => {
      stop = true;
      clearInterval(t);
    };
  }, []);
  return badges;
}

export default function App() {
  const [page, setPage] = useState("store");
  const badges = useBadges();

  const group = groups.find((g) => g.items.some((i) => i.key === page)) ?? groups[0];
  const item = group.items.find((i) => i.key === page)!;
  const Page = pages[page];

  return (
    <div className="shell">
      <aside className="side">
        <div className="brand">
          <span className="logo" aria-hidden="true"><Icon name="chat" size={20} /></span>
          <span>
            <strong>Secretary AI Agent</strong>
            <small>เลขา AI ผ่าน LINE</small>
          </span>
        </div>

        <nav aria-label="เมนูหลัก">
          {groups.map((g) => (
            <section key={g.key} className={`navgroup ${g.key === group.key ? "open" : ""}`}>
              <div className="navtitle">
                <span>{g.title}</span>
                <small>{g.caption}</small>
              </div>
              {g.items.map((n) => (
                <button key={n.key} className={n.key === page ? "active" : ""} onClick={() => setPage(n.key)}>
                  <Icon name={n.icon} />
                  <span>{n.label}</span>
                  {badges[n.key] ? <b className="badge" title="มีเรื่องที่ต้องทำ">{badges[n.key]}</b> : null}
                </button>
              ))}
            </section>
          ))}
        </nav>
      </aside>

      <div className="content">
        <header className="topbar">
          <span className="crumb">
            {group.title} <i>›</i> <strong>{item.label}</strong>
          </span>
          <span className={`pill ${group.key}`}>{group.key === "store" ? "มุมมองลูกค้า" : group.key === "platform" ? "มุมมองทีมงาน" : "ตัวอย่าง"}</span>
        </header>
        <main className="main">
          {group.key === "platform" ? (
            <RequireAdmin>
              <Page />
            </RequireAdmin>
          ) : (
            <Page />
          )}
        </main>
      </div>
    </div>
  );
}
