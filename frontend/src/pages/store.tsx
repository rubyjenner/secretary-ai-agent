import { useEffect, useState } from "react";
import { api, baht } from "../api";
import { statusLabel } from "../labels";

type Pkg = { id: string; name: string; description: string; price_satang: number; max_members: number | null };
type Created = { id: string; request_code: string; status: string; amount_satang: number };
type Tracked = { name: string; status: string; package: string | null; amount_satang: number; basic_id: string | null };

export function Store() {
  const [packages, setPackages] = useState<Pkg[]>([]);
  const [loadError, setLoadError] = useState("");

  const [name, setName] = useState("");
  const [ownerName, setOwnerName] = useState("");
  const [ownerEmail, setOwnerEmail] = useState("");
  const [members, setMembers] = useState("5");
  const [pkgId, setPkgId] = useState("");
  const [consent, setConsent] = useState(false);
  const [submitError, setSubmitError] = useState("");
  const [created, setCreated] = useState<Created | null>(null);

  const [code, setCode] = useState("");
  const [tracked, setTracked] = useState<Tracked | null>(null);
  const [trackError, setTrackError] = useState("");

  useEffect(() => {
    api<Pkg[]>("/api/public/packages")
      .then((p) => {
        setPackages(p);
        if (p.length > 0) setPkgId(p[0].id);
      })
      .catch(() => setLoadError("เชื่อมต่อ backend ไม่ได้ ตรวจสอบว่า docker compose รันอยู่"));
  }, []);

  const track = async (c: string) => {
    setTrackError("");
    try {
      setTracked(await api<Tracked>(`/api/public/requests/${c.trim().toUpperCase()}`));
    } catch {
      setTracked(null);
      setTrackError("ไม่พบรหัสคำขอนี้");
    }
  };

  const submit = async () => {
    setSubmitError("");
    try {
      const res = await api<Created>("/api/public/requests", {
        method: "POST",
        body: JSON.stringify({
          name,
          owner_name: ownerName,
          owner_email: ownerEmail,
          expected_members: Number(members) || 1,
          package_id: pkgId,
          consent,
        }),
      });
      setCreated(res);
      setCode(res.request_code);
      await track(res.request_code);
    } catch (e) {
      setSubmitError(e instanceof Error ? e.message : "ส่งคำขอไม่สำเร็จ");
    }
  };

  // Dev only: stands in for the payment gateway until one is chosen.
  const simulatePay = async () => {
    if (!created) return;
    await api(`/api/dev/requests/${created.request_code}/pay`, { method: "POST" });
    await track(created.request_code);
  };

  return (
    <>
      <h1>ขอใช้บริการเลขา AI</h1>
      <p className="lead">เลือกแพ็กเกจ กรอกข้อมูล ชำระเงิน แล้วรับ LINE OA เลขาเป็นของทีมคุณเอง</p>

      {loadError && <p className="todo">{loadError}</p>}

      <div className="packages">
        {packages.map((p) => (
          <label key={p.id} className={`pkg ${p.id === pkgId ? "on" : ""}`}>
            <input type="radio" name="pkg" checked={p.id === pkgId} onChange={() => setPkgId(p.id)} />
            <strong>{p.name}</strong>
            <span className="price">{baht(p.price_satang)}</span>
            <small>{p.max_members ? `สูงสุด ${p.max_members} คน` : "ไม่จำกัดจำนวนคน"}</small>
            <small>{p.description}</small>
          </label>
        ))}
      </div>

      {!created && (
        <div className="form">
          <label>ชื่อทีมหรือธุรกิจ<input value={name} onChange={(e) => setName(e.target.value)} /></label>
          <label>ชื่อผู้ขอใช้บริการ<input value={ownerName} onChange={(e) => setOwnerName(e.target.value)} /></label>
          <label>อีเมล<input type="email" value={ownerEmail} onChange={(e) => setOwnerEmail(e.target.value)} /></label>
          <label>จำนวนสมาชิกโดยประมาณ<input type="number" min={1} value={members} onChange={(e) => setMembers(e.target.value)} /></label>
          <label className="check">
            <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} />
            ยินยอมให้เก็บและใช้ข้อมูลตามนโยบายความเป็นส่วนตัว (PDPA) ข้อความร่าง รอฝ่ายที่ดูแลยืนยัน
          </label>
          {submitError && <p className="error">{submitError}</p>}
          <button className="primary" onClick={submit} disabled={!consent || !pkgId}>ส่งคำขอ</button>
        </div>
      )}

      {created && (
        <div className="result">
          <p>รหัสคำขอของคุณ</p>
          <p className="code">{created.request_code}</p>
          <p>ยอดชำระ {baht(created.amount_satang)} ส่งรหัสนี้ใน LINE OA ตัวแรกเพื่อติดตามสถานะ</p>
          {tracked?.status === "awaiting_payment" && (
            <button onClick={simulatePay}>จำลองชำระเงิน (ใช้ตอนพัฒนาเท่านั้น)</button>
          )}
        </div>
      )}

      <h2>ติดตามสถานะ</h2>
      <div className="inline">
        <input placeholder="รหัสคำขอ 6 ตัวอักษร" value={code} maxLength={6} onChange={(e) => setCode(e.target.value)} />
        <button onClick={() => track(code)}>ตรวจสถานะ</button>
      </div>
      {trackError && <p className="error">{trackError}</p>}
      {tracked && (
        <p className="statusline">
          {tracked.name}: <span className={`chip ${tracked.status}`}>{statusLabel(tracked.status)}</span>
          {tracked.basic_id ? ` LINE OA เลขา: ${tracked.basic_id}` : ""}
        </p>
      )}
    </>
  );
}
