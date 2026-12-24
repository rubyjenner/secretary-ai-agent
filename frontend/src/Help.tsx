import type { ReactNode } from "react";

// Long explanations stay out of the way: one small "ⓘ" line that opens on click.
export function Help({ children, label = "คำอธิบายหน้านี้" }: { children: ReactNode; label?: string }) {
  return (
    <details className="help">
      <summary>
        <span aria-hidden="true">ⓘ</span> {label}
      </summary>
      <div>{children}</div>
    </details>
  );
}
