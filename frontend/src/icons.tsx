// Small inline icons (stroke style) so the UI needs no icon library.
const paths: Record<string, string> = {
  store: "M3 9l1.5-5h15L21 9M3 9v11h18V9M3 9h18M9 20v-6h6v6",
  inbox: "M3 13l3-8h12l3 8M3 13v6h18v-6M3 13h5l1 2h6l1-2h5",
  users: "M16 20v-1.5a4 4 0 00-4-4H7a4 4 0 00-4 4V20M9.5 11a3.5 3.5 0 100-7 3.5 3.5 0 000 7zM21 20v-1.5a4 4 0 00-3-3.9M15 4.2a3.5 3.5 0 010 6.6",
  wallet: "M3 7h15a3 3 0 013 3v8a2 2 0 01-2 2H5a2 2 0 01-2-2V7zm0 0V6a2 2 0 012-2h11M16 14h2",
  chat: "M4 5h16v11H9l-5 4V5z",
  home: "M3 11l9-8 9 8M5 10v10h14V10",
  help: "M9.5 9a2.5 2.5 0 115 0c0 1.7-2.5 2-2.5 4M12 17v.5M12 22a10 10 0 100-20 10 10 0 000 20z",
  grid: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z",
  alert: "M12 9v4M12 17v.5M10.3 3.9L2.4 18a2 2 0 001.7 3h15.8a2 2 0 001.7-3L13.7 3.9a2 2 0 00-3.4 0z",
  check: "M5 13l4 4L19 7",
  folder: "M3 6a2 2 0 012-2h4l2 2h8a2 2 0 012 2v9a2 2 0 01-2 2H5a2 2 0 01-2-2V6z",
  history: "M3 12a9 9 0 109-9 9 9 0 00-6.4 2.6L3 8M3 3v5h5M12 7v5l3 2",
  logout: "M9 4H5a2 2 0 00-2 2v12a2 2 0 002 2h4M16 8l4 4-4 4M20 12H9",
  campaign: "M4 4h16v12H4zM8 20h8M12 16v4M7 8h10M7 12h6",
  training: "M4 4h16v16H4zM8 8h8M8 12h8M8 16h5",
  bell: "M6 8a6 6 0 1112 0c0 7 3 8 3 8H3s3-1 3-8M10.3 20a2 2 0 003.4 0",
  bellOff: "M8.7 3.6A6 6 0 0118 8c0 3 .4 5 1.2 6.5M6 8c0 7-3 8-3 8h13M10.3 20a2 2 0 003.4 0M3 3l18 18",
  sun: "M12 16.5a4.5 4.5 0 100-9 4.5 4.5 0 000 9zM12 2.5v2M12 19.5v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2.5 12h2M19.5 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4",
  moon: "M20.5 13.2A8.5 8.5 0 1110.8 3.5a6.8 6.8 0 009.7 9.7z",
  monitor: "M3 5h18v11H3zM8 20h8M12 16v4",
  globe: "M12 22a10 10 0 100-20 10 10 0 000 20zM2.5 12h19M12 2.5c2.8 2.8 4 6 4 9.5s-1.2 6.7-4 9.5c-2.8-2.8-4-6-4-9.5s1.2-6.7 4-9.5z",
  lock: "M6 11h12v9H6zM8.5 11V8a3.5 3.5 0 017 0v3",
  application: "M7 3h10v4H7zM5 5H3v16h18V5h-2M8 12l2 2 5-5M8 17h8",
};

export function Icon({ name, size = 18 }: { name: keyof typeof paths | string; size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={paths[name] ?? paths.grid} />
    </svg>
  );
}
