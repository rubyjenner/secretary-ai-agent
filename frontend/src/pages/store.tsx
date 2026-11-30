import { useEffect, useState } from "react";
import { api, baht } from "../api";
import { Icon } from "../icons";
import { requestSteps, statusLabel } from "../labels";

type Pkg = { id: string; name: string; description: string; price_satang: number; max_members: number | null };
type Created = { id: string; request_code: string; status: string; amount_satang: number };
type Tracked = { name: string; status: string; package: string | null; amount_satang: number; basic_id: string | null };

const steps = ["เลือกแพ็กเกจ", "กรอกข้อมูล", "ชำระเงิน", "รับ LINE OA เลขา"];

// What the customer should do (or wait for) at each status.
function nextStep(t: Tracked, code: string): { title: string; body: string; link?: { href: string; label: string } } {
  switch (t.status) {
    case "awaiting_payment":
      return {
        title: "ขั้นต่อไป: ชำระเงิน",
        body: `ยอดชำระ ${baht(t.amount_satang)} ช่องทางชำระเงินกำลังเตรียม เมื่อพร้อมจะแจ้งใน LINE ที่คุณส่งรหัส ${code} ไว้`,
      };
    case "paid":
    case "creating_oa":
      return {
        title: "ขั้นต่อไป: รอทีมงานสร้าง LINE OA เลขาให้",
        body: "ได้รับการชำระเงินแล้ว ทีมงานกำลังตั้งค่า LINE OA เลขาของคุณ เสร็จแล้วจะแจ้งใน LINE ที่คุณส่งรหัสคำขอไว้ ไม่ต้องทำอะไรเพิ่ม",
      };
    case "ready":
      return {
        title: "LINE OA เลขาของคุณพร้อมแล้ว",
        body: "เพิ่มเพื่อน LINE OA เลขาของคุณแล้วเริ่มใช้งานได้เลย (การเชิญสมาชิกในทีมยังอยู่ระหว่างพัฒนา)",
        link: t.basic_id ? { href: `https://line.me/R/ti/p/${t.basic_id}`, label: `เพิ่มเพื่อน ${t.basic_id}` } : undefined,
      };
    default:
      return { title: "รับเรื่องแล้ว", body: "ทีมงานได้รับคำขอของคุณแล้ว" };
  }
}

function Progress({ status }: { status: string }) {
  const idx = Math.max(0, requestSteps.findIndex((s) => s.key === status));
  return (
    <ol className="progress">
      {requestSteps.map((s, i) => (
        <li key={s.key} className={i < idx ? "done" : i === idx ? "current" : ""}>
          <span className="dot">{i < idx ? <Icon name="check" size={14} /> : i + 1}</span>
          <span>{s.label}</span>
        </li>
      ))}
    </ol>
  );
}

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

  // 0-1: choosing / filling in, 2: waiting for payment, 3: paid and waiting for the OA, 4: all done
  const stepIdx = !created ? 0 : tracked?.status === "ready" ? 4 : tracked?.status === "awaiting_payment" ? 2 : 3;

  return (
    <div className="store">
      <div className="hero">
        <h1>ขอใช้บริการเลขา AI</h1>
        <p className="lead">เลือกแพ็กเกจ กรอกข้อมูล ชำระเงิน แล้วรับ LINE OA เลขาเป็นของทีมคุณเอง</p>
        <ol className="steps">
          {steps.map((label, i) => (
            <li key={label} className={i < stepIdx ? "done" : i === stepIdx ? "current" : ""}>
              {label}
            </li>
          ))}
        </ol>
      </div>

      {loadError && <p className="todo">{loadError}</p>}

      {!created && (
        <>
          <h2>1. เลือกแพ็กเกจ</h2>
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

          <h2>2. กรอกข้อมูล</h2>
          <div className="form wide">
            <div className="grid2">
              <label>ชื่อทีมหรือธุรกิจ<input value={name} onChange={(e) => setName(e.target.value)} /></label>
              <label>ชื่อผู้ขอใช้บริการ<input value={ownerName} onChange={(e) => setOwnerName(e.target.value)} /></label>
              <label>อีเมล<input type="email" value={ownerEmail} onChange={(e) => setOwnerEmail(e.target.value)} /></label>
              <label>จำนวนสมาชิกโดยประมาณ<input type="number" min={1} value={members} onChange={(e) => setMembers(e.target.value)} /></label>
            </div>
            <label className="check">
              <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} />
              <span>ยินยอมให้เก็บและใช้ข้อมูลตามนโยบายความเป็นส่วนตัว (PDPA) <small className="hint">ข้อความร่าง รอฝ่ายที่ดูแลยืนยัน</small></span>
            </label>
            {submitError && <p className="error">{submitError}</p>}
            <button className="primary" onClick={submit} disabled={!consent || !pkgId}>ส่งคำขอ</button>
          </div>
        </>
      )}

      {created && (
        <div className="card">
          <h2>3. ชำระเงิน</h2>
          <p className="hint">รหัสคำขอของคุณ (เก็บไว้ติดตามสถานะ)</p>
          <p className="code">{created.request_code}</p>
          <p>ยอดชำระ {baht(created.amount_satang)} · ส่งรหัสนี้ใน LINE OA ตัวแรกเพื่อติดตามสถานะได้เลย</p>
          {tracked?.status === "awaiting_payment" && (
            <button onClick={simulatePay}>จำลองชำระเงิน (ใช้ตอนพัฒนาเท่านั้น)</button>
          )}
        </div>
      )}

      <h2>ติดตามสถานะ</h2>
      <div className="card">
        <div className="inline">
          <input placeholder="รหัสคำขอ 6 ตัวอักษร" value={code} maxLength={6} onChange={(e) => setCode(e.target.value)} />
          <button className="primary" onClick={() => track(code)} disabled={code.trim().length !== 6}>ตรวจสถานะ</button>
        </div>
        {trackError && <p className="error">{trackError}</p>}
        {tracked && (
          <div className="tracked">
            <p className="statusline">
              <strong>{tracked.name}</strong> <span className={`chip ${tracked.status}`}>{statusLabel(tracked.status)}</span>
            </p>
            <Progress status={tracked.status} />
            {(() => {
              const n = nextStep(tracked, code.trim().toUpperCase());
              return (
                <div className="next">
                  <strong>{n.title}</strong>
                  <p>{n.body}</p>
                  {n.link && <a className="btn" href={n.link.href} target="_blank" rel="noreferrer">{n.link.label}</a>}
                </div>
              );
            })()}
          </div>
        )}
      </div>
    </div>
  );
}