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
  logout: "M9 4H5a2 2 0 00-2 2v12a2 2 0 002 2h4M16 8l4 4-4 4M20 12H9",
  campaign: "M4 4h16v12H4zM8 20h8M12 16v4M7 8h10M7 12h6",
  training: "M4 4h16v16H4zM8 8h8M8 12h8M8 16h5",
  application: "M7 3h10v4H7zM5 5H3v16h18V5h-2M8 12l2 2 5-5M8 17h8",
};

export function Icon({ name, size = 18 }: { name: keyof typeof paths | string; size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={paths[name] ?? paths.grid} />
    </svg>
  );
}
