import { useEffect, useRef, useState } from "react";
import { api } from "./api";
import { Icon } from "./icons";
import { t } from "./i18n";

// Things that need someone to act, shown as a bell with a count and a chime when something new arrives.
export type AlertItem = { page: string; label: string; count: number };

const SOUND_KEY = "secretary:bell";
const soundOn = () => {
  try {
    return window.localStorage.getItem(SOUND_KEY) !== "off";
  } catch {
    return true;
  }
};

let ctx: AudioContext | null = null;
function audio(): AudioContext | null {
  try {
    const AC = window.AudioContext || (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!AC) return null;
    if (!ctx) ctx = new AC();
    if (ctx.state === "suspended") void ctx.resume();
    return ctx;
  } catch {
    return null;
  }
}
// Browsers only allow sound after the person has clicked or typed on the page once.
if (typeof window !== "undefined") {
  const unlock = () => {
    audio();
    window.removeEventListener("pointerdown", unlock);
    window.removeEventListener("keydown", unlock);
  };
  window.addEventListener("pointerdown", unlock);
  window.addEventListener("keydown", unlock);
}

// A short two-note bell: a high note, then a lower one. No sound file needed.
export function ring() {
  const c = audio();
  if (!c) return;
  const now = c.currentTime;
  const strike = (freq: number, at: number) => {
    for (const [mult, vol, len] of [[1, 0.22, 1.1], [2.76, 0.06, 0.5]] as const) {
      const o = c.createOscillator();
      const g = c.createGain();
      o.type = "sine";
      o.frequency.value = freq * mult;
      g.gain.setValueAtTime(0.0001, now + at);
      g.gain.exponentialRampToValueAtTime(vol, now + at + 0.015);
      g.gain.exponentialRampToValueAtTime(0.0001, now + at + len);
      o.connect(g);
      g.connect(c.destination);
      o.start(now + at);
      o.stop(now + at + len + 0.05);
    }
  };
  strike(1318.5, 0);
  strike(987.8, 0.22);
}

type Area = "store" | "platform" | "client";

export function useAlerts(area: Area) {
  const [items, setItems] = useState<AlertItem[]>([]);
  const [pulse, setPulse] = useState(0);
  const prev = useRef<Record<string, number> | null>(null);

  useEffect(() => {
    prev.current = null;
    setItems([]);
    if (area === "store") return;
    let stop = false;

    const count = async <T,>(path: string, keep: (r: T) => boolean) => {
      const rows = await api<T[]>(path);
      return rows.filter(keep).length;
    };
    const load = async () => {
      const jobs: { page: string; label: string; run: () => Promise<number> }[] =
        area === "platform"
          ? [
              { page: "requests", label: "รอผูก LINE OA", run: () => count<{ status: string }>("/api/platform/requests", (x) => x.status === "creating_oa") },
              { page: "payments", label: "รอตรวจสลิป", run: () => count<{ status: string }>("/api/platform/payments", (x) => x.status === "verifying") },
              { page: "support", label: "ข้อความถึงทีมงาน", run: () => count<{ status: string; last_sender: string | null }>("/api/platform/support", (x) => x.status === "open" && x.last_sender !== "team") },
            ]
          : [
              { page: "unanswered", label: "คำถามที่ตอบไม่ได้", run: () => count<unknown>("/api/client/qa/unanswered", () => true) },
              { page: "applications", label: "ใบสมัครใหม่", run: () => count<{ status: string }>("/api/client/applications", (x) => x.status === "received") },
            ];
      const results = await Promise.allSettled(jobs.map((j) => j.run()));
      if (stop) return;
      const next: AlertItem[] = jobs.map((j, i) => ({ page: j.page, label: j.label, count: results[i].status === "fulfilled" ? (results[i] as PromiseFulfilledResult<number>).value : 0 }));
      const was = prev.current;
      if (was && next.some((n) => n.count > (was[n.page] ?? 0))) {
        setPulse((p) => p + 1);
        if (soundOn()) ring();
      }
      prev.current = Object.fromEntries(next.map((n) => [n.page, n.count]));
      setItems(next);
    };
    load();
    const timer = setInterval(load, 15000);
    return () => {
      stop = true;
      clearInterval(timer);
    };
  }, [area]);

  const total = items.reduce((a, b) => a + b.count, 0);
  return { items, total, pulse };
}

export function Bell({ items, pulse, onGo }: { items: AlertItem[]; pulse: number; onGo: (page: string) => void }) {
  const [open, setOpen] = useState(false);
  const [sound, setSound] = useState(soundOn());
  const box = useRef<HTMLDivElement>(null);
  const total = items.reduce((a, b) => a + b.count, 0);

  useEffect(() => {
    if (!open) return;
    const away = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", away);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("mousedown", away);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);

  const toggleSound = () => {
    const next = !sound;
    setSound(next);
    try {
      window.localStorage.setItem(SOUND_KEY, next ? "on" : "off");
    } catch {
      /* ignore */
    }
    if (next) ring(); // lets the person hear what it sounds like
  };

  const active = items.filter((i) => i.count > 0);
  return (
    <div className="bell" ref={box}>
      <button className="iconbtn" aria-label={t("การแจ้งเตือน")} title={t("การแจ้งเตือน")} aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        <span key={pulse} className={pulse > 0 ? "bellicon ringing" : "bellicon"}>
          <Icon name="bell" size={18} />
        </span>
        {total > 0 && <b className="bellcount">{total > 99 ? "99+" : total}</b>}
      </button>
      {open && (
        <div className="bellpanel" role="dialog" aria-label={t("การแจ้งเตือน")}>
          <strong>{t("การแจ้งเตือน")}</strong>
          {active.length === 0 ? (
            <p className="hint">{t("ไม่มีเรื่องที่ต้องทำ")}</p>
          ) : (
            <ul>
              {active.map((i) => (
                <li key={i.page}>
                  <button
                    onClick={() => {
                      onGo(i.page);
                      setOpen(false);
                    }}
                  >
                    <span>{t(i.label)}</span>
                    <b>{i.count}</b>
                  </button>
                </li>
              ))}
            </ul>
          )}
          <label className="belltoggle">
            <input type="checkbox" checked={sound} onChange={toggleSound} /> {t("เสียงแจ้งเตือนเมื่อมีรายการใหม่")}
          </label>
          <p className="hint">{t("ต้องเปิดหน้านี้ค้างไว้ และคลิกที่หน้าเว็บอย่างน้อย 1 ครั้งหลังเปิดหน้า เบราว์เซอร์ถึงจะให้เล่นเสียง")}</p>
        </div>
      )}
    </div>
  );
}
