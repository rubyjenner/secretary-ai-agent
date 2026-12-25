import { useEffect, useState } from "react";
import QRCode from "qrcode";
import { api, baht } from "../api";
import { Icon } from "../icons";
import { requestSteps, statusLabel } from "../labels";
import { t } from "../i18n";

type Pkg = { id: string; name: string; description: string; price_satang: number; max_members: number | null };
type Created = { id: string; request_code: string; status: string; amount_satang: number };
type Tracked = { name: string; status: string; package: string | null; amount_satang: number; basic_id: string | null; slip_pending?: boolean; payment_status?: string };

const stepKeys = ["เลือกแพ็กเกจ", "กรอกข้อมูล", "ชำระเงิน", "รับ LINE OA เลขา"];

// The customer still has to pay (first time, or again after the team rejected a slip).
const needsPay = (tr: Tracked) => tr.payment_status === "pending" && ["awaiting_payment", "creating_oa", "ready"].includes(tr.status);

// What the customer should do (or wait for) at each status.
function nextStep(tr: Tracked, code: string): { title: string; body: string; link?: { href: string; label: string } } {
  switch (tr.status) {
    case "awaiting_payment":
      return {
        title: t("ขั้นต่อไป: ชำระเงิน"),
        body: t("ยอดชำระ {0} สแกน QR ด้านบนเพื่อจ่าย (ถ้ายังไม่เห็น QR ช่องทางชำระเงินกำลังเตรียม จะแจ้งใน LINE ที่คุณส่งรหัส {1} ไว้)", baht(tr.amount_satang), code),
      };
    case "paid":
    case "creating_oa":
      if (tr.payment_status === "pending") {
        return {
          title: t("สลิปยังไม่ผ่านการตรวจสอบ กรุณาส่งสลิปใหม่"),
          body: t("ทีมงานตรวจสลิปแล้วยังไม่ตรงกับยอดหรือบัญชี ตรวจสอบแล้วแนบสลิปใหม่ด้านบน ทีมงานตั้งค่า LINE OA ให้ต่อไปได้ระหว่างนี้"),
        };
      }
      return {
        title: t("ขั้นต่อไป: รอทีมงานสร้าง LINE OA เลขาให้"),
        body:
          tr.payment_status === "verifying"
            ? t("ได้รับสลิปแล้ว ทีมงานกำลังตรวจสอบยอดและตั้งค่า LINE OA เลขาของคุณไปพร้อมกัน เสร็จแล้วจะแจ้งใน LINE ที่คุณส่งรหัสคำขอไว้ ไม่ต้องทำอะไรเพิ่ม")
            : t("ได้รับการชำระเงินแล้ว ทีมงานกำลังตั้งค่า LINE OA เลขาของคุณ เสร็จแล้วจะแจ้งใน LINE ที่คุณส่งรหัสคำขอไว้ ไม่ต้องทำอะไรเพิ่ม"),
      };
    case "ready":
      return {
        title: t("LINE OA เลขาของคุณพร้อมแล้ว"),
        body:
          tr.payment_status === "pending"
            ? t("LINE OA พร้อมใช้งานแล้ว แต่สลิปของคุณยังไม่ผ่านการตรวจสอบ กรุณาส่งสลิปใหม่ด้านบน")
            : t("เพิ่มเพื่อน LINE OA เลขาของคุณแล้วเริ่มใช้งานได้เลย"),
        link: tr.basic_id ? { href: `https://line.me/R/ti/p/${tr.basic_id}`, label: t("เพิ่มเพื่อน {0}", tr.basic_id) } : undefined,
      };
    default:
      return { title: t("รับเรื่องแล้ว"), body: t("ทีมงานได้รับคำขอของคุณแล้ว") };
  }
}

// Shows the PromptPay QR for a request that is waiting for payment. Renders nothing when the
// team has not set up PromptPay yet (the backend then answers 404).
function PayQR({ code, amount }: { code: string; amount: number }) {
  const [img, setImg] = useState("");
  const [unavailable, setUnavailable] = useState(false);
  useEffect(() => {
    let alive = true;
    api<{ payload: string }>(`/api/public/requests/${code}/payment`)
      .then((r) => QRCode.toDataURL(r.payload, { margin: 1, width: 280, errorCorrectionLevel: "M" }))
      .then((u) => alive && setImg(u))
      .catch(() => alive && setUnavailable(true));
    return () => {
      alive = false;
    };
  }, [code]);
  if (unavailable) return null;
  return (
    <div className="payqr">
      {img ? <img src={img} alt={t("QR PromptPay ยอด {0}", baht(amount))} width={280} height={280} /> : <p className="hint">{t("กำลังสร้าง QR...")}</p>}
      <div>
        <strong>{t("สแกนจ่ายด้วยแอปธนาคาร")}</strong>
        <p>{t("ยอด")}{" "}{baht(amount)}{" "}{t("(ยอดถูกใส่ใน QR แล้ว ไม่ต้องกรอกเอง)")}</p>
        <p className="hint">{t("โอนเสร็จแล้วแนบสลิปด้านล่าง ทีมงานจะตรวจสอบและยืนยัน ระบบจะอัปเดตสถานะและแจ้งใน LINE ให้")}</p>
      </div>
    </div>
  );
}

// Shrinks a phone photo before upload (the server accepts up to 3 MB) and returns a JPEG.
async function shrinkImage(file: File): Promise<Blob> {
  const bmp = await createImageBitmap(file);
  const scale = Math.min(1, 1600 / Math.max(bmp.width, bmp.height));
  const canvas = document.createElement("canvas");
  canvas.width = Math.round(bmp.width * scale);
  canvas.height = Math.round(bmp.height * scale);
  canvas.getContext("2d")!.drawImage(bmp, 0, 0, canvas.width, canvas.height);
  return new Promise((resolve, reject) =>
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error(t("แปลงรูปไม่สำเร็จ")))), "image/jpeg", 0.85),
  );
}

// Lets the customer send the transfer slip after paying. The team checks it and confirms.
function SlipUpload({ code, pending, onSent }: { code: string; pending: boolean; onSent: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [sent, setSent] = useState(false);

  const pick = async (file: File | undefined) => {
    if (!file) return;
    setBusy(true);
    setError("");
    try {
      const blob = await shrinkImage(file);
      const form = new FormData();
      form.append("slip", blob, "slip.jpg");
      const res = await fetch(`/api/public/requests/${code}/slip`, { method: "POST", body: form, credentials: "same-origin" });
      if (!res.ok) throw new Error((await res.text()) || t("ส่งสลิปไม่สำเร็จ"));
      setSent(true);
      onSent();
    } catch (e) {
      setError(e instanceof Error ? e.message : t("ส่งสลิปไม่สำเร็จ"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="slip">
      <strong>{t("โอนแล้ว? แนบสลิปที่นี่")}</strong>
      {(pending || sent) && <p className="hint">{t("ส่งสลิปแล้ว รอทีมงานตรวจสอบและยืนยัน เสร็จแล้วจะแจ้งใน LINE ส่งสลิปใหม่ได้ถ้าส่งผิด")}</p>}
      <input type="file" accept="image/jpeg,image/png,image/*" disabled={busy} onChange={(e) => pick(e.target.files?.[0])} />
      {busy && <p className="hint">{t("กำลังส่ง...")}</p>}
      {error && <p className="error">{error}</p>}
    </div>
  );
}

function Progress({ status }: { status: string }) {
  const idx = Math.max(0, requestSteps.findIndex((s) => s.key === status));
  return (
    <ol className="progress">
      {requestSteps.map((s, i) => (
        <li key={s.key} className={i < idx ? "done" : i === idx ? "current" : ""}>
          <span className="dot">{i < idx ? <Icon name="check" size={14} /> : i + 1}</span>
          <span>{t(s.label)}</span>
        </li>
      ))}
    </ol>
  );
}

// Like useState, but the value also lives in sessionStorage, so what the customer typed (or the
// request they just made) is still there after they visit another page and come back.
function useSaved<T>(key: string, initial: T): [T, (v: T) => void] {
  const [value, setValue] = useState<T>(() => {
    try {
      const raw = window.sessionStorage.getItem("store:" + key);
      return raw === null ? initial : (JSON.parse(raw) as T);
    } catch {
      return initial;
    }
  });
  const set = (v: T) => {
    setValue(v);
    try {
      window.sessionStorage.setItem("store:" + key, JSON.stringify(v));
    } catch {
      /* private mode or blocked storage: keep working without saving */
    }
  };
  return [value, set];
}

export function Store() {
  const [packages, setPackages] = useState<Pkg[]>([]);
  const [loadError, setLoadError] = useState("");

  const [name, setName] = useSaved("name", "");
  const [ownerName, setOwnerName] = useSaved("ownerName", "");
  const [ownerEmail, setOwnerEmail] = useSaved("ownerEmail", "");
  const [members, setMembers] = useSaved("members", "5");
  const [pkgId, setPkgId] = useSaved("pkgId", "");
  const [consent, setConsent] = useState(false); // not saved on purpose: consent is given again each visit
  const [submitError, setSubmitError] = useState("");
  const [created, setCreated] = useSaved<Created | null>("created", null);

  const [code, setCode] = useSaved("code", "");
  const [tracked, setTracked] = useState<Tracked | null>(null);
  const [trackError, setTrackError] = useState("");
  const [oa1, setOa1] = useState(""); // storefront OA add-friend ID, shown after a request is sent

  useEffect(() => {
    api<Pkg[]>("/api/public/packages")
      .then((p) => {
        setPackages(p);
        // keep the package the customer picked earlier if it still exists
        if (p.length > 0 && !p.some((x) => x.id === pkgId)) setPkgId(p[0].id);
      })
      .catch(() => setLoadError(t("เชื่อมต่อ backend ไม่ได้ ตรวจสอบว่า docker compose รันอยู่")));
  }, []);

  useEffect(() => {
    api<{ basic_id: string }>("/api/public/storefront").then((r) => setOa1(r.basic_id || "")).catch(() => {});
  }, []);

  // Quiet refresh: keeps the last status on screen if one request fails (e.g. the server is waking up).
  const refresh = async (c: string) => {
    try {
      setTracked(await api<Tracked>(`/api/public/requests/${c}`));
    } catch {
      /* keep what is on screen */
    }
  };

  // The status updates by itself (payment confirmed, OA bound) without a manual refresh.
  // Every 8 s while the tab is visible; stops once the service is ready.
  useEffect(() => {
    if (!tracked || tracked.status === "ready") return;
    const c = (created?.request_code || code).trim().toUpperCase();
    if (c.length !== 6) return;
    const id = window.setInterval(() => {
      if (!document.hidden) refresh(c);
    }, 8000);
    return () => window.clearInterval(id);
  }, [tracked?.status, created?.request_code, code]);

  const track = async (c: string) => {
    setTrackError("");
    try {
      setTracked(await api<Tracked>(`/api/public/requests/${c.trim().toUpperCase()}`));
    } catch {
      setTracked(null);
      setTrackError(t("ไม่พบรหัสคำขอนี้"));
    }
  };

  // A link from the bot (#pay=CODE) opens that request straight away. Otherwise, coming back to
  // this page after a request was made reloads its latest status.
  useEffect(() => {
    const h = window.location.hash;
    if (h.startsWith("#pay=")) {
      const c = h.slice(5).trim().toUpperCase().slice(0, 6);
      setCode(c);
      track(c);
    } else if (created) {
      track(created.request_code);
    }
  }, []);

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
      setSubmitError(e instanceof Error ? e.message : t("ส่งคำขอไม่สำเร็จ"));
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
        <h1>{t("ขอใช้บริการเลขา AI")}</h1>
        <p className="lead">{t("เลือกแพ็กเกจ กรอกข้อมูล ชำระเงิน แล้วรับ LINE OA เลขาเป็นของทีมคุณเอง")}</p>
        <ol className="steps">
          {stepKeys.map((label, i) => (
            <li key={label} className={i < stepIdx ? "done" : i === stepIdx ? "current" : ""}>
              {t(label)}
            </li>
          ))}
        </ol>
      </div>

      {loadError && <p className="todo">{loadError}</p>}

      {!created && (
        <>
          <h2>{t("1. เลือกแพ็กเกจ")}</h2>
          <div className="packages">
            {packages.map((p) => (
              <label key={p.id} className={`pkg ${p.id === pkgId ? "on" : ""}`}>
                <input type="radio" name="pkg" checked={p.id === pkgId} onChange={() => setPkgId(p.id)} />
                <strong>{p.name}</strong>
                <span className="price">{baht(p.price_satang)}</span>
                <small>{p.max_members ? t("สูงสุด {0} คน", p.max_members) : t("ไม่จำกัดจำนวนคน")}</small>
                <small>{p.description}</small>
              </label>
            ))}
          </div>

          <h2>{t("2. กรอกข้อมูล")}</h2>
          <div className="form wide">
            <div className="grid2">
              <label>{t("ชื่อทีมหรือธุรกิจ")}<input value={name} onChange={(e) => setName(e.target.value)} /></label>
              <label>{t("ชื่อผู้ขอใช้บริการ")}<input value={ownerName} onChange={(e) => setOwnerName(e.target.value)} /></label>
              <label>{t("อีเมล")}<input type="email" value={ownerEmail} onChange={(e) => setOwnerEmail(e.target.value)} /></label>
              <label>{t("จำนวนสมาชิกโดยประมาณ")}<input type="number" min={1} value={members} onChange={(e) => setMembers(e.target.value)} /></label>
            </div>
            <label className="check">
              <input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} />
              <span>{t("ยินยอมให้เก็บและใช้ข้อมูลตามนโยบายความเป็นส่วนตัว (PDPA)")}{" "}<small className="hint">{t("ข้อความร่าง รอฝ่ายที่ดูแลยืนยัน")}</small></span>
            </label>
            {submitError && <p className="error">{submitError}</p>}
            <button className="primary" onClick={submit} disabled={!consent || !pkgId}>{t("ส่งคำขอ")}</button>
          </div>
        </>
      )}

      {created && (
        <div className="card">
          <h2>{t("3. ชำระเงิน")}</h2>
          <p className="hint">{t("รหัสคำขอของคุณ (เก็บไว้ติดตามสถานะ)")}</p>
          <p className="code">{created.request_code}</p>
          <p>{t("ยอดชำระ")}{" "}{baht(created.amount_satang)}{" "}{t("· ส่งรหัสนี้ใน LINE OA ตัวแรกเพื่อติดตามสถานะได้เลย")}</p>
          {oa1 && tracked?.status !== "ready" && (
            <p>
              <a className="btn" href={`https://line.me/R/ti/p/${oa1}`} target="_blank" rel="noreferrer">{t("เพิ่มเพื่อน LINE OA หน้าร้าน {0}", oa1)}</a>
              <span className="hint">{" "}{t("แล้วส่งรหัสคำขอข้างบนในแชต เพื่อผูกบัญชี LINE ของคุณเป็นเจ้าของทีม")}</span>
            </p>
          )}
          {tracked && needsPay(tracked) && <PayQR code={created.request_code} amount={created.amount_satang} />}
          {tracked && (needsPay(tracked) || tracked.payment_status === "verifying") && (
            <SlipUpload code={created.request_code} pending={!!tracked.slip_pending} onSent={() => track(created.request_code)} />
          )}
          {tracked?.status === "awaiting_payment" && (
            <button onClick={simulatePay}>{t("จำลองชำระเงิน (ใช้ตอนพัฒนาเท่านั้น)")}</button>
          )}
        </div>
      )}

      <h2>{t("ติดตามสถานะ")}</h2>
      <div className="card">
        <div className="inline">
          <input placeholder={t("รหัสคำขอ 6 ตัวอักษร")} value={code} maxLength={6} onChange={(e) => setCode(e.target.value)} />
          <button className="primary" onClick={() => track(code)} disabled={code.trim().length !== 6}>{t("ตรวจสถานะ")}</button>
        </div>
        {trackError && <p className="error">{trackError}</p>}
        {tracked && (
          <div className="tracked">
            <p className="statusline">
              <strong>{tracked.name}</strong> <span className={`chip ${tracked.status}`}>{statusLabel(tracked.status)}</span>
            </p>
            <Progress status={tracked.status} />
            {(needsPay(tracked) || tracked.payment_status === "verifying") && !created && (
              <>
                <PayQR code={code.trim().toUpperCase()} amount={tracked.amount_satang} />
                <SlipUpload code={code.trim().toUpperCase()} pending={!!tracked.slip_pending} onSent={() => track(code)} />
              </>
            )}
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