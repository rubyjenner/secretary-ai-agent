import { useEffect, useState } from "react";
import { api } from "../api";
import { Help } from "../Help";

// ข้อมูลพนักงาน แวนเนส พลัส: settings of the employee-info LINE OA (staff only, Thai only).
// The employee data itself lives in a Google Sheet.

type Viewer = { id: string; display_name: string; status: "pending" | "approved" | "blocked"; created_at: string; decided_at: string | null };
type Channel = { connected: boolean; channel_id?: string; basic_id?: string; webhook_path?: string };

const errText = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback);
const whenTh = (iso: string) => new Date(iso).toLocaleString("th-TH", { timeZone: "Asia/Bangkok" });
type Tab = "viewers" | "oa";

export function Employees() {
  const [tab, setTab] = useState<Tab>("viewers");
  const [pending, setPending] = useState(0);
  return (
    <>
      <h1>ข้อมูลพนักงาน แวนเนส พลัส</h1>
      <Help>
        ข้อมูลพนักงานเก็บและแก้ใน Google Sheet ที่เดียว บอทอ่านจากชีตนั้นแล้วตอบเป็นการ์ด (ดูอย่างเดียว) เพิ่มคอลัมน์ในชีตเมื่อไหร่ ช่องใหม่ก็ขึ้นในการ์ดเอง
        หน้านี้ใช้อนุมัติว่าใครถามบอทได้ และตั้งค่าเชื่อมต่อ
      </Help>
      <div className="inline" role="tablist" style={{ marginBottom: 14 }}>
        {(
          [
            ["viewers", pending > 0 ? `ผู้มีสิทธิ์ดู (รออนุมัติ ${pending})` : "ผู้มีสิทธิ์ดู"],
            ["oa", "เชื่อมต่อ (LINE OA + Google Sheet)"],
          ] as [Tab, string][]
        ).map(([k, label]) => (
          <button key={k} role="tab" aria-selected={tab === k} className={tab === k ? "primary small" : ""} onClick={() => setTab(k)}>
            {label}
          </button>
        ))}
      </div>
      {tab === "viewers" && <ViewersTab onPending={setPending} />}
      {tab === "oa" && <ChannelTab />}
      {tab !== "viewers" && <PendingProbe onPending={setPending} />}
    </>
  );
}

// keeps the "รออนุมัติ" number in the tab title fresh without opening that tab
function PendingProbe({ onPending }: { onPending: (n: number) => void }) {
  useEffect(() => {
    api<Viewer[]>("/api/platform/employee-viewers")
      .then((r) => onPending(r.filter((v) => v.status === "pending").length))
      .catch(() => undefined);
  }, [onPending]);
  return null;
}

// ---------------- who may ask the bot ----------------

const viewerText = { pending: "รออนุมัติ", approved: "อนุมัติแล้ว", blocked: "ปิดสิทธิ์" } as const;
const viewerChip = { pending: "awaiting_payment", approved: "ready", blocked: "rejected" } as const;

function ViewersTab({ onPending }: { onPending: (n: number) => void }) {
  const [rows, setRows] = useState<Viewer[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");

  const load = () =>
    api<Viewer[]>("/api/platform/employee-viewers")
      .then((r) => {
        setRows(r);
        onPending(r.filter((v) => v.status === "pending").length);
        setError("");
      })
      .catch((e) => setError(errText(e, "โหลดข้อมูลไม่สำเร็จ")))
      .finally(() => setLoaded(true));
  useEffect(() => {
    load();
    const t = setInterval(load, 10000);
    return () => clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const act = async (v: Viewer, what: "approve" | "block" | "delete") => {
    if (what === "delete" && !window.confirm(`ลบ "${v.display_name || "ไม่ทราบชื่อ"}" ออกจากรายการ? ถ้าเขาพิมพ์มาอีกจะกลายเป็นคำขอใหม่`)) return;
    try {
      if (what === "delete") await api(`/api/platform/employee-viewers/${v.id}`, { method: "DELETE" });
      else await api(`/api/platform/employee-viewers/${v.id}/${what}`, { method: "POST" });
      load();
    } catch (e) {
      setError(errText(e, "ไม่สำเร็จ"));
    }
  };

  return (
    <>
      <p className="hint">ข้อมูลพนักงานเป็นข้อมูลส่วนตัว ใครแอด OA แล้วพิมพ์มาจะอยู่สถานะ "รออนุมัติ" และดูอะไรไม่ได้จนกว่าจะกดอนุมัติที่นี่ ชื่อที่เห็นคือชื่อ LINE ของเขา</p>
      {error && <p className="todo">{error}</p>}
      <table>
        <thead><tr><th>ชื่อ LINE</th><th>สถานะ</th><th>ขอเมื่อ</th><th></th></tr></thead>
        <tbody>
          {loaded && rows.length === 0 && <tr><td colSpan={4} className="empty">ยังไม่มีใครขอสิทธิ์</td></tr>}
          {rows.map((v) => (
            <tr key={v.id} className={v.status === "pending" ? "needs" : ""}>
              <td>{v.display_name || "(ไม่ทราบชื่อ)"}</td>
              <td><span className={`chip ${viewerChip[v.status]}`}>{viewerText[v.status]}</span></td>
              <td>{whenTh(v.created_at)}</td>
              <td className="actions">
                {v.status !== "approved" && <button className="primary small" onClick={() => act(v, "approve")}>อนุมัติ</button>}{" "}
                {v.status === "approved" && <button onClick={() => act(v, "block")}>ปิดสิทธิ์</button>}{" "}
                <button onClick={() => act(v, "delete")}>ลบ</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

// ---------------- the LINE OA ----------------

function ChannelTab() {
  const [ch, setCh] = useState<Channel | null>(null);
  const [channelId, setChannelId] = useState("");
  const [secret, setSecret] = useState("");
  const [token, setToken] = useState("");
  const [basicId, setBasicId] = useState("");
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    api<Channel>("/api/platform/empinfo/channel")
      .then((r) => {
        setCh(r);
        setChannelId(r.channel_id ?? "");
        setBasicId(r.basic_id ?? "");
      })
      .catch((e) => setError(errText(e, "โหลดข้อมูลไม่สำเร็จ")));
  }, []);

  const save = async () => {
    setError("");
    setSaved(false);
    try {
      const r = await api<Channel>("/api/platform/empinfo/channel", {
        method: "PUT",
        body: JSON.stringify({ channel_id: channelId, channel_secret: secret, access_token: token, basic_id: basicId }),
      });
      setCh(r);
      setSecret("");
      setToken("");
      setSaved(true);
    } catch (e) {
      setError(errText(e, "บันทึกไม่สำเร็จ"));
    }
  };

  return (
    <>
      <SheetStatus />
      <ol className="how">
        <li>สร้าง LINE OA ใหม่ชื่อ "ข้อมูลพนักงาน แวนเนส พลัส" ใน LINE Developers เปิด Messaging API</li>
        <li>เอา Channel ID, Channel secret, Channel access token (long-lived) มากรอกด้านล่าง แล้วกดบันทึก</li>
        <li>นำ Webhook URL ที่ขึ้นหลังบันทึกไปใส่ใน LINE Developers แล้วเปิด "Use webhook" (ปิดข้อความตอบกลับอัตโนมัติของ OA Manager)</li>
        <li>แอด OA แล้วพิมพ์ข้อความ ไปอนุมัติตัวเองที่แท็บ "ผู้มีสิทธิ์ดู" จากนั้นลองพิมพ์ชื่อพนักงาน</li>
      </ol>
      {ch?.connected && (
        <div className="action ok">
          <span>
            เชื่อมต่อแล้ว {ch.basic_id && <strong>{ch.basic_id}</strong>}
            <small className="hint" style={{ display: "block" }}>
              Webhook URL = โดเมน HTTPS ของ backend + <code>{ch.webhook_path}</code> (เช่น https://โดเมนของคุณ{ch.webhook_path})
            </small>
          </span>
        </div>
      )}
      <div className="form">
        <strong>{ch?.connected ? "เปลี่ยน LINE OA" : "ผูก LINE OA"}</strong>
        <label>Channel ID<input value={channelId} onChange={(e) => setChannelId(e.target.value)} /></label>
        <label>Channel secret<input type="password" value={secret} onChange={(e) => setSecret(e.target.value)} autoComplete="off" /></label>
        <label>Channel access token<input type="password" value={token} onChange={(e) => setToken(e.target.value)} autoComplete="off" /></label>
        <label>Basic ID (ไม่บังคับ เช่น @xxxx)<input value={basicId} onChange={(e) => setBasicId(e.target.value)} /></label>
        {error && <p className="error">{error}</p>}
        {saved && <p className="hint">บันทึกแล้ว</p>}
        <div className="inline">
          <button className="primary" disabled={!channelId.trim() || !secret.trim() || !token.trim()} onClick={save}>บันทึก</button>
        </div>
      </div>
    </>
  );
}

type SheetInfo = { configured: boolean; ok: boolean; error?: string; service_account?: string; employees?: number; extra_columns?: string[]; warnings?: string[] };

function SheetStatus() {
  const [info, setInfo] = useState<SheetInfo | null>(null);
  const [busy, setBusy] = useState(false);
  const check = async () => {
    setBusy(true);
    try {
      setInfo(await api<SheetInfo>("/api/platform/empinfo/sheet"));
    } catch (e) {
      setInfo({ configured: false, ok: false, error: errText(e, "ตรวจสอบไม่สำเร็จ") });
    } finally {
      setBusy(false);
    }
  };
  useEffect(() => {
    check();
  }, []);
  return (
    <div className="card">
      <h2>Google Sheet (ข้อมูลพนักงาน)</h2>
      {info?.service_account && (
        <p>แชร์ชีตให้อีเมลนี้แบบ Viewer: <strong>{info.service_account}</strong></p>
      )}
      {info?.ok && (
        <>
          <p className="action ok">อ่านชีตได้ พบพนักงาน {info.employees} คน</p>
          <p className="hint">คอลัมน์เพิ่มเติมที่จะขึ้นในการ์ด: {info.extra_columns && info.extra_columns.length > 0 ? info.extra_columns.join(", ") : "(ไม่มี)"}</p>
        </>
      )}
      {info && !info.ok && <p className="todo">{info.error}</p>}
      {info?.warnings?.map((w) => <p key={w} className="todo">{w}</p>)}
      <p className="hint">
        แถวแรกของชีตคือหัวคอลัมน์: เลขพนักงาน, ชื่อ, นามสกุล, First name, Last name, ชื่อเล่น, ตำแหน่ง, วันเกิด, วันเริ่มงาน, วันสิ้นสุด (คอลัมน์อื่นที่มีหัวจะขึ้นในการ์ดทั้งหมด,
        หัวที่ขึ้นต้นด้วย # หรือ _ จะไม่ขึ้นการ์ด, อายุงานระบบคำนวณให้) ชีตแก้แล้วบอทเห็นภายใน 1 นาที
      </p>
      <div className="inline"><button disabled={busy} onClick={check}>{busy ? "กำลังตรวจ…" : "ทดสอบอ่านชีต"}</button></div>
    </div>
  );
}
