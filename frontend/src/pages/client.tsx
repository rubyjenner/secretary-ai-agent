import { DateTimeField } from "./datetime";
import { ReactNode, useEffect, useState } from "react";
import { api } from "../api";
import { menus } from "../mock";
import { t, fmtDateTime } from "../i18n";

type Me = { name: string; role: string };

// A login link token must be redeemed once. React StrictMode runs effects twice in dev, so the
// request is kept at module level and shared instead of being sent twice (the second one would fail).
let loginPromise: Promise<Me> | null = null;

// Wraps the client (customer) pages. The owner signs in with the one-time link the bot sends
// when they type t("เข้าเว็บ") in their secretary OA.
export function RequireClient({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null);
  const [checked, setChecked] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const hash = window.location.hash;
    if (hash.startsWith("#login=")) {
      const token = hash.slice("#login=".length);
      // Remove the token from the address bar right away.
      window.history.replaceState(null, "", window.location.pathname + window.location.search);
      loginPromise = api<Me>("/api/client-auth/redeem", { method: "POST", body: JSON.stringify({ token }) });
    }
    (loginPromise ?? api<Me>("/api/client/me"))
      .then((m) => {
        setMe(m);
        setError("");
      })
      .catch((e) => {
        setMe(null);
        setError(loginPromise ? (e instanceof Error ? e.message : t("เข้าสู่ระบบไม่สำเร็จ")) : "");
      })
      .finally(() => {
        loginPromise = null;
        setChecked(true);
      });
  }, []);

  const logout = async () => {
    await api("/api/client-auth/logout", { method: "POST" }).catch(() => undefined);
    setMe(null);
  };

  if (!checked) return <p className="lead">{t("กำลังตรวจสอบการเข้าสู่ระบบ...")}</p>;

  if (!me) {
    return (
      <>
        <h1>{t("เข้าสู่ระบบสำหรับผู้ดูแลทีม")}</h1>
        <p className="lead">{t("หน้านี้ใช้จัดการเลขา AI ของทีมคุณ เข้าได้ด้วยลิงก์จาก LINE เท่านั้น")}</p>
        {error && <p className="todo">{error}</p>}
        <ol className="how">
          <li>{t("เปิด LINE OA เลขาของทีมคุณ ด้วยบัญชีที่ส่งรหัสคำขอไว้ตอนขอใช้บริการ")}</li>
          <li>{t("พิมพ์")}{" "}<strong>{t("เข้าเว็บ")}</strong></li>
          <li>{t("เปิดลิงก์ที่บอทส่งให้ ลิงก์ใช้ได้ครั้งเดียวและหมดอายุใน 10 นาที")}</li>
        </ol>
      </>
    );
  }

  return (
    <>
      <div className="bar">
        <span>{t("ทีม")}{" "}{me.name}</span>
        <button onClick={logout}>{t("ออกจากระบบ")}</button>
      </div>
      {children}
    </>
  );
}

// ---------- shared ----------

type QA = { id: string; question: string; answer: string; category: string; keywords: string[]; status: string };
type Unanswered = { id: string; text: string; created_at: string };
type Member = { id: string; name: string | null; team: string | null; position: string | null; status: string };
type Doc = { id: string; title: string; url: string; category: string; from_central: boolean };
type CentralChoice = { id: string; title: string; url: string; category: string; imported: boolean };

function useList<T>(path: string) {
  const [rows, setRows] = useState<T[]>([]);
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  const load = () =>
    api<T[]>(path)
      .then((r) => {
        setRows(r);
        setError("");
      })
      .catch((e) => setError(e instanceof Error ? e.message : t("โหลดข้อมูลไม่สำเร็จ")))
      .finally(() => setLoaded(true));
  useEffect(() => {
    load();
  }, []);
  return { rows, error, loaded, load };
}

const when = fmtDateTime;

type QAFormValues = { question: string; answer: string; category: string; keywords: string };

function QAForm(props: {
  title: string;
  initial: QAFormValues;
  submitLabel: string;
  onSubmit: (v: QAFormValues) => Promise<void>;
  onCancel?: () => void;
}) {
  const [v, setV] = useState(props.initial);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const set = (k: keyof QAFormValues) => (e: { target: { value: string } }) => setV({ ...v, [k]: e.target.value });

  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      await props.onSubmit(v);
    } catch (e) {
      setError(e instanceof Error ? e.message : t("บันทึกไม่สำเร็จ"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="form">
      <strong>{props.title}</strong>
      <label>{t("คำถาม")}<input value={v.question} onChange={set("question")} maxLength={500} />
      </label>
      <label>{t("คำตอบ")}<textarea rows={4} value={v.answer} onChange={set("answer")} maxLength={4800} />
      </label>
      <div className="grid2">
        <label>{t("หมวด (ไม่บังคับ)")}<input value={v.category} onChange={set("category")} maxLength={50} />
        </label>
        <label>{t("คำที่คนมักพิมพ์ (คั่นด้วยจุลภาค)")}<input value={v.keywords} onChange={set("keywords")} placeholder={t("เช่น ลา, ลาป่วย, ลากิจ")} />
        </label>
      </div>
      <p className="hint">{t("คำที่คนมักพิมพ์ช่วยให้บอทหาคำตอบเจอแม้ผู้ถามพิมพ์ไม่ตรงกับคำถาม")}</p>
      {error && <p className="error">{error}</p>}
      <div className="inline">
        <button className="primary" disabled={busy || !v.question.trim() || !v.answer.trim()} onClick={submit}>
          {props.submitLabel}
        </button>
        {props.onCancel && <button onClick={props.onCancel}>{t("ยกเลิก")}</button>}
      </div>
    </div>
  );
}

const toBody = (v: QAFormValues) => ({
  question: v.question,
  answer: v.answer,
  category: v.category,
  keywords: v.keywords.split(/[,，]/).map((k) => k.trim()).filter(Boolean),
});

const emptyQA: QAFormValues = { question: "", answer: "", category: "", keywords: "" };

// ---------- pages ----------

export function Overview() {
  const qa = useList<QA>("/api/client/qa");
  const un = useList<Unanswered>("/api/client/qa/unanswered");
  const mem = useList<Member>("/api/client/members");
  const docs = useList<Doc>("/api/client/documents");
  return (
    <>
      <h1>{t("ภาพรวม")}</h1>
      <p className="lead">{t("ข้อมูลในหน้านี้เห็นได้เฉพาะทีมของคุณ")}</p>
      <ul className="stats">
        <li><strong>{qa.rows.length}</strong><span>{t("คำถามในคลัง")}</span></li>
        <li><strong>{un.rows.length}</strong><span>{t("คำถามที่ตอบไม่ได้")}</span></li>
        <li><strong>{mem.rows.filter((m) => m.status === "active").length}</strong><span>{t("สมาชิกที่ใช้งานอยู่")}</span></li>
        <li><strong>{docs.rows.length}</strong><span>{t("เอกสารในคลังทีม")}</span></li>
      </ul>
      {un.rows.length > 0 && (
        <div className="action">
          <span>{t("มี")}{" "}<strong>{un.rows.length}</strong>{" "}{t("คำถามที่บอทตอบไม่ได้ ไปที่ “คำถามที่ตอบไม่ได้” เพื่อเพิ่มคำตอบ")}</span>
        </div>
      )}
    </>
  );
}

export function QAPage() {
  const { rows, error, loaded, load } = useList<QA>("/api/client/qa");
  const [editing, setEditing] = useState<QA | null>(null);
  const [actionError, setActionError] = useState("");

  const add = async (v: QAFormValues) => {
    await api("/api/client/qa", { method: "POST", body: JSON.stringify(toBody(v)) });
    load();
  };
  const save = async (v: QAFormValues) => {
    if (!editing) return;
    await api(`/api/client/qa/${editing.id}`, { method: "PUT", body: JSON.stringify({ ...toBody(v), status: editing.status }) });
    setEditing(null);
    load();
  };
  const toggle = async (q: QA) => {
    setActionError("");
    try {
      await api(`/api/client/qa/${q.id}`, {
        method: "PUT",
        body: JSON.stringify({ question: q.question, answer: q.answer, category: q.category, keywords: q.keywords, status: q.status === "active" ? "paused" : "active" }),
      });
      load();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : t("บันทึกไม่สำเร็จ"));
    }
  };
  const remove = async (q: QA) => {
    if (!window.confirm(t("ลบคำถาม “{0}” ?", q.question))) return;
    setActionError("");
    try {
      await api(`/api/client/qa/${q.id}`, { method: "DELETE" });
      load();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : t("ลบไม่สำเร็จ"));
    }
  };

  return (
    <>
      <h1>{t("คลัง Q&A")}</h1>
      <p className="lead">{t("เพิ่มและแก้คำถาม-คำตอบได้เอง บอทใน LINE จะใช้คำตอบเหล่านี้ตอบสมาชิกทันที")}</p>
      {error && <p className="todo">{error}</p>}
      {actionError && <p className="error">{actionError}</p>}

      {editing ? (
        <QAForm
          key={editing.id}
          title={t("แก้ไขคำถาม")}
          initial={{ question: editing.question, answer: editing.answer, category: editing.category, keywords: editing.keywords.join(", ") }}
          submitLabel={t("บันทึก")}
          onSubmit={save}
          onCancel={() => setEditing(null)}
        />
      ) : (
        <QAForm title={t("เพิ่มคำถามใหม่")} initial={emptyQA} submitLabel={t("เพิ่มคำถาม")} onSubmit={add} key={rows.length} />
      )}

      <table>
        <thead>
          <tr><th>{t("คำถาม")}</th><th>{t("หมวด")}</th><th>{t("สถานะ")}</th><th></th></tr>
        </thead>
        <tbody>
          {loaded && rows.length === 0 && <tr><td colSpan={4} className="empty">{t("ยังไม่มี Q&A เพิ่มคำถามแรกด้านบนได้เลย")}</td></tr>}
          {rows.map((q) => (
            <tr key={q.id}>
              <td>
                {q.question}
                {q.keywords.length > 0 && <div className="hint">{t("คำที่คนมักพิมพ์:")}{" "}{q.keywords.join(", ")}</div>}
              </td>
              <td>{q.category || "-"}</td>
              <td><span className={`chip ${q.status === "active" ? "ready" : "awaiting_payment"}`}>{q.status === "active" ? t("เปิดใช้") : t("ปิดชั่วคราว")}</span></td>
              <td className="actions">
                <button onClick={() => setEditing(q)}>{t("แก้ไข")}</button>{" "}
                <button onClick={() => toggle(q)}>{q.status === "active" ? t("ปิดชั่วคราว") : t("เปิดใช้")}</button>{" "}
                <button onClick={() => remove(q)}>{t("ลบ")}</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

export function UnansweredPage() {
  const { rows, error, loaded, load } = useList<Unanswered>("/api/client/qa/unanswered");
  const [target, setTarget] = useState<Unanswered | null>(null);
  const [actionError, setActionError] = useState("");

  const convert = async (v: QAFormValues) => {
    if (!target) return;
    await api(`/api/client/qa/unanswered/${target.id}/convert`, { method: "POST", body: JSON.stringify(toBody(v)) });
    setTarget(null);
    load();
  };
  const dismiss = async (u: Unanswered) => {
    setActionError("");
    try {
      await api(`/api/client/qa/unanswered/${u.id}/dismiss`, { method: "POST" });
      load();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : t("บันทึกไม่สำเร็จ"));
    }
  };

  return (
    <>
      <h1>{t("คำถามที่ตอบไม่ได้")}</h1>
      <p className="lead">{t("คำถามที่บอทหาคำตอบไม่เจอ เพิ่มคำตอบเป็น Q&A แล้วครั้งต่อไปบอทจะตอบได้")}</p>
      {error && <p className="todo">{error}</p>}
      {actionError && <p className="error">{actionError}</p>}

      {target && (
        <QAForm
          key={target.id}
          title={t("เพิ่มเป็น Q&A")}
          initial={{ ...emptyQA, question: target.text }}
          submitLabel={t("เพิ่มเป็น Q&A")}
          onSubmit={convert}
          onCancel={() => setTarget(null)}
        />
      )}

      <table>
        <thead><tr><th>{t("ข้อความ")}</th><th>{t("เมื่อ")}</th><th></th></tr></thead>
        <tbody>
          {loaded && rows.length === 0 && <tr><td colSpan={3} className="empty">{t("ไม่มีคำถามที่ค้างอยู่")}</td></tr>}
          {rows.map((u) => (
            <tr key={u.id}>
              <td>{u.text}</td>
              <td>{when(u.created_at)}</td>
              <td className="actions">
                <button className="primary small" onClick={() => setTarget(u)}>{t("เพิ่มเป็น Q&A")}</button>{" "}
                <button onClick={() => dismiss(u)}>{t("ไม่ต้องตอบ")}</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

const memberStatus: Record<string, string> = { active: "ใช้งาน", disabled: "ปิดสิทธิ์", pending: "รออนุมัติ" };

export function MembersPage() {
  const { rows, error, loaded, load } = useList<Member>("/api/client/members");
  const [actionError, setActionError] = useState("");

  const setStatus = async (m: Member, status: "active" | "disabled") => {
    if (status === "disabled" && !window.confirm(t("ปิดสิทธิ์ {0} ?", m.name ?? t("สมาชิกคนนี้")))) return;
    setActionError("");
    try {
      await api(`/api/client/members/${m.id}/status`, { method: "POST", body: JSON.stringify({ status }) });
      load();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : t("บันทึกไม่สำเร็จ"));
    }
  };

  return (
    <>
      <h1>{t("สมาชิกและทีม")}</h1>
      <p className="lead">{t("เชิญลูกน้องโดยพิมพ์")}{" "}<strong>{t("เชิญสมาชิก")}</strong>{" "}{t("ใน LINE OA เลขา จะได้รหัสเชิญ 1 รหัสต่อ 1 คน")}</p>
      {error && <p className="todo">{error}</p>}
      {actionError && <p className="error">{actionError}</p>}
      <table>
        <thead><tr><th>{t("ชื่อ")}</th><th>{t("ทีม")}</th><th>{t("ตำแหน่ง")}</th><th>{t("สถานะ")}</th><th></th></tr></thead>
        <tbody>
          {loaded && rows.length === 0 && <tr><td colSpan={5} className="empty">{t("ยังไม่มีสมาชิก ให้ลูกทีมส่งรหัสเชิญใน LINE OA เลขา")}</td></tr>}
          {rows.map((m) => (
            <tr key={m.id}>
              <td>{m.name ?? "-"}</td>
              <td>{m.team ?? "-"}</td>
              <td>{m.position ?? "-"}</td>
              <td><span className={`chip ${m.status === "active" ? "ready" : m.status === "disabled" ? "rejected" : "awaiting_payment"}`}>{t(memberStatus[m.status] ?? m.status)}</span></td>
              <td className="actions">
                {m.status === "active" && <button onClick={() => setStatus(m, "disabled")}>{t("ปิดสิทธิ์")}</button>}
                {m.status === "disabled" && <button onClick={() => setStatus(m, "active")}>{t("เปิดสิทธิ์")}</button>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="todo">{t("รอตกลงกับ partner: สมาชิกเข้าทีมด้วยรหัสเชิญได้เลยหรือต้องอนุมัติ ตอนนี้เข้าได้เลย")}</p>
    </>
  );
}


// ---------- documents (two layers: central library + this team's library) ----------

export function DocumentsPage() {
  const mine = useList<Doc>("/api/client/documents");
  const central = useList<CentralChoice>("/api/client/documents/central");
  const [picking, setPicking] = useState(false);
  const [adding, setAdding] = useState(false);
  const [title, setTitle] = useState("");
  const [url, setUrl] = useState("");
  const [category, setCategory] = useState("");
  const [formError, setFormError] = useState("");
  const [actionError, setActionError] = useState("");
  const [busy, setBusy] = useState(false);

  const reload = () => {
    mine.load();
    central.load();
  };

  const add = async () => {
    setBusy(true);
    setFormError("");
    try {
      await api("/api/client/documents", { method: "POST", body: JSON.stringify({ title, url, category }) });
      setTitle("");
      setUrl("");
      setCategory("");
      setAdding(false);
      reload();
    } catch (e) {
      setFormError(e instanceof Error ? e.message : t("บันทึกไม่สำเร็จ"));
    } finally {
      setBusy(false);
    }
  };

  const importDoc = async (d: CentralChoice) => {
    setActionError("");
    try {
      await api(`/api/client/documents/import/${d.id}`, { method: "POST" });
      reload();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : t("ดึงเอกสารไม่สำเร็จ"));
    }
  };

  const remove = async (d: Doc) => {
    const note = d.from_central ? t("เอกสารต้นฉบับในคลังกลางไม่ถูกลบ") : t("ลบแล้วกู้คืนไม่ได้");
    if (!window.confirm(t("เอาเอกสาร “{0}” ออกจากคลังของทีม? ({1})", d.title, note))) return;
    setActionError("");
    try {
      await api(`/api/client/documents/${d.id}`, { method: "DELETE" });
      reload();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : t("ลบไม่สำเร็จ"));
    }
  };

  const available = central.rows.filter((d) => !d.imported);

  return (
    <>
      <h1>{t("คลังเอกสาร")}</h1>
      <p className="lead">{t("เอกสารที่สมาชิกเปิดดูได้จากเมนู Documents ใน LINE เลขา ดึงเอกสารมาตรฐานจากคลังกลางได้ หรือเพิ่มลิงก์ของทีมเอง (เช่น Google Drive) และเอาออกจากคลังของทีมได้ตลอด")}</p>
      {mine.error && <p className="todo">{mine.error}</p>}
      {actionError && <p className="error">{actionError}</p>}

      <div className="inline">
        <button className="primary" onClick={() => { setPicking(!picking); setAdding(false); }}>{t("+ ดึงจากคลังกลาง")}</button>
        <button className="primary" onClick={() => { setAdding(!adding); setPicking(false); }}>{t("+ เพิ่มลิงก์เอกสารใหม่")}</button>
      </div>

      {picking && (
        <div className="form">
          <strong>{t("คลังกลาง")}</strong>
          {central.loaded && available.length === 0 && (
            <p className="hint">{central.rows.length === 0 ? t("ยังไม่มีเอกสารในคลังกลาง") : t("ดึงมาครบทุกรายการแล้ว")}</p>
          )}
          {available.map((d) => (
            <div key={d.id} className="inline">
              <span>{d.category ? `[${d.category}] ` : ""}{d.title}</span>
              <button className="primary small" onClick={() => importDoc(d)}>{t("ดึงเข้าคลังทีม")}</button>
            </div>
          ))}
          <div className="inline"><button onClick={() => setPicking(false)}>{t("ปิด")}</button></div>
        </div>
      )}

      {adding && (
        <div className="form">
          <strong>{t("เพิ่มลิงก์เอกสาร")}</strong>
          <label>{t("ชื่อเอกสาร")}<input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} /></label>
          <label>{t("ลิงก์ (ขึ้นต้นด้วย https://)")}<input value={url} onChange={(e) => setUrl(e.target.value)} maxLength={2000} placeholder="https://drive.google.com/..." /></label>
          <label>{t("หมวด (ไม่บังคับ)")}<input value={category} onChange={(e) => setCategory(e.target.value)} maxLength={50} /></label>
          <p className="hint">{t("ตั้งสิทธิ์แชร์ของไฟล์ให้สมาชิกเปิดได้ก่อน (เช่น Google Drive ให้ “ทุกคนที่มีลิงก์”) ระบบเก็บเฉพาะลิงก์ ไม่เก็บไฟล์")}</p>
          {formError && <p className="error">{formError}</p>}
          <div className="inline">
            <button className="primary" disabled={busy || !title.trim() || !url.trim()} onClick={add}>{t("เพิ่ม")}</button>
            <button onClick={() => setAdding(false)}>{t("ยกเลิก")}</button>
          </div>
        </div>
      )}

      <table>
        <thead><tr><th>{t("ชื่อเอกสาร")}</th><th>{t("หมวด")}</th><th>{t("ที่มา")}</th><th></th></tr></thead>
        <tbody>
          {mine.loaded && mine.rows.length === 0 && <tr><td colSpan={4} className="empty">{t("ยังไม่มีเอกสารในคลังของทีม")}</td></tr>}
          {mine.rows.map((d) => (
            <tr key={d.id}>
              <td><a href={d.url} target="_blank" rel="noopener noreferrer">{d.title}</a></td>
              <td>{d.category || "-"}</td>
              <td><span className={`chip ${d.from_central ? "paid" : "received"}`}>{d.from_central ? t("คลังกลาง") : t("ของทีมเอง")}</span></td>
              <td className="actions"><button onClick={() => remove(d)}>{t("เอาออก")}</button></td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="todo">{t("ตอนนี้รองรับลิงก์เท่านั้น ถ้าต้องการอัปโหลดไฟล์เก็บในระบบ ต้องตกลงเรื่องที่เก็บไฟล์และความปลอดภัยก่อน")}</p>
    </>
  );
}

type MenuContent = { id: string; title: string; description: string; url: string; starts_at: string | null; ends_at: string | null; status: string; created_at: string; updated_at: string };
// ISO time from the server (UTC) -> "YYYY-MM-DDTHH:mm" in the browser's own time zone, so editing shows the same time that was entered.
function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

type ContentKind = "campaigns" | "training";
function ContentManager({ kind }: { kind: ContentKind }) {
  const path = `/api/client/${kind}`;
  const { rows, error, loaded, load } = useList<MenuContent>(path);
  const [editing, setEditing] = useState<MenuContent | null>(null);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [url, setUrl] = useState("");
  const [startsAt, setStartsAt] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [status, setStatus] = useState("active");
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);
  const isCampaign = kind === "campaigns";
  const heading = isCampaign ? "Sales Campaign" : "Training";
  const reset = () => { setEditing(null); setTitle(""); setDescription(""); setUrl(""); setStartsAt(""); setEndsAt(""); setStatus("active"); setFormError(""); };
  const beginEdit = (x: MenuContent) => { setEditing(x); setTitle(x.title); setDescription(x.description); setUrl(x.url); setStartsAt(toLocalInput(x.starts_at)); setEndsAt(toLocalInput(x.ends_at)); setStatus(x.status); };
  const save = async () => {
    setBusy(true); setFormError("");
    const body = { title, description, url, starts_at: startsAt ? new Date(startsAt).toISOString() : null, ends_at: endsAt ? new Date(endsAt).toISOString() : null, status };
    try { await api(editing?.id ? `${path}/${editing.id}` : path, { method: editing?.id ? "PUT" : "POST", body: JSON.stringify(body) }); reset(); load(); }
    catch (e) { setFormError(e instanceof Error ? e.message : t("บันทึกไม่สำเร็จ")); }
    finally { setBusy(false); }
  };
  const remove = async (x: MenuContent) => { if (!window.confirm(t("ลบรายการ {0} ?", x.title))) return; try { await api(`${path}/${x.id}`, { method: "DELETE" }); load(); } catch (e) { setFormError(e instanceof Error ? e.message : t("ลบไม่สำเร็จ")); } };
  const toggle = async (x: MenuContent) => { try { await api(`${path}/${x.id}`, { method: "PUT", body: JSON.stringify({ title: x.title, description: x.description, url: x.url, starts_at: x.starts_at, ends_at: x.ends_at, status: x.status === "active" ? "paused" : "active" }) }); load(); } catch (e) { setFormError(e instanceof Error ? e.message : t("เปลี่ยนสถานะไม่สำเร็จ")); } };
  return <>
    <h1>{heading}</h1>
    <p className="lead">{t("เจ้าของทีมเพิ่มและจัดการข้อมูลได้ สมาชิกดูรายการที่เปิดใช้งานได้จากเมนู")}{" "}{heading}{" "}{t("ใน LINE OA เลขา")}</p>
    {error && <p className="todo">{error}</p>}{formError && <p className="error">{formError}</p>}
    <div className="inline"><button className="primary" onClick={() => { if (editing) reset(); else setEditing({ id: "", title: "", description: "", url: "", starts_at: null, ends_at: null, status: "active", created_at: "", updated_at: "" }); }}>{t("+ เพิ่ม")}{" "}{isCampaign ? t("แคมเปญ") : t("หลักสูตร")}</button></div>
    {editing && <div className="form"><strong>{editing.id ? t("แก้ไข") : t("เพิ่ม")}{isCampaign ? t("แคมเปญ") : t("หลักสูตรอบรม")}</strong>
      <label>{t("ชื่อรายการ")}<input value={title} onChange={e => setTitle(e.target.value)} maxLength={200}/></label>
      <label>{t("รายละเอียด")}<textarea rows={3} value={description} onChange={e => setDescription(e.target.value)} maxLength={2000}/></label>
      <label>{t("ลิงก์เพิ่มเติม (ไม่บังคับ)")}<input value={url} onChange={e => setUrl(e.target.value)} placeholder="https://..." maxLength={2000}/></label>
      <div className="grid2"><DateTimeField label={t("วัน/เวลาเริ่ม")} value={startsAt} onChange={setStartsAt}/><DateTimeField label={t("วัน/เวลาสิ้นสุด")} value={endsAt} onChange={setEndsAt}/></div>
      <label>{t("สถานะ")}<select value={status} onChange={e => setStatus(e.target.value)}><option value="active">{t("เปิดให้สมาชิกเห็น")}</option><option value="paused">{t("ปิดชั่วคราว")}</option></select></label>
      <div className="inline"><button className="primary" disabled={busy || !title.trim()} onClick={save}>{t("บันทึก")}</button><button onClick={reset}>{t("ยกเลิก")}</button></div>
    </div>}
    <table><thead><tr><th>{t("ชื่อ")}</th><th>{t("กำหนดการ")}</th><th>{t("สถานะ")}</th><th></th></tr></thead><tbody>
      {loaded && rows.length === 0 && <tr><td colSpan={4} className="empty">{t("ยังไม่มีข้อมูล เพิ่มรายการแรกได้เลย")}</td></tr>}
      {rows.map(x => <tr key={x.id}><td><strong>{x.title}</strong>{x.description && <div className="hint">{x.description}</div>}{x.url && <div><a href={x.url} target="_blank" rel="noopener noreferrer">{t("เปิดลิงก์")}</a></div>}</td><td>{x.starts_at ? when(x.starts_at) : t("ไม่ระบุ")}{x.ends_at ? ` – ${when(x.ends_at)}` : ""}</td><td><span className={`chip ${x.status === "active" ? "ready" : "awaiting_payment"}`}>{x.status === "active" ? t("เปิดใช้งาน") : t("ปิดชั่วคราว")}</span></td><td className="actions"><button onClick={() => beginEdit(x)}>{t("แก้ไข")}</button> <button onClick={() => toggle(x)}>{x.status === "active" ? t("ปิด") : t("เปิด")}</button> <button onClick={() => remove(x)}>{t("ลบ")}</button></td></tr>)}
    </tbody></table>
  </>;
}
export function CampaignsPage() { return <ContentManager kind="campaigns" />; }
export function TrainingPage() { return <ContentManager kind="training" />; }

const applicationLabels: Record<string,string> = { agent_exam: "สมัครสอบตัวแทน", fa_prime: "เข้าโครงการ FA Prime", fa_standard: "เข้าโครงการ FA Standard", ic_course: "สมัครเรียน IC license", ic_exam: "สมัครสอบ IC license" };
const applicationStatuses: Record<string,string> = { received: "รับเรื่อง", reviewing: "กำลังตรวจ", approved: "ผ่าน", rejected: "ไม่ผ่าน" };
type Application = { id: string; applicant_name: string; applicant_line_user_id: string; application_type: string; status: string; note: string; created_at: string; updated_at: string };
export function ApplicationsPage() {
 const { rows, error, loaded, load } = useList<Application>("/api/client/applications");
 const [notes,setNotes] = useState<Record<string,string>>({}); const [saving,setSaving] = useState(""); const [actionError,setActionError] = useState("");
 const update = async (a:Application,status:string) => { setSaving(a.id);setActionError("");try{await api(`/api/client/applications/${a.id}`,{method:"PUT",body:JSON.stringify({status,note:notes[a.id] ?? a.note})});load();}catch(e){setActionError(e instanceof Error?e.message:t("อัปเดตไม่สำเร็จ"));}finally{setSaving("");} };
 return <><h1>{t("ใบสมัคร (Application)")}</h1><p className="lead">{t("สมาชิกยื่นสมัครผ่าน LINE OA เลขาได้ หัวหน้าทีมตรวจสอบและอัปเดตสถานะที่หน้านี้")}</p>
 {error && <p className="todo">{error}</p>}{actionError && <p className="error">{actionError}</p>}
 <div className="action"><strong>{t("ประเภทใบสมัคร")}</strong><p>{t("สมัครสอบตัวแทน · FA Prime · FA Standard · สมัครเรียน IC license · สมัครสอบ IC license")}</p><span className="hint">{t("สถานะ: รับเรื่อง → กำลังตรวจ → ผ่าน / ไม่ผ่าน")}</span></div>
 <table><thead><tr><th>{t("ผู้สมัคร")}</th><th>{t("ประเภท")}</th><th>{t("วันที่ยื่น")}</th><th>{t("สถานะ")}</th><th>{t("หมายเหตุ / อัปเดต")}</th></tr></thead><tbody>
 {loaded && rows.length===0 && <tr><td colSpan={5} className="empty">{t("ยังไม่มีใบสมัคร เมื่อสมาชิกยื่นผ่าน LINE รายการจะแสดงที่นี่")}</td></tr>}
 {rows.map(a=><tr key={a.id}><td>{a.applicant_name || t("สมาชิก")}<div className="hint">{a.applicant_line_user_id.slice(0,8)}…</div></td><td>{t(applicationLabels[a.application_type] || a.application_type)}</td><td>{when(a.created_at)}</td><td><span className={`chip ${a.status === "approved" ? "ready" : a.status === "rejected" ? "rejected" : "awaiting_payment"}`}>{t(applicationStatuses[a.status] || a.status)}</span></td><td><input value={notes[a.id] ?? a.note} onChange={e=>setNotes({...notes,[a.id]:e.target.value})} placeholder={t("หมายเหตุถึงผู้สมัคร")} maxLength={1000}/><div className="inline"><button disabled={saving===a.id} onClick={()=>update(a,"received")}>{t("รับเรื่อง")}</button><button disabled={saving===a.id} onClick={()=>update(a,"reviewing")}>{t("กำลังตรวจ")}</button><button className="primary" disabled={saving===a.id} onClick={()=>update(a,"approved")}>{t("ผ่าน")}</button><button disabled={saving===a.id} onClick={()=>update(a,"rejected")}>{t("ไม่ผ่าน")}</button></div></td></tr>)}
 </tbody></table></>;
}

type Appointment = { id: string; code: string; kind: string; title: string; description: string; url: string; starts_at: string; ends_at: string; capacity: number | null; registered: number; created_at: string };
export function AppointmentsPage() {
 const { rows, error, loaded, load } = useList<Appointment>("/api/client/appointments");
 const [adding,setAdding]=useState(false);const [kind,setKind]=useState("leader_slot");const [title,setTitle]=useState("");const [description,setDescription]=useState("");const [url,setUrl]=useState("");const [startsAt,setStartsAt]=useState("");const [endsAt,setEndsAt]=useState("");const [capacity,setCapacity]=useState("");const [busy,setBusy]=useState(false);const [formError,setFormError]=useState("");
 const reset=()=>{setAdding(false);setTitle("");setDescription("");setUrl("");setStartsAt("");setEndsAt("");setCapacity("");setFormError("");};
 const save=async()=>{setBusy(true);setFormError("");try{await api("/api/client/appointments",{method:"POST",body:JSON.stringify({kind,title,description,url,starts_at:new Date(startsAt).toISOString(),ends_at:new Date(endsAt).toISOString(),capacity:kind==="leader_slot"?1:(capacity?Number(capacity):null)})});reset();load();}catch(e){setFormError(e instanceof Error?e.message:t("สร้างนัดหมายไม่สำเร็จ"));}finally{setBusy(false);}};
 const remove=async(a:Appointment)=>{if(!window.confirm(t("ลบรายการ {0} และการลงทะเบียนทั้งหมด?", a.title)))return;try{await api(`/api/client/appointments/${a.id}`,{method:"DELETE"});load();}catch(e){setFormError(e instanceof Error?e.message:t("ลบไม่สำเร็จ"));}};
 return <><h1>{t("นัดหมาย (Appointment)")}</h1><p className="lead">{t("สร้างช่วงเวลานัดกับหัวหน้าให้สมาชิกจอง หรือสร้าง Event นัดรวมทีม/นัดสอบ/นัดประชุมให้สมาชิกลงทะเบียน")}</p>
 {error&&<p className="todo">{error}</p>}{formError&&<p className="error">{formError}</p>}
 <div className="inline"><button className="primary" onClick={()=>setAdding(!adding)}>{t("+ สร้างนัดหมาย / Event")}</button></div>
 {adding&&<div className="form"><strong>{t("สร้างรายการใหม่")}</strong>
 <label>{t("ประเภท")}<select value={kind} onChange={e=>setKind(e.target.value)}><option value="leader_slot">{t("นัดเฉพาะหัวหน้า (สมาชิกจองเวลา)")}</option><option value="team_event">{t("Event รวมทีม (สมาชิกลงทะเบียน)")}</option></select></label>
 <label>{t("หัวข้อ")}<input value={title} onChange={e=>setTitle(e.target.value)} maxLength={200} placeholder={t("เช่น นัดคุยกับหัวหน้าทีม / ประชุมทีม")}/></label>
 <label>{t("รายละเอียด")}<textarea rows={3} value={description} onChange={e=>setDescription(e.target.value)} maxLength={2000}/></label>
 <label>{t("ลิงก์เพิ่มเติม (ไม่บังคับ)")}<input value={url} onChange={e=>setUrl(e.target.value)} placeholder="https://..."/></label>
 <div className="grid2"><DateTimeField label={t("เริ่ม")} value={startsAt} onChange={setStartsAt}/><DateTimeField label={t("สิ้นสุด")} value={endsAt} onChange={setEndsAt}/></div>
 {kind==="team_event"&&<label>{t("จำนวนผู้เข้าร่วมสูงสุด (เว้นว่าง = ไม่จำกัด)")}<input type="number" min="1" value={capacity} onChange={e=>setCapacity(e.target.value)}/></label>}
 {kind==="leader_slot"&&<p className="hint">{t("แต่ละช่วงเวลาให้สมาชิกจองได้ 1 คน เมื่อมีคนจองแล้วคนอื่นจะจองช่วงเดียวกันไม่ได้")}</p>}
 <div className="inline"><button className="primary" disabled={busy||!title.trim()||!startsAt||!endsAt} onClick={save}>{t("สร้าง")}</button><button onClick={reset}>{t("ยกเลิก")}</button></div></div>}
 <table><thead><tr><th>{t("รายการ")}</th><th>{t("วันเวลา")}</th><th>{t("ผู้ลงทะเบียน")}</th><th>{t("รหัส")}</th><th></th></tr></thead><tbody>
 {loaded&&rows.length===0&&<tr><td colSpan={5} className="empty">{t("ยังไม่มีนัดหมาย สร้างรายการแรกได้เลย")}</td></tr>}
 {rows.map(a=><tr key={a.id}><td><strong>{a.kind==="leader_slot"?t("นัดเฉพาะหัวหน้า"):t("Event รวมทีม")}</strong><div>{a.title}</div>{a.description&&<div className="hint">{a.description}</div>}{a.url&&<a href={a.url} target="_blank" rel="noopener noreferrer">{t("เปิดลิงก์")}</a>}</td><td>{when(a.starts_at)}<div className="hint">{t("ถึง")}{" "}{when(a.ends_at)}</div></td><td>{a.registered}{a.capacity?` / ${a.capacity}`:t(" คน")}</td><td><strong>{a.code}</strong><div className="hint">{a.kind==="leader_slot"?t("พิมพ์ จอง "):t("พิมพ์ เข้าร่วม ")}{a.code}</div></td><td><button onClick={()=>remove(a)}>{t("ลบ")}</button></td></tr>)}
 </tbody></table><p className="hint">{t("สมาชิกเปิดเมนู Appointment ใน LINE เพื่อดูรายการและรหัสลงทะเบียน หากจองผิดสามารถพิมพ์ “ยกเลิกนัด รหัส” ได้")}</p></>;
}

export function Menus() {
  return (
    <>
      <h1>{t("เมนูงานเลขา a–f")}</h1>
      <p className="lead">{t("เมนูใน Rich menu 6 ปุ่ม สถานะการพัฒนา")}</p>
      <div className="menus">
        {menus.map((m) => (
          <div key={m.key} className="menu">
            <span className="key">{m.key}</span>
            <span>{m.name}</span>
            <small>{m.key === "f" || m.key === "e" || m.key === "a" || m.key === "b" || m.key === "c" || m.key === "d" ? t("เริ่มใช้งานได้") : t("อยู่ระหว่างพัฒนา")}</small>
          </div>
        ))}
      </div>
    </>
  );
}
