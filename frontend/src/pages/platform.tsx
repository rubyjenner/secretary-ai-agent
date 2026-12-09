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
  payment_status: string | null;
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
  const [notice, setNotice] = useState("");

  const attach = async () => {
    if (!target) return;
    setFormError("");
    setNotice("");
    try {
      const res = await api<{ status: string; held: boolean }>(`/api/platform/clients/${target.id}/channel`, {
        method: "POST",
        body: JSON.stringify({ channel_id: channelId, channel_secret: secret, access_token: token, basic_id: basicId }),
      });
      setNotice(
        res.held
          ? `ผูก OA ให้ ${target.name} แล้ว แต่ยังไม่ส่งมอบ ระบบจะส่งลิงก์ให้ลูกค้าเองเมื่อกด "ยืนยันรับเงิน" ที่การชำระเงิน`
          : `ผูก OA ให้ ${target.name} แล้ว และส่งลิงก์พร้อมใช้งานให้ลูกค้าแล้ว`,
      );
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
      {notice && <div className="action ok"><Icon name="check" /><span>{notice}</span></div>}

      {rows.some((r) => r.status === "creating_oa") ? (
        <div className="action">
          <Icon name="alert" />
          <span>
            มี <strong>{rows.filter((r) => r.status === "creating_oa").length}</strong> รายที่ส่งสลิปหรือชำระเงินแล้วและรอสร้าง LINE OA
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
              <td>
                <span className={`chip ${r.status}`}>{statusLabel(r.status)}</span>
                {(r.status === "creating_oa" || r.status === "ready") && r.payment_status && r.payment_status !== "paid" && (
                  <div className="hint">{r.payment_status === "verifying" ? "ยังไม่ยืนยันยอด (รอตรวจสลิป)" : "สลิปไม่ผ่าน รอลูกค้าส่งใหม่"}</div>
                )}
                {r.status === "creating_oa" && r.basic_id && (
                  <div className="hint">ผูก OA แล้ว ({r.basic_id}) รอยืนยันยอดก่อนส่งมอบให้ลูกค้า</div>
                )}
              </td>
              <td>
                {r.status === "creating_oa" && (
                  <button className="primary small" onClick={() => setTarget(r)}>{r.basic_id ? "แก้ LINE OA" : "ผูก LINE OA"}</button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {target && (
        <div className="form">
          <strong>ผูก LINE OA ให้ {target.name}</strong>
          <p className="hint">สร้าง OA ใต้ LINE Provider เดียวกับหน้าร้าน แล้วนำค่าจาก LINE มากรอก ผูกไว้ล่วงหน้าได้ แต่ลูกค้าจะได้ลิงก์ OA ก็ต่อเมื่อยืนยันยอดเงินแล้วเท่านั้น{target.basic_id ? " (กรอกใหม่จะแทนที่ OA เดิม)" : ""}</p>
          <label>Channel ID<input value={channelId} onChange={(e) => setChannelId(e.target.value)} /></label>
          <label>Channel secret<input value={secret} onChange={(e) => setSecret(e.target.value)} /></label>
          <label>Channel access token<input value={token} onChange={(e) => setToken(e.target.value)} /></label>
          <label>LINE ID (เช่น @abc123)<input value={basicId} onChange={(e) => setBasicId(e.target.value)} /></label>
          {formError && <p className="error">{formError}</p>}
          <div className="inline">
            <button className="primary" onClick={attach}>บันทึก (ส่งมอบให้ลูกค้าเมื่อยืนยันยอดแล้ว)</button>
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

type PaymentRow = {
  client_id: string;
  client: string;
  request_code: string | null;
  amount_satang: number;
  status: string;
  created_at: string;
  paid_at: string | null;
  slip_id: string | null;
  owner_linked: boolean;
};

const payLabel: Record<string, string> = { pending: "รอชำระ", verifying: "รอตรวจสลิป", paid: "ชำระแล้ว", failed: "ไม่สำเร็จ", refunded: "คืนเงินแล้ว" };

export function Payments() {
  const [rows, setRows] = useState<PaymentRow[]>([]);
  const [error, setError] = useState("");
  const load = () =>
    api<PaymentRow[]>("/api/platform/payments")
      .then((r) => {
        setRows(r);
        setError("");
      })
      .catch((e) => setError(e instanceof Error ? e.message : "โหลดข้อมูลไม่สำเร็จ"));
  useEffect(() => {
    load();
  }, []);

  const confirm = async (r: PaymentRow) => {
    if (!window.confirm(`ยืนยันว่าได้รับเงิน ${baht(r.amount_satang)} จาก ${r.client} แล้ว?\nตรวจยอดในบัญชีก่อนกดยืนยัน`)) return;
    try {
      await api(`/api/platform/payments/${r.client_id}/confirm`, { method: "POST" });
      setError("");
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "ยืนยันไม่สำเร็จ");
    }
  };

  const rejectSlip = async (r: PaymentRow) => {
    if (!r.slip_id || !window.confirm(`สลิปของ ${r.client} ไม่ตรง? ระบบจะลบรูปและแจ้งลูกค้าให้ส่งใหม่`)) return;
    try {
      const res = await api<{ notified: boolean }>(`/api/platform/slips/${r.slip_id}/reject`, { method: "POST" });
      setError(res.notified ? "" : `ปฏิเสธสลิปแล้ว แต่ ${r.client} ยังไม่ได้ผูก LINE ระบบจึงแจ้งไม่ได้ ต้องบอกลูกค้าเอง`);
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "บันทึกไม่สำเร็จ");
    }
  };

  const waiting = rows.filter((r) => r.status === "pending" || r.status === "verifying").length;
  return (
    <>
      <h1>การชำระเงิน</h1>
      <p className="lead">ลูกค้าสแกน QR โอนเงินและแนบสลิป แล้วไปขั้นสร้าง LINE OA ได้ทันทีโดยไม่ต้องรอ ทีมงานตรวจสลิปกับยอดในแอปธนาคารทีหลัง กด "ยืนยันรับเงิน" (ถ้าไม่ตรงกด "สลิปไม่ตรง" ลูกค้าจะต้องส่งสลิปใหม่)</p>
      {waiting > 0 && <div className="action"><span>มี <strong>{waiting}</strong> รายการที่ยังไม่ยืนยันยอด ตรวจสลิปและยอดในแอปธนาคาร</span></div>}
      {error && <p className="error">{error}</p>}
      <table>
        <thead><tr><th>ลูกค้า</th><th>รหัสคำขอ</th><th>ยอด</th><th>สถานะ</th><th>สร้างเมื่อ</th><th></th></tr></thead>
        <tbody>
          {rows.length === 0 && <tr><td colSpan={6} className="empty">ยังไม่มีรายการชำระเงิน</td></tr>}
          {rows.map((r) => (
            <tr key={`${r.client_id}-${r.created_at}`}>
              <td>
                {r.client}
                {!r.owner_linked && (r.status === "pending" || r.status === "verifying") && (
                  <div className="hint">ยังไม่ผูก LINE ระบบแจ้งลูกค้าทาง LINE ไม่ได้ (ให้ส่งรหัสคำขอ {r.request_code} ในแชท OA หน้าร้าน)</div>
                )}
              </td>
              <td>{r.request_code ?? "-"}</td>
              <td>{baht(r.amount_satang)}</td>
              <td><span className={`chip ${r.status === "paid" ? "ready" : "awaiting_payment"}`}>{payLabel[r.status] ?? r.status}</span></td>
              <td>{new Date(r.created_at).toLocaleString("th-TH")}</td>
              <td className="actions">
                {r.slip_id && <a className="btn small" href={`/api/platform/slips/${r.slip_id}/image`} target="_blank" rel="noreferrer">ดูสลิป</a>}{" "}
                {r.slip_id && <button onClick={() => rejectSlip(r)}>สลิปไม่ตรง</button>}{" "}
                {(r.status === "pending" || r.status === "verifying") && <button className="primary small" onClick={() => confirm(r)}>ยืนยันรับเงิน</button>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="todo">ตอนนี้ทีมงานตรวจสลิปเอง ขั้นต่อไป: ให้ระบบตรวจสลิปอัตโนมัติ (รอเลือกบริการตรวจสลิป) รูปสลิปถูกลบทันทีหลังยืนยันหรือปฏิเสธ</p>
    </>
  );
}

export function PaymentSettings() {
  const [promptpay, setPromptpay] = useState("");
  const [name, setName] = useState("");
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    api<{ promptpay_id: string; account_name: string }>("/api/platform/settings/payment")
      .then((r) => {
        setPromptpay(r.promptpay_id);
        setName(r.account_name);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "โหลดไม่สำเร็จ"));
  }, []);
  const save = async () => {
    setMsg("");
    setError("");
    try {
      await api("/api/platform/settings/payment", { method: "PUT", body: JSON.stringify({ promptpay_id: promptpay, account_name: name }) });
      setMsg("บันทึกแล้ว QR ที่ลูกค้าเห็นจะใช้บัญชีนี้ทันที");
    } catch (e) {
      setError(e instanceof Error ? e.message : "บันทึกไม่สำเร็จ");
    }
  };
  return (
    <>
      <h1>ตั้งค่าบัญชีรับเงิน</h1>
      <p className="lead">บัญชีที่ลูกค้าโอนเข้า ใช้สร้าง QR PromptPay ในหน้าร้าน แก้ได้เองโดยไม่ต้องแก้ไฟล์ตั้งค่า</p>
      <div className="form">
        <label>
          PromptPay (เบอร์มือถือ เช่น 0812345678 หรือเลข 13 หลัก)
          <input value={promptpay} onChange={(e) => setPromptpay(e.target.value)} />
        </label>
        <label>
          ชื่อบัญชี (ไว้เทียบกับสลิป)
          <input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} />
        </label>
        <p className="hint">เบอร์หรือเลขนี้จะแสดงให้ลูกค้าทุกคนเห็นในแอปธนาคารตอนสแกน ควรใช้บัญชีที่ตั้งใจใช้รับเงินของบริษัท</p>
        {error && <p className="error">{error}</p>}
        {msg && <p className="hint">{msg}</p>}
        <div className="inline"><button className="primary" onClick={save}>บันทึก</button></div>
      </div>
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

// ---------- central document library (shared by all clients) ----------

type CentralDoc = { id: string; title: string; url: string; category: string; updated_at: string; used_by: number };

export function CentralDocs() {
  const [rows, setRows] = useState<CentralDoc[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const [editing, setEditing] = useState<CentralDoc | "new" | null>(null);
  const [title, setTitle] = useState("");
  const [url, setUrl] = useState("");
  const [category, setCategory] = useState("");
  const [formError, setFormError] = useState("");

  const load = () =>
    api<CentralDoc[]>("/api/platform/documents")
      .then((r) => {
        setRows(r);
        setError("");
      })
      .catch((e) => setError(e instanceof Error ? e.message : "โหลดข้อมูลไม่สำเร็จ"))
      .finally(() => setLoaded(true));
  useEffect(() => {
    load();
  }, []);

  const open = (d: CentralDoc | "new") => {
    setEditing(d);
    setFormError("");
    setTitle(d === "new" ? "" : d.title);
    setUrl(d === "new" ? "" : d.url);
    setCategory(d === "new" ? "" : d.category);
  };

  const save = async () => {
    if (!editing) return;
    setFormError("");
    try {
      if (editing === "new") {
        await api("/api/platform/documents", { method: "POST", body: JSON.stringify({ title, url, category }) });
      } else {
        await api(`/api/platform/documents/${editing.id}`, { method: "PUT", body: JSON.stringify({ title, url, category }) });
      }
      setEditing(null);
      load();
    } catch (e) {
      setFormError(e instanceof Error ? e.message : "บันทึกไม่สำเร็จ");
    }
  };

  const remove = async (d: CentralDoc) => {
    const warn = d.used_by > 0 ? ` เอกสารนี้ถูกดึงไปใช้ใน ${d.used_by} ทีม จะหายจากคลังของทีมเหล่านั้นด้วย` : "";
    if (!window.confirm(`ลบ "${d.title}" ออกจากคลังกลาง?${warn}`)) return;
    try {
      await api(`/api/platform/documents/${d.id}`, { method: "DELETE" });
      load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "ลบไม่สำเร็จ");
    }
  };

  return (
    <>
      <h1>คลังเอกสารกลาง</h1>
      <p className="lead">
        เอกสารมาตรฐานของบริษัท เจ้าของทีมกด "ดึงเข้าคลังทีม" ไปใช้ได้ แก้ไขที่นี่แล้วทุกทีมที่ดึงไปเห็นฉบับใหม่ทันที
        เจ้าของทีมลบต้นฉบับไม่ได้ ทำได้แค่เอาออกจากคลังของทีมตัวเอง
      </p>
      {error && <p className="todo">{error}</p>}
      <div className="inline"><button className="primary" onClick={() => open("new")}>+ เพิ่มเอกสารกลาง</button></div>

      {editing && (
        <div className="form">
          <strong>{editing === "new" ? "เพิ่มเอกสารกลาง" : "แก้เอกสารกลาง"}</strong>
          <label>ชื่อเอกสาร<input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} /></label>
          <label>ลิงก์ (ขึ้นต้นด้วย https://)<input value={url} onChange={(e) => setUrl(e.target.value)} maxLength={2000} /></label>
          <label>หมวด (ไม่บังคับ)<input value={category} onChange={(e) => setCategory(e.target.value)} maxLength={50} /></label>
          {formError && <p className="error">{formError}</p>}
          <div className="inline">
            <button className="primary" disabled={!title.trim() || !url.trim()} onClick={save}>บันทึก</button>
            <button onClick={() => setEditing(null)}>ยกเลิก</button>
          </div>
        </div>
      )}

      <table>
        <thead><tr><th>ชื่อเอกสาร</th><th>หมวด</th><th>ทีมที่ดึงไปใช้</th><th></th></tr></thead>
        <tbody>
          {loaded && rows.length === 0 && <tr><td colSpan={4} className="empty">ยังไม่มีเอกสารกลาง</td></tr>}
          {rows.map((d) => (
            <tr key={d.id}>
              <td><a href={d.url} target="_blank" rel="noopener noreferrer">{d.title}</a></td>
              <td>{d.category || "-"}</td>
              <td>{d.used_by}</td>
              <td className="actions">
                <button onClick={() => open(d)}>แก้ไข</button> <button onClick={() => remove(d)}>ลบ</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
