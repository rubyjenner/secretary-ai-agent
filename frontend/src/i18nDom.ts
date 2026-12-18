import { en, getLang, onLangChange } from "./i18n";

// Switches the language of the customer-facing pages without wrapping every string in t().
// It looks at the text the page shows, finds the exact Thai text in the English dictionary and
// swaps it, remembering the Thai original so switching back (or a React re-render) stays correct.
// Anything inside an element marked data-no-i18n (the staff pages) is left alone, and any Thai text
// that has no English entry simply stays Thai.
const ATTRS = ["title", "placeholder", "aria-label"];
const texts = new WeakMap<Text, { orig: string; shown: string }>();
const attrs = new WeakMap<Element, Record<string, { orig: string; shown: string }>>();

function lookup(s: string): string | null {
  if (en[s] !== undefined) return en[s];
  const m = /^(\s*)([\s\S]*?)(\s*)$/.exec(s);
  if (!m || !m[2]) return null;
  const hit = en[m[2]];
  return hit === undefined ? null : m[1] + hit + m[3];
}

const skipped = (el: Element | null) => !el || !!el.closest("[data-no-i18n], script, style");

function doText(n: Text) {
  if (skipped(n.parentElement)) return;
  const rec = texts.get(n);
  const src = rec && n.data === rec.shown ? rec.orig : n.data;
  const out = getLang() === "en" ? lookup(src) : null;
  const next = out ?? src;
  if (next !== n.data) n.data = next;
  if (out !== null || rec) texts.set(n, { orig: src, shown: next });
}

function doAttrs(el: Element) {
  if (skipped(el)) return;
  for (const a of ATTRS) {
    const cur = el.getAttribute(a);
    if (cur === null) continue;
    const recs = attrs.get(el) ?? {};
    const rec = recs[a];
    const src = rec && cur === rec.shown ? rec.orig : cur;
    const out = getLang() === "en" ? lookup(src) : null;
    const next = out ?? src;
    if (next !== cur) el.setAttribute(a, next);
    if (out !== null || rec) {
      recs[a] = { orig: src, shown: next };
      attrs.set(el, recs);
    }
  }
}

function walk(node: Node) {
  if (node.nodeType === Node.TEXT_NODE) return doText(node as Text);
  if (node.nodeType !== Node.ELEMENT_NODE) return;
  const el = node as Element;
  doAttrs(el);
  el.childNodes.forEach(walk);
}

export function startI18nDom() {
  const observer = new MutationObserver((records) => {
    observer.disconnect();
    for (const r of records) {
      if (r.type === "characterData") doText(r.target as Text);
      else if (r.type === "attributes") doAttrs(r.target as Element);
      else r.addedNodes.forEach(walk);
    }
    watch();
  });
  const watch = () => observer.observe(document.body, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ATTRS });
  const full = () => {
    observer.disconnect();
    walk(document.body);
    watch();
  };
  onLangChange(full);
  watch();
  full();
}
