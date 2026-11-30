import { useState } from "react";
import { Store } from "./pages/store";
import { RequireAdmin } from "./pages/login";
import { Requests, Clients, Payments, Support } from "./pages/platform";
import { Overview, QA, Unanswered, Members, Menus } from "./pages/client";

type Role = "store" | "platform" | "client";

const nav: Record<Role, { key: string; label: string }[]> = {
  store: [{ key: "store", label: "ขอใช้บริการ" }],
  platform: [
    { key: "requests", label: "คำขอใช้บริการ" },
    { key: "clients", label: "ลูกค้า" },
    { key: "payments", label: "การชำระเงิน" },
    { key: "support", label: "ข้อความถึงทีมงาน" },
  ],
  client: [
    { key: "overview", label: "ภาพรวม" },
    { key: "qa", label: "คลัง Q&A" },
    { key: "unanswered", label: "คำถามที่ตอบไม่ได้" },
    { key: "members", label: "สมาชิกและทีม" },
    { key: "menus", label: "เมนูงานเลขา a–f" },
  ],
};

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

export default function App() {
  const [role, setRole] = useState<Role>("store");
  const [page, setPage] = useState("store");

  const switchRole = (r: Role) => {
    setRole(r);
    setPage(nav[r][0].key);
  };

  const Page = pages[page];

  return (
    <div className="shell">
      <aside className="side">
        <div className="brand">Secretary AI Agent</div>

        <div className="roles" role="tablist" aria-label="มุมมอง">
          <button role="tab" aria-selected={role === "store"} onClick={() => switchRole("store")}>
            หน้าร้าน
          </button>
          <button role="tab" aria-selected={role === "platform"} onClick={() => switchRole("platform")}>
            ส่วนกลาง
          </button>
          <button role="tab" aria-selected={role === "client"} onClick={() => switchRole("client")}>
            ลูกค้า
          </button>
        </div>

        <nav>
          {nav[role].map((n) => (
            <button key={n.key} className={n.key === page ? "active" : ""} onClick={() => setPage(n.key)}>
              {n.label}
            </button>
          ))}
        </nav>

        <p className="note">หน้าร้านและส่วนกลางเชื่อม backend จริง ส่วนกลางต้องล็อกอิน ฝั่งลูกค้ายังใช้ข้อมูลจำลอง</p>
      </aside>

      <main className="main">
        {role === "platform" ? (
          <RequireAdmin>
            <Page />
          </RequireAdmin>
        ) : (
          <Page />
        )}
      </main>
    </div>
  );
}
