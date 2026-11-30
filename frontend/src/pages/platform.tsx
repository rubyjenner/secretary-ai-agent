import { useEffect, useState } from "react";
import { api, baht } from "../api";
import { Icon } from "../icons";
import { requestSteps, statusLabel } from "../labels";

type Row = {
  id: string;
  name: string;
  owner: string | null;
  members: number | null;
  package: string | null;
  status: string;
  basic_id: string | null;
  created_at: string;
};

function useRows(path: string) {
  const [rows, setRows] = useState<Row[]>([]);
  const [error, setError] = useState("");
  const load = () =>
    api<Row[]>(path)
      .then((r) => {
        setRows(r);
        setError("");
      })
      .catch(() => setError("เชื่อมต่อ backend ไม่ได้ ตรวจสอบว่า docker compose รันอยู่"));
  useEffect(() => {
    load();
  }, []);
  return { rows, error, load };
}

export function Requests() {
  const { rows, error, load } = useRows("/api/platform/requests");
  const [target, setTarget] = useState<Row | null>(null);
  const [channelId, setChannelId] = useState("");
  const [secret, setSecret] = useState("");
  const [token, setToken] = useState("");
  const [basicId, setBasicId] = useState("");
  const [formError, setFormError] = useState("");

  const attach = async () => {
    if (!target) return;
    setFormError("");
    try {
      await api(`/api/platform/clients/${target.id}/channel`, {
        method: "POST",
        body: JSON.stringify({ channel_id: channelId, channel_secret: secret, access_token: token, basic_id: basicId }),
      });
      setTarget(null);
      setChannelId("");
      setSecret("");
      setToken("");
      setBasicId("");
      load();
    } catch (e) {
      setFormError(e instanceof Error ? e.message : "บันทึกไม่สำเร็จ");
    }
  };

  return (
    <>
      <h1>คำขอใช้บริการ</h1>
      <p className="lead">คำขอจากหน้าร้านเรียงตามขั้นตอน ชำระเงินแล้วไปต่อเองโดยไม่ต้องอนุมัติ คนเข้ามาจัดการเฉพาะเคสพิเศษและตอนผูก LINE OA</p>
      {error && <p className="todo">{error}</p>}

      {rows.some((r) => r.status === "creating_oa") ? (
        <div className="action">
          <Icon name="alert" />
          <span>
            มี <strong>{rows.filter((r) => r.status === "creating_oa").length}</strong> รายที่ชำระเงินแล้วและรอสร้าง LINE OA
            กดปุ่ม "ผูก LINE OA" ที่แถวสีเน้นด้านล่าง
          </span>
        </div>
      ) : (
        <div className="action ok"><Icon name="check" /><span>ไม่มีงานค้าง ตอนนี้ไม่มีรายที่รอสร้าง LINE OA</span></div>
      )}

      <ol className="track">
        {requestSteps.map((s) => (
          <li key={s.key}>
            <strong>{rows.filter((r) => r.status === s.key).length}</strong>
            <span>{s.label}</span>
          </li>
        ))}
      </ol>

      <table>
        <thead>
          <tr><th>ลูกค้า</th><th>ผู้ขอใช้บริการ</th><th>แพ็กเกจ</th><th>สมาชิก</th><th>สถานะ</th><th></th></tr>
        </thead>
        <tbody>
          {rows.length === 0 && <tr><td colSpan={6} className="empty">ยังไม่มีคำขอ เมื่อลูกค้าขอใช้บริการจะแสดงที่นี่</td></tr>}
          {rows.map((r) => (
            <tr key={r.id} className={r.status === "creating_oa" ? "needs" : ""}>
              <td>{r.name}</td>
              <td>{r.owner ?? "-"}</td>
              <td>{r.package ?? "-"}</td>
              <td>{r.members ?? "-"}</td>
              <td><span className={`chip ${r.status}`}>{statusLabel(r.status)}</span></td>
              <td>{r.status === "creating_oa" && <button className="primary small" onClick={() => setTarget(r)}>ผูก LINE OA</button>}</td>
            </tr>
          ))}
        </tbody>
      </table>

      {target && (
        <div className="form">
          <strong>ผูก LINE OA ให้ {target.name}</strong>
          <p className="hint">สร้าง OA ใต้ LINE Provider เดียวกับหน้าร้าน แล้วนำค่าจาก LINE มากรอก</p>
          <label>Channel ID<input value={channelId} onChange={(e) => setChannelId(e.target.value)} /></label>
          <label>Channel secret<input value={secret} onChange={(e) => setSecret(e.target.value)} /></label>
          <label>Channel access token<input value={token} onChange={(e) => setToken(e.target.value)} /></label>
          <label>LINE ID (เช่น @abc123)<input value={basicId} onChange={(e) => setBasicId(e.target.value)} /></label>
          {formError && <p className="error">{formError}</p>}
          <div className="inline">
            <button className="primary" onClick={attach}>บันทึกและเปลี่ยนเป็นพร้อมใช้งาน</button>
            <button onClick={() => setTarget(null)}>ยกเลิก</button>
          </div>
        </div>
      )}
    </>
  );
}

export function Clients() {
  const { rows, error } = useRows("/api/platform/clients");
  return (
    <>
      <h1>ลูกค้า</h1>
      <p className="lead">ลูกค้าที่ใช้งานอยู่ และ LINE OA เลขาของแต่ละราย</p>
      {error && <p className="todo">{error}</p>}
      <table>
        <thead><tr><th>ลูกค้า</th><th>แพ็กเกจ</th><th>LINE OA เลขา</th></tr></thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id}><td>{r.name}</td><td>{r.package ?? "-"}</td><td>{r.basic_id ?? "-"}</td></tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

export function Payments() {
  return (
    <>
      <h1>การชำระเงิน</h1>
      <p className="lead">ยอดที่ลูกค้าชำระ ยืนยันอัตโนมัติจากผู้ให้บริการชำระเงิน ({baht(0)} = ยังไม่มีข้อมูล)</p>
      <p className="todo">ยังไม่ทำ: รอเลือกช่องทางชำระเงิน (PromptPay / payment gateway) ตอนนี้ใช้ปุ่มจำลองในหน้าร้านแทน</p>
    </>
  );
}

type SupportMsg = {
  id: string;
  text: string;
  client: string | null;
  status: string;
  created_at: string;
  last_sender: "user" | "team" | null;
};
type SupportEvent = { sender: "user" | "team"; text: string; created_at: string };

export function Support() {
  const [rows, setRows] = useState<SupportMsg[]>([]);
  const [error, setError] = useState("");
  const [target, setTarget] = useState<SupportMsg | null>(null);
  const [thread, setThread] = useState<SupportEvent[]>([]);
  const [reply, setReply] = useState("");
  const [formError, setFormError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = () =>
    api<SupportMsg[]>("/api/platform/support")
      .then((r) => {
        setRows(r);
        setError("");
      })
      .catch(() => setError("เชื่อมต่อ backend ไม่ได้ ตรวจสอบว่า docker compose รันอยู่"));

  const loadThread = (id: string) =>
    api<SupportEvent[]>(`/api/platform/support/${id}/events`)
      .then(setThread)
      .catch(() => {});

  useEffect(() => {
    load();
  }, []);

  // New messages from users show up without reloading the page.
  useEffect(() => {
    const t = setInterval(() => {
      load();
      if (target) loadThread(target.id);
    }, 10000);
    return () => clearInterval(t);
  }, [target]);

  const open = (m: SupportMsg) => {
    setTarget(m);
    setThread([]);
    setReply("");
    setFormError("");
    loadThread(m.id);
  };

  const send = async () => {
    if (!target || !reply.trim()) return;
    setBusy(true);
    setFormError("");
    try {
      await api(`/api/platform/support/${target.id}/reply`, { method: "POST", body: JSON.stringify({ text: reply }) });
      setReply("");
      loadThread(target.id);
      load();
    } catch (e) {
      setFormError(e instanceof Error ? e.message : "ส่งไม่สำเร็จ");
    } finally {
      setBusy(false);
    }
  };

  const close = async () => {
    if (!target) return;
    setBusy(true);
    setFormError("");
    try {
      await api(`/api/platform/support/${target.id}/resolve`, { method: "POST", body: JSON.stringify({ reply }) });
      setTarget(null);
      setReply("");
      load();
    } catch (e) {
      setFormError(e instanceof Error ? e.message : "บันทึกไม่สำเร็จ");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <h1>ข้อความถึงทีมงาน</h1>
      <p className="lead">
        ข้อความที่ผู้ใช้ส่งผ่านปุ่ม "ติดต่อทีมงาน" ใน LINE ตอบกลับได้หลายรอบจากที่นี่ ระบบจะส่งไปที่แชต LINE ของเขา
        เรื่องจะเปิดค้างไว้จนกว่าจะกดปิดเรื่อง หรือปิดเองเมื่อทีมงานตอบแล้วผู้ใช้เงียบเกิน 15 นาที
      </p>
      {error && <p className="todo">{error}</p>}

      <table>
        <thead>
          <tr><th>เมื่อ</th><th>ลูกค้า</th><th>ข้อความแรก</th><th>สถานะ</th><th></th></tr>
        </thead>
        <tbody>
          {rows.length === 0 && <tr><td colSpan={5} className="empty">ยังไม่มีข้อความ เมื่อลูกค้ากด "ติดต่อทีมงาน" ใน LINE จะแสดงที่นี่</td></tr>}
          {rows.map((m) => (
            <tr key={m.id} className={m.status === "open" && m.last_sender !== "team" ? "needs" : ""}>
              <td>{new Date(m.created_at).toLocaleString("th-TH")}</td>
              <td>{m.client ?? "-"}</td>
              <td>{m.text}</td>
              <td>
                <span className={`chip ${m.status === "open" ? "awaiting_payment" : "ready"}`}>
                  {m.status !== "open" ? "ปิดแล้ว" : m.last_sender === "team" ? "ตอบแล้ว รอผู้ใช้" : "รอตอบ"}
                </span>
              </td>
              <td>{m.status === "open" && <button onClick={() => open(m)}>เปิดบทสนทนา</button>}</td>
            </tr>
          ))}
        </tbody>
      </table>

      {target && (
        <div className="form">
          <strong>บทสนทนา{target.client ? ` · ${target.client}` : ""}</strong>
          <div className="thread">
            {thread.map((e, i) => (
              <div key={i} className={`bubble ${e.sender}`}>
                <div className="hint">
                  {e.sender === "team" ? "ทีมงาน" : "ผู้ใช้"} · {new Date(e.created_at).toLocaleTimeString("th-TH")}
                </div>
                {e.text}
              </div>
            ))}
          </div>
          <label>
            ข้อความตอบกลับ ข้อความที่ส่งนับโควตาข้อความของ LINE OA
            <textarea rows={3} value={reply} onChange={(e) => setReply(e.target.value)} />
          </label>
          {formError && <p className="error">{formError}</p>}
          <div className="inline">
            <button className="primary" disabled={busy || !reply.trim()} onClick={send}>ส่งข้อความ</button>
            <button disabled={busy} onClick={close}>{reply.trim() ? "ส่งและปิดเรื่อง" : "ปิดเรื่อง"}</button>
            <button onClick={() => setTarget(null)}>ซ่อน</button>
          </div>
        </div>
      )}
    </>
  );
}
