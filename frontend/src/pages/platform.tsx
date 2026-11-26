import { useEffect, useState } from "react";
import { api, baht } from "../api";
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
          {rows.map((r) => (
            <tr key={r.id}>
              <td>{r.name}</td>
              <td>{r.owner ?? "-"}</td>
              <td>{r.package ?? "-"}</td>
              <td>{r.members ?? "-"}</td>
              <td><span className={`chip ${r.status}`}>{statusLabel(r.status)}</span></td>
              <td>{r.status === "creating_oa" && <button onClick={() => setTarget(r)}>ผูก LINE OA</button>}</td>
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
