import { useEffect, useState } from "react";
import { api, baht } from "../api";
import { Icon } from "../icons";
import { requestSteps, statusLabel } from "../labels";
import { Help } from "../Help";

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
  has_owner: boolean;
};

// A team made by staff has no owner: staff make a code, the person sends it to the team's OA.
function OwnerCode({ row, transfer = false }: { row: Row; transfer?: boolean }) {
  const [code, setCode] = useState("");
  const [err, setErr] = useState("");
  if (row.has_owner && !transfer) return null;
  const make = async () => {
    if (row.has_owner && !window.confirm("โอนสิทธิ์เจ้าของทีม? เจ้าของคนเดิมจะเสียสิทธิ์ทันทีที่คนใหม่ส่งรหัส")) return;
    setErr("");
    try {
      const r = await api<{ code: string }>(`/api/platform/clients/${row.id}/owner-code`, { method: "POST" });
      setCode(r.code);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "สร้างรหัสไม่สำเร็จ");
    }
  };
  return (
    <div>
      {row.has_owner ? <span>มีแล้ว</span> : <span className="chip awaiting_payment">ยังไม่มีเจ้าของทีม</span>}{" "}
      {code ? (
        <div className="hint">ให้ผู้ใช้ส่งรหัส <strong>{code}</strong> ใน LINE OA เลขาของทีมนี้ (ใช้ได้ 24 ชม.) แล้วเขาจะเป็นเจ้าของทีม</div>
      ) : (
        <button className="small" onClick={make}>{row.has_owner ? "โอนสิทธิ์เจ้าของ" : "สร้างรหัสเจ้าของทีม"}</button>
      )}
      {err && <div className="error">{err}</div>}
    </div>
  );
}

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

  const rebuildMenu = async (r: Row) => {
    setNotice("");
    try {
      await api(`/api/platform/clients/${r.id}/richmenu`, { method: "POST" });
      setNotice(`สร้างเมนู (Rich menu) ให้ OA ของ ${r.name} แล้ว ลูกค้าอาจต้องปิด-เปิดแชตเพื่อเห็นเมนูใหม่`);
    } catch (e) {
      setNotice(e instanceof Error ? e.message : "สร้างเมนูไม่สำเร็จ");
    }
  };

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
      <Help>คำขอจากหน้าร้านเรียงตามขั้นตอน ชำระเงินแล้วไปต่อเองโดยไม่ต้องอนุมัติ คนเข้ามาจัดการเฉพาะเคสพิเศษและตอนผูก LINE OA</Help>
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
                {r.basic_id && (r.status === "creating_oa" || r.status === "ready") && (
                  <button className="small" onClick={() => rebuildMenu(r)}>สร้างเมนูใหม่</button>
                )}
                {r.basic_id && <OwnerCode row={r} />}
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
  const { rows, error, load } = useRows("/api/platform/clients");
  const ended = useRows("/api/platform/clients?ended=1");
  const reopen = async (r: Row) => {
    if (!window.confirm(`เปิดบริการของทีม "${r.name}" อีกครั้ง?`)) return;
    try {
      await api(`/api/platform/clients/${r.id}/reopen`, { method: "POST" });
      await Promise.all([load(), ended.load()]);
    } catch (e) {
      window.alert(e instanceof Error ? e.message : "เปิดบริการไม่สำเร็จ");
    }
  };
  const end = async (r: Row) => {
    if (!window.confirm(`ยุติบริการของทีม "${r.name}"? สมาชิกจะใช้เลขาและเข้าเว็บไม่ได้ (ข้อมูลยังเก็บไว้) และต้องไปลบ LINE OA ใน LINE Official Account Manager เอง`)) return;
    try {
      await api(`/api/platform/clients/${r.id}/end`, { method: "POST" });
      await Promise.all([load(), ended.load()]);
    } catch (e) {
      window.alert(e instanceof Error ? e.message : "ยุติบริการไม่สำเร็จ");
    }
  };
  return (
    <>
      <h1>ลูกค้า</h1>
      <p className="lead">ลูกค้าที่ใช้งานอยู่ และ LINE OA เลขาของแต่ละราย</p>
      {error && <p className="todo">{error}</p>}
      <table>
        <thead><tr><th>ลูกค้า</th><th>แพ็กเกจ</th><th>LINE OA เลขา</th><th>เจ้าของทีม</th><th></th></tr></thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id}><td>{r.name}</td><td>{r.package ?? "-"}</td><td>{r.basic_id ?? "-"}</td><td><OwnerCode row={r} transfer /></td><td className="actions"><button className="small" onClick={() => end(r)}>ยุติบริการ</button></td></tr>
          ))}
        </tbody>
      </table>
      {ended.rows.length > 0 && (
        <>
          <h2>ยุติบริการแล้ว</h2>
          <table>
            <thead><tr><th>ลูกค้า</th><th>แพ็กเกจ</th><th>LINE OA เลขา</th><th></th></tr></thead>
            <tbody>
              {ended.rows.map((r) => (
                <tr key={r.id}><td>{r.name}</td><td>{r.package ?? "-"}</td><td>{r.basic_id ?? "-"}</td><td className="actions"><button className="small" onClick={() => reopen(r)}>เปิดบริการอีกครั้ง</button></td></tr>
              ))}
            </tbody>
          </table>
        </>
      )}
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
      <Help>ลูกค้าสแกน QR โอนเงินและแนบสลิป แล้วไปขั้นสร้าง LINE OA ได้ทันทีโดยไม่ต้องรอ ทีมงานตรวจสลิปกับยอดในแอปธนาคารทีหลัง กด "ยืนยันรับเงิน" (ถ้าไม่ตรงกด "สลิปไม่ตรง" ลูกค้าจะต้องส่งสลิปใหม่)</Help>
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
      <Help label="เรื่องการตรวจสลิป">ตอนนี้ทีมงานตรวจสลิปเอง ขั้นต่อไป: ให้ระบบตรวจสลิปอัตโนมัติ (รอเลือกบริการตรวจสลิป) รูปสลิปถูกลบทันทีหลังยืนยันหรือปฏิเสธ</Help>
    </>
  );
}

// Link a LINE group so new requests, slips and messages are announced there.
function NotifyGroup() {
  const [count, setCount] = useState<number | null>(null);
  const [code, setCode] = useState("");
  const [err, setErr] = useState("");
  const loadCount = () =>
    api<{ count: number }>("/api/platform/notify-groups").then((r) => setCount(r.count)).catch(() => setCount(null));
  useEffect(() => {
    loadCount();
  }, []);
  const make = async () => {
    setErr("");
    try {
      const r = await api<{ code: string }>("/api/platform/notify-code", { method: "POST" });
      setCode(r.code);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "สร้างรหัสไม่สำเร็จ");
    }
  };
  const clear = async () => {
    if (!window.confirm("เลิกส่งแจ้งเตือนเข้ากลุ่ม LINE ทุกกลุ่ม?")) return;
    await api("/api/platform/notify-groups", { method: "DELETE" });
    setCode("");
    loadCount();
  };
  return (
    <div className="form">
      <h2>แจ้งเตือนทีมงานทางกลุ่ม LINE</h2>
      <p className="hint">
        เมื่อมีคำขอใช้บริการ สลิป หรือข้อความถึงทีมงานใหม่ ระบบจะแจ้งในกลุ่ม LINE ของทีมงาน ไม่ต้องเปิดเว็บค้างไว้
        {count !== null && <> · ตอนนี้เชื่อมแล้ว <strong>{count}</strong> กลุ่ม</>}
      </p>
      <ol className="how">
        <li>สร้างกลุ่ม LINE ของทีมงาน แล้วเชิญ LINE ร้าน (OA แรก) เข้ากลุ่ม</li>
        <li>กด "สร้างรหัสเชื่อมกลุ่ม" ด้านล่าง</li>
        <li>พิมพ์ <strong>เชื่อมกลุ่ม</strong> ตามด้วยรหัส ในกลุ่มนั้น เช่น เชื่อมกลุ่ม ABCD2345</li>
      </ol>
      {code ? (
        <p className="hint">พิมพ์ในกลุ่ม: <strong>เชื่อมกลุ่ม {code}</strong> (ใช้ได้ครั้งเดียว ภายใน 30 นาที)</p>
      ) : (
        <div className="inline"><button className="primary" onClick={make}>สร้างรหัสเชื่อมกลุ่ม</button></div>
      )}
      {count ? <div className="inline"><button onClick={clear}>เลิกแจ้งเตือนเข้ากลุ่ม</button></div> : null}
      {err && <p className="error">{err}</p>}
    </div>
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
      <h1>ตั้งค่า</h1>
      <Help>บัญชีที่ลูกค้าโอนเข้า ใช้สร้าง QR PromptPay ในหน้าร้าน แก้ได้เองโดยไม่ต้องแก้ไฟล์ตั้งค่า</Help>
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
      <NotifyGroup />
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
      <Help>
        ข้อความที่ผู้ใช้ส่งผ่านปุ่ม "ติดต่อทีมงาน" ใน LINE ตอบกลับได้หลายรอบจากที่นี่ ระบบจะส่งไปที่แชต LINE ของเขา
        เรื่องจะเปิดค้างไว้จนกว่าจะกดปิดเรื่อง หรือปิดเองเมื่อทีมงานตอบแล้วผู้ใช้เงียบเกิน 15 นาที
      </Help>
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
      <Help>
        เอกสารมาตรฐานของบริษัท เจ้าของทีมกด "ดึงเข้าคลังทีม" ไปใช้ได้ แก้ไขที่นี่แล้วทุกทีมที่ดึงไปเห็นฉบับใหม่ทันที
        เจ้าของทีมลบต้นฉบับไม่ได้ ทำได้แค่เอาออกจากคลังของทีมตัวเอง
      </Help>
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

// ---------- history: who did what and when (read only) ----------

type Activity = { id: number; at: string; actor: string; who: string; action: string; target: string; client: string };

const actorLabel: Record<string, string> = {
  platform_admin: "ทีมงาน",
  client_admin: "เจ้าของทีม",
  requester: "ผู้ขอใช้บริการ",
  system: "ระบบ",
  payment: "ระบบชำระเงิน",
};

const actionLabel: Record<string, string> = {
  login: "เข้าสู่ระบบ",
  request_created: "ส่งคำขอใช้บริการ",
  slip_submitted: "แนบสลิป",
  slip_rejected: "ปฏิเสธสลิป (สลิปไม่ตรง)",
  payment_confirmed: "ยืนยันรับเงิน",
  payment_confirmed_manual: "ยืนยันรับเงินด้วยมือ",
  oa_attached: "ผูก LINE OA",
  richmenu_installed: "สร้างเมนู (Rich menu) ให้ OA เลขา",
  oa_delivered: "ส่งมอบ OA ให้ลูกค้า",
  support_closed: "ปิดเรื่องข้อความถึงทีมงาน",
  support_auto_closed: "ระบบปิดเรื่องที่ไม่มีความเคลื่อนไหว",
  payment_settings_changed: "เปลี่ยนบัญชีรับเงิน",
  central_doc_created: "เพิ่มเอกสารกลาง",
  central_doc_updated: "แก้เอกสารกลาง",
  central_doc_deleted: "ลบเอกสารกลาง",
  client_login: "เข้าเว็บ (ลิงก์จาก LINE)",
  doc_added: "เพิ่มเอกสารในคลังทีม",
  doc_imported: "ดึงเอกสารจากคลังกลาง",
  doc_removed: "เอาเอกสารออกจากคลังทีม",
  qa_created: "เพิ่ม Q&A",
  qa_updated: "แก้ Q&A",
  qa_deleted: "ลบ Q&A",
  qa_from_unanswered: "เปลี่ยนคำถามที่ตอบไม่ได้เป็น Q&A",
  menu_created: "เพิ่มรายการ",
  menu_updated: "แก้รายการ",
  menu_deleted: "ลบรายการ",
  application_status: "เปลี่ยนสถานะใบสมัคร",
  appointment_created: "สร้างนัดหมาย",
  appointment_deleted: "ลบนัดหมาย",
  emp_viewed: "เปิดการ์ดพนักงานใน LINE",
  emp_list: "เปิดรายชื่อพนักงานใน LINE",
  emp_viewer_approved: "อนุมัติผู้ดูข้อมูลพนักงาน",
  emp_viewer_blocked: "ปิดสิทธิ์ผู้ดูข้อมูลพนักงาน",
  emp_viewer_removed: "ลบผู้ดูข้อมูลพนักงาน",
  empinfo_oa_attached: "ผูก LINE OA ข้อมูลพนักงาน",
};

const memberStatusLabel: Record<string, string> = { active: "เปิดใช้งานสมาชิก", disabled: "ปิดสมาชิก" };
const menuTableLabel: Record<string, string> = { sales_campaigns: "แคมเปญ", training_items: "Training" };
const appTypeLabel: Record<string, string> = {
  agent_exam: "สมัครสอบตัวแทน",
  fa_prime: "FA Prime",
  fa_standard: "FA Standard",
  ic_course: "เรียน IC license",
  ic_exam: "สอบ IC license",
};
const appStatusLabel: Record<string, string> = { received: "รับเรื่อง", reviewing: "กำลังตรวจ", approved: "ผ่าน", rejected: "ไม่ผ่าน" };

function describeAction(a: Activity): string {
  if (a.action.startsWith("member_")) return memberStatusLabel[a.action.slice(7)] ?? `สมาชิก: ${a.action.slice(7)}`;
  return actionLabel[a.action] ?? a.action;
}

// The target is a short machine value; turn the ones we know into words and show the rest as is.
function describeTarget(a: Activity): string {
  const i = a.target.indexOf(":");
  if (a.action.startsWith("menu_") && i > 0) {
    const table = a.target.slice(0, i);
    return `${menuTableLabel[table] ?? table}: ${a.target.slice(i + 1)}`;
  }
  if (a.action === "application_status" && i > 0) {
    const kind = a.target.slice(0, i);
    return `${appTypeLabel[kind] ?? kind} → ${appStatusLabel[a.target.slice(i + 1)] ?? a.target.slice(i + 1)}`;
  }
  if (a.action === "login") return a.who;
  // ids and fixed words say little to a reader
  if (/^[0-9a-f-]{36}$/i.test(a.target) || a.target === "settings" || a.target === "promptpay") return "";
  return a.target;
}

const whenTh = (iso: string) => new Date(iso).toLocaleString("th-TH", { timeZone: "Asia/Bangkok" });
const PAGE = 50;

export function History() {
  const [rows, setRows] = useState<Activity[]>([]);
  const [clients, setClients] = useState<{ id: string; name: string }[]>([]);
  const [clientId, setClientId] = useState("");
  const [actor, setActor] = useState("");
  const [error, setError] = useState("");
  const [more, setMore] = useState(false);
  const [loaded, setLoaded] = useState(false);

  const query = (before?: number) => {
    const q = new URLSearchParams({ limit: String(PAGE) });
    if (clientId) q.set("client_id", clientId);
    if (actor) q.set("actor", actor);
    if (before) q.set("before", String(before));
    return api<Activity[]>(`/api/platform/activity?${q}`);
  };

  const reload = () =>
    query()
      .then((r) => {
        setRows(r);
        setMore(r.length === PAGE);
        setError("");
      })
      .catch((e) => setError(e instanceof Error ? e.message : "โหลดข้อมูลไม่สำเร็จ"))
      .finally(() => setLoaded(true));

  const loadMore = () =>
    query(rows[rows.length - 1]?.id)
      .then((r) => {
        setRows((prev) => [...prev, ...r]);
        setMore(r.length === PAGE);
      })
      .catch((e) => setError(e instanceof Error ? e.message : "โหลดข้อมูลไม่สำเร็จ"));

  useEffect(() => {
    api<{ id: string; name: string }[]>("/api/platform/clients")
      .then(setClients)
      .catch(() => undefined);
  }, []);
  useEffect(() => {
    reload();
  }, [clientId, actor]);

  return (
    <>
      <h1>ประวัติการดำเนินการ</h1>
      <Help>ใครทำอะไรเมื่อไร ดูย้อนหลังได้ เป็นหน้าอ่านอย่างเดียว แก้หรือลบไม่ได้ รายการใหม่อยู่บนสุด (เวลาไทย)</Help>
      {error && <p className="error">{error}</p>}
      <div className="inline">
        <label>
          ทีม/ลูกค้า
          <select value={clientId} onChange={(e) => setClientId(e.target.value)}>
            <option value="">ทั้งหมด</option>
            {clients.map((c) => (
              <option key={c.id} value={c.id}>{c.name}</option>
            ))}
          </select>
        </label>
        <label>
          ผู้ทำ
          <select value={actor} onChange={(e) => setActor(e.target.value)}>
            <option value="">ทุกคน</option>
            {Object.entries(actorLabel).map(([k, v]) => (
              <option key={k} value={k}>{v}</option>
            ))}
          </select>
        </label>
        <button onClick={reload}>รีเฟรช</button>
      </div>
      <table>
        <thead><tr><th>เวลา</th><th>ผู้ทำ</th><th>การกระทำ</th><th>รายละเอียด</th><th>ทีม/ลูกค้า</th></tr></thead>
        <tbody>
          {loaded && rows.length === 0 && <tr><td colSpan={5} className="empty">ยังไม่มีประวัติ</td></tr>}
          {rows.map((a) => (
            <tr key={a.id}>
              <td>{whenTh(a.at)}</td>
              <td>{actorLabel[a.actor] ?? a.actor}</td>
              <td>{describeAction(a)}</td>
              <td>{describeTarget(a) || "-"}</td>
              <td>{a.client || "-"}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {more && <div className="inline"><button onClick={loadMore}>ดูรายการเก่ากว่านี้</button></div>}
    </>
  );
}
