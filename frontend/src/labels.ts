import { t } from "./i18n";

export type RequestStatus = "received" | "awaiting_payment" | "paid" | "creating_oa" | "ready";

export const requestSteps: { key: RequestStatus; label: string }[] = [
  { key: "received", label: "รับเรื่อง" },
  { key: "awaiting_payment", label: "รอชำระเงิน" },
  { key: "paid", label: "ชำระแล้ว" },
  { key: "creating_oa", label: "กำลังสร้าง OA" },
  { key: "ready", label: "พร้อมใช้งาน" },
];

export const statusLabel = (s: string) => t(requestSteps.find((x) => x.key === s)?.label ?? s);
