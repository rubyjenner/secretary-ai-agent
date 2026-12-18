import { ReactNode, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { t, locale } from "../i18n";

// Date and time picker made of two separate fields, like a phone: a calendar for the date and a
// clock-style scroll wheel for the time. value/onChange use the same text as
// <input type="datetime-local">: "YYYY-MM-DDTHH:mm", or "" when empty.
const pad = (n: number) => String(n).padStart(2, "0");
const ITEM = 40; // wheel row height in px (keep in sync with .wheel li in styles.css)
const MONTHS = ["มกราคม", "กุมภาพันธ์", "มีนาคม", "เมษายน", "พฤษภาคม", "มิถุนายน", "กรกฎาคม", "สิงหาคม", "กันยายน", "ตุลาคม", "พฤศจิกายน", "ธันวาคม"];
const DAYS = ["อา", "จ", "อ", "พ", "พฤ", "ศ", "ส"];

type Parts = { y: number; mo: number; d: number; h: number; mi: number };

function parse(v: string): Parts | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})/.exec(v);
  return m ? { y: +m[1], mo: +m[2] - 1, d: +m[3], h: +m[4], mi: +m[5] } : null;
}
const join = (p: Parts) => `${p.y}-${pad(p.mo + 1)}-${pad(p.d)}T${pad(p.h)}:${pad(p.mi)}`;

const CalendarIcon = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="3.5" y="5" width="17" height="15.5" rx="3" /><path d="M8 3v4M16 3v4M3.5 10h17" />
  </svg>
);
const ClockIcon = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <circle cx="12" cy="12" r="8.5" /><path d="M12 7.5V12l3 2" />
  </svg>
);

// A box that floats above the page (rendered in <body>, so no card can cover it) under its button.
function Popup({ anchor, onClose, children }: { anchor: HTMLElement; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState({ top: 0, left: 0 });
  useLayoutEffect(() => {
    const r = anchor.getBoundingClientRect();
    const h = ref.current?.offsetHeight ?? 0;
    const w = ref.current?.offsetWidth ?? 300;
    const below = r.bottom + 8;
    const top = below + h > window.innerHeight && r.top - 8 - h > 0 ? r.top - 8 - h : below;
    setPos({ top: Math.max(8, top), left: Math.max(8, Math.min(r.left, window.innerWidth - w - 8)) });
  }, [anchor]);
  useEffect(() => {
    const down = (e: MouseEvent) => {
      const t = e.target as Node;
      if (!ref.current?.contains(t) && !anchor.contains(t)) onClose();
    };
    const scroll = (e: Event) => {
      if (!ref.current?.contains(e.target as Node)) onClose();
    };
    document.addEventListener("mousedown", down);
    window.addEventListener("scroll", scroll, true);
    window.addEventListener("resize", onClose);
    return () => {
      document.removeEventListener("mousedown", down);
      window.removeEventListener("scroll", scroll, true);
      window.removeEventListener("resize", onClose);
    };
  }, [anchor, onClose]);
  return createPortal(
    <div className="dtf-pop" ref={ref} style={{ top: pos.top, left: pos.left }} role="dialog">
      {children}
    </div>,
    document.body,
  );
}

function Wheel({ count, value, onPick, label }: { count: number; value: number; onPick: (n: number) => void; label: string }) {
  const ref = useRef<HTMLUListElement>(null);
  const timer = useRef<number | undefined>(undefined);
  useEffect(() => {
    ref.current?.scrollTo({ top: value * ITEM });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const onScroll = () => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => {
      const n = Math.min(count - 1, Math.max(0, Math.round((ref.current?.scrollTop ?? 0) / ITEM)));
      if (n !== value) onPick(n);
    }, 90);
  };
  return (
    <div className="wheelbox">
      <small>{label}</small>
      <ul className="wheel" ref={ref} onScroll={onScroll}>
        {Array.from({ length: count }, (_, i) => (
          <li
            key={i}
            className={i === value ? "on" : ""}
            onClick={() => {
              ref.current?.scrollTo({ top: i * ITEM, behavior: "smooth" });
              onPick(i);
            }}
          >
            {pad(i)}
          </li>
        ))}
      </ul>
    </div>
  );
}

export function DateTimeField({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  const [open, setOpen] = useState<"" | "date" | "time">("");
  const dateBtn = useRef<HTMLButtonElement>(null);
  const timeBtn = useRef<HTMLButtonElement>(null);
  const now = new Date();
  const cur = parse(value);
  const [view, setView] = useState({ y: cur?.y ?? now.getFullYear(), mo: cur?.mo ?? now.getMonth() });
  const close = () => setOpen("");

  const today: Parts = { y: now.getFullYear(), mo: now.getMonth(), d: now.getDate(), h: 9, mi: 0 };
  const base = cur ?? today;
  const pickDay = (d: number) => onChange(join({ ...base, y: view.y, mo: view.mo, d, h: cur?.h ?? 9, mi: cur?.mi ?? 0 }));
  const pickTime = (h: number, mi: number) => onChange(join({ ...base, h, mi }));

  const first = new Date(view.y, view.mo, 1).getDay();
  const days = new Date(view.y, view.mo + 1, 0).getDate();
  const cells: (number | null)[] = [...Array(first).fill(null), ...Array.from({ length: days }, (_, i) => i + 1)];
  const shift = (n: number) => {
    const d = new Date(view.y, view.mo + n, 1);
    setView({ y: d.getFullYear(), mo: d.getMonth() });
  };

  return (
    <div className="dtf">
      <span className="dtf-label">{label}</span>
      <div className="dtf-row">
        <button type="button" className="dtf-btn" ref={dateBtn} onClick={() => setOpen(open === "date" ? "" : "date")}>
          <CalendarIcon />
          {cur ? `${pad(cur.d)}/${pad(cur.mo + 1)}/${cur.y}` : <span className="hint">{t("เลือกวัน")}</span>}
        </button>
        <button type="button" className="dtf-btn" ref={timeBtn} onClick={() => setOpen(open === "time" ? "" : "time")}>
          <ClockIcon />
          {cur ? `${pad(cur.h)}:${pad(cur.mi)}` : <span className="hint">{t("เลือกเวลา")}</span>}
        </button>
        {cur && (
          <button type="button" className="dtf-clear" onClick={() => onChange("")} aria-label={t("ล้างค่า")} title={t("ล้างค่า")}>×</button>
        )}
      </div>

      {open === "date" && dateBtn.current && (
        <Popup anchor={dateBtn.current} onClose={close}>
          <div className="dtf-head">
            <button type="button" onClick={() => shift(-1)} aria-label={t("เดือนก่อน")}>‹</button>
            <strong>{t(MONTHS[view.mo])} {view.y}</strong>
            <button type="button" onClick={() => shift(1)} aria-label={t("เดือนถัดไป")}>›</button>
          </div>
          <div className="dtf-grid">
            {DAYS.map((d) => <span key={d} className="dow">{t(d)}</span>)}
            {cells.map((d, i) =>
              d === null ? <span key={"e" + i} /> : (
                <button
                  type="button"
                  key={d}
                  className={`${cur && cur.y === view.y && cur.mo === view.mo && cur.d === d ? "sel" : ""} ${today.y === view.y && today.mo === view.mo && today.d === d ? "today" : ""}`}
                  onClick={() => {
                    pickDay(d);
                    close();
                  }}
                >
                  {d}
                </button>
              ),
            )}
          </div>
          <div className="dtf-foot">
            <button type="button" onClick={() => { setView({ y: today.y, mo: today.mo }); pickDay(today.d); close(); }}>{t("วันนี้")}</button>
          </div>
        </Popup>
      )}

      {open === "time" && timeBtn.current && (
        <Popup anchor={timeBtn.current} onClose={close}>
          <div className="wheels">
            <div className="band" aria-hidden="true" />
            <Wheel label={t("ชั่วโมง")} count={24} value={cur?.h ?? 9} onPick={(n) => pickTime(n, cur?.mi ?? 0)} />
            <span className="colon">:</span>
            <Wheel label={t("นาที")} count={60} value={cur?.mi ?? 0} onPick={(n) => pickTime(cur?.h ?? 9, n)} />
          </div>
          <div className="dtf-foot">
            <button type="button" className="primary" onClick={() => { if (!cur) pickTime(9, 0); close(); }}>{t("ตกลง")}</button>
          </div>
        </Popup>
      )}
    </div>
  );
}
