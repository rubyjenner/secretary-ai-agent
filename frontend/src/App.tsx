import { useEffect, useRef, useState } from "react";
import { bellEnabled, ring, setBellEnabled } from "./bell";
import { api } from "./api";
import { Icon } from "./icons";
import { setTheme, useTheme, type ThemeMode } from "./theme";
import { setLang, useLang } from "./i18n";
import { Store } from "./pages/store";
import { RequireAdmin } from "./pages/login";
import { Requests, Clients, Payments, PaymentSettings, Support, CentralDocs, History } from "./pages/platform";
import { Employees } from "./pages/employees";
import { RequireClient, Overview, QAPage, UnansweredPage, MembersPage, DocumentsPage, Menus, CampaignsPage, TrainingPage, ApplicationsPage, AppointmentsPage } from "./pages/client";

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
      { key: "paysettings", label: "ตั้งค่าบัญชีรับเงิน", icon: "grid" },
      { key: "centraldocs", label: "คลังเอกสารกลาง", icon: "folder" },
      { key: "employees", label: "ข้อมูลพนักงาน", icon: "users" },
      { key: "history", label: "ประวัติการดำเนินการ", icon: "history" },
    ],
  },
  {
    key: "client",
    title: "ลูกค้า",
    caption: "สำหรับเจ้าของทีม (เข้าด้วยลิงก์จาก LINE)",
    icon: "users",
    items: [
      { key: "overview", label: "ภาพรวม", icon: "home" },
      { key: "qa", label: "คลัง Q&A", icon: "help" },
      { key: "unanswered", label: "คำถามที่ตอบไม่ได้", icon: "alert" },
      { key: "members", label: "สมาชิกและทีม", icon: "users" },
      { key: "documents", label: "คลังเอกสาร", icon: "folder" },
      { key: "campaigns", label: "Sales Campaign", icon: "campaign" },
      { key: "training", label: "Training", icon: "training" },
      { key: "applications", label: "ใบสมัคร", icon: "application" },
      { key: "appointments", label: "นัดหมาย", icon: "check" },
      { key: "menus", label: "เมนูงานเลขา a–f", icon: "grid" },
    ],
  },
];

const pages: Record<string, () => JSX.Element> = {
  store: Store,
  requests: Requests,
  clients: Clients,
  payments: Payments,
  paysettings: PaymentSettings,
  support: Support,
  centraldocs: CentralDocs,
  employees: Employees,
  history: History,
  overview: Overview,
  qa: QAPage,
  unanswered: UnansweredPage,
  members: MembersPage,
  documents: DocumentsPage,
  campaigns: CampaignsPage,
  training: TrainingPage,
  applications: ApplicationsPage,
  appointments: AppointmentsPage,
  menus: Menus,
};

// Counts of things the team has to act on, shown as badges. Silent when not logged in.
function useBadges() {
  const [badges, setBadges] = useState<Record<string, number>>({});
  const [staff, setStaff] = useState(false);
  const [ready, setReady] = useState(false); // first check finished
  useEffect(() => {
    let stop = false;
    const load = async () => {
      const next: Record<string, number> = {};
      try {
        const r = await api<{ status: string; payment_status?: string | null }[]>("/api/platform/requests");
        next.requests = r.filter((x) => x.status === "creating_oa").length;
        // slips waiting for the team to check (also counts a slip sent again after a rejection)
        next.verifying = r.filter((x) => (x as { payment_status?: string | null }).payment_status === "verifying").length;
        next.payments = next.verifying; // badge on the "การชำระเงิน" menu = slips waiting to be checked
        if (!stop) setStaff(true);
        const s = await api<{ status: string; last_sender: string | null }[]>("/api/platform/support");
        next.support = s.filter((x) => x.status === "open" && x.last_sender !== "team").length;
        const v = await api<{ status: string }[]>("/api/platform/employee-viewers");
        next.employees = v.filter((x) => x.status === "pending").length;
      } catch {
        /* not logged in or backend down: no badges */
        if (!stop) setStaff(false);
      }
      if (!stop) {
        setBadges(next);
        setReady(true);
      }
    };
    load();
    const t = setInterval(load, 10000);
    return () => {
      stop = true;
      clearInterval(t);
    };
  }, []);
  return { badges, staff, ready };
}

// What each badge number means, shown on hover (a first-time admin sees only a number otherwise).
const badgeHint: Record<string, string> = {
  requests: "คำขอที่ชำระแล้วและรอผูก LINE OA เลขา",
  payments: "สลิปที่ลูกค้าส่งมาและรอตรวจยอด",
  support: "ข้อความจากลูกค้าที่ยังไม่ได้ตอบ",
  employees: "คนที่ขอสิทธิ์ดูข้อมูลพนักงาน รออนุมัติ",
};

// Rings when something new needs the team: a slip to check, a request waiting for its OA,
// or a message to the team. Stays quiet on the first load and when nothing grew.
function useBell(badges: Record<string, number>, active: boolean) {
  const last = useRef<Record<string, number> | null>(null);
  useEffect(() => {
    if (!active) {
      last.current = null;
      return;
    }
    if (Object.keys(badges).length === 0) return; // nobody logged in yet / first load not finished
    const prev = last.current;
    last.current = badges;
    if (!prev || !bellEnabled()) return;
    const grew = ["verifying", "requests", "support", "employees"].some((k) => (badges[k] ?? 0) > (prev[k] ?? 0));
    if (grew) ring();
  }, [badges, active]);
}

export default function App() {
  // A login link from the bot opens the client area straight away.
  const [page, setPage] = useState(() => (window.location.hash.startsWith("#login=") ? "overview" : "store"));
  const { badges, staff, ready: staffReady } = useBadges();
  const [owner, setOwner] = useState(false);
  const [ownerReady, setOwnerReady] = useState(false);
  useEffect(() => {
    let stop = false;
    const check = () => api("/api/client/me")
      .then(() => !stop && setOwner(true))
      .catch(() => !stop && setOwner(false))
      .finally(() => !stop && setOwnerReady(true));
    check();
    const timer = setInterval(check, 10000);
    return () => {
      stop = true;
      clearInterval(timer);
    };
  }, []);
  const [bell, setBell] = useState(bellEnabled);
  const theme = useTheme();
  const lang = useLang();

  const group = groups.find((g) => g.items.some((i) => i.key === page)) ?? groups[0];
  const item = group.items.find((i) => i.key === page)!;
  const Page = pages[page];
  useBell(badges, true); // badges stay empty when nobody is logged in, so this is silent for customers
  const todo = (badges.verifying ?? 0) + (badges.requests ?? 0) + (badges.support ?? 0);
  useEffect(() => {
    document.title = group.key === "platform" && todo > 0 ? `(${todo}) Secretary AI Agent` : "Secretary AI Agent";
  }, [todo, group.key]);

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
          {groups.filter((g) => g.key === "store" || g.key === group.key || (g.key === "platform" && staff) || (g.key === "client" && owner)).map((g) => (
            <section key={g.key} className={`navgroup ${g.key === group.key && (staff || owner) ? "open" : ""}`}>
              {(staff || owner) && (
                <div className="navtitle">
                  <span>{g.title}</span>
                  <small>{g.caption}</small>
                </div>
              )}
              {g.items.map((n) => (
                <button key={n.key} className={n.key === page ? "active" : ""} onClick={() => setPage(n.key)}>
                  <Icon name={n.icon} />
                  <span>{n.label}</span>
                  {badges[n.key] ? <b className="badge" title={badgeHint[n.key] ?? "มีเรื่องที่ต้องทำ"}>{badges[n.key]}</b> : null}
                </button>
              ))}
            </section>
          ))}
        </nav>
        {staffReady && ownerReady && !staff && !owner && group.key === "store" && (
          <div className="sidefoot">
            <button type="button" onClick={() => setPage("overview")}>
              <Icon name="chat" size={16} />
              <span>เป็นลูกค้าแล้ว? เข้าจัดการเลขาของทีม</span>
            </button>
            <button type="button" onClick={() => setPage("requests")}>
              <Icon name="lock" size={16} />
              <span>สำหรับทีมงาน</span>
            </button>
          </div>
        )}
      </aside>

      <div className="content">
        <header className="topbar">
          <span className="crumb">
            {group.title} <i>›</i> <strong>{item.label}</strong>
          </span>
          <div className="tools">
            {staff && (
              <button
                type="button"
                className={`iconbtn ${bell ? "" : "off"}`}
                aria-pressed={bell}
                onClick={() => {
                  const next = !bell;
                  setBell(next);
                  setBellEnabled(next);
                }}
                title={bell ? "เสียงแจ้งเตือน: เปิด (กดเพื่อปิด)" : "เสียงแจ้งเตือน: ปิด (กดเพื่อเปิด และลองฟังเสียง)"}
                aria-label="เสียงกระดิ่งเมื่อมีสลิปใหม่ คำขอใหม่ หรือข้อความถึงทีมงาน"
              >
                <Icon name={bell ? "bell" : "bellOff"} size={19} />
                {todo > 0 && <span className="ping" aria-hidden="true" />}
              </button>
            )}
            <div className="seg" role="group" aria-label="ธีม">
              {(
                [
                  ["light", "sun", "สว่าง"],
                  ["dark", "moon", "มืด"],
                  ["system", "monitor", "ตามเครื่อง"],
                ] as [ThemeMode, string, string][]
              ).map(([m, icon, label]) => (
                <button key={m} type="button" aria-pressed={theme === m} title={label} aria-label={label} onClick={() => setTheme(m)}>
                  <Icon name={icon} size={17} />
                </button>
              ))}
            </div>
            <button type="button" className="iconbtn lang" title="ภาษา" aria-label="ภาษา" onClick={() => setLang(lang === "th" ? "en" : "th")}>
              <Icon name="globe" size={18} />
              <span>{lang === "th" ? "ไทย" : "EN"}</span>
            </button>
          </div>
          <span className={`pill ${group.key}`}>{group.key === "store" ? "มุมมองลูกค้า" : group.key === "platform" ? "มุมมองทีมงาน" : "มุมมองเจ้าของทีม"}</span>
        </header>
        <main className="main" {...(group.key === "platform" ? { "data-no-i18n": "" } : {})}>
          {group.key === "platform" ? (
            <RequireAdmin>
              <Page />
            </RequireAdmin>
          ) : group.key === "client" ? (
            <RequireClient>
              <Page />
            </RequireClient>
          ) : (
            <Page />
          )}
        </main>
      </div>
    </div>
  );
}
