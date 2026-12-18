import { useSyncExternalStore } from "react";
import { en as enBase } from "./dict";
import { enMore } from "./dictMore";

export const en: Record<string, string> = { ...enBase, ...enMore };

// Thai is the source language: every visible string is written in Thai and looked up here.
// English comes from dict.ts. A missing English entry falls back to the Thai text.
export type Lang = "th" | "en";

const KEY = "secretary:lang";
const read = (): Lang => {
  try {
    const v = window.localStorage.getItem(KEY);
    if (v === "th" || v === "en") return v;
  } catch {
    /* storage blocked: use the default */
  }
  return "th";
};

let lang: Lang = read();
const listeners = new Set<() => void>();
if (typeof document !== "undefined") document.documentElement.lang = lang;

export const getLang = () => lang;

export function setLang(next: Lang) {
  lang = next;
  try {
    window.localStorage.setItem(KEY, next);
  } catch {
    /* ignore */
  }
  document.documentElement.lang = next;
  listeners.forEach((l) => l());
}

export function onLangChange(cb: () => void) {
  listeners.add(cb);
  return () => listeners.delete(cb);
}

export function useLang(): Lang {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => lang,
  );
}

// t("ข้อความไทย {0}", value) -> translated text with {0}, {1}... filled in.
export function t(th: string, ...args: (string | number)[]): string {
  const base = lang === "en" ? en[th] ?? th : th;
  return args.length ? base.replace(/\{(\d+)\}/g, (_, i) => String(args[Number(i)] ?? "")) : base;
}

export const locale = () => (lang === "en" ? "en-GB" : "th-TH");
export const fmtDateTime = (iso: string) => new Date(iso).toLocaleString(locale());
export const fmtTime = (iso: string) => new Date(iso).toLocaleTimeString(locale());
