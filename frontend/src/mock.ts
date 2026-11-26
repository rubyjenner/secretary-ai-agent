// Mock data only. Real data comes from /api/* once the logic is confirmed.

export type RequestStatus =
  | "received"
  | "awaiting_payment"
  | "paid"
  | "creating_oa"
  | "ready";

export const requestSteps: { key: RequestStatus; label: string }[] = [
  { key: "received", label: "รับเรื่อง" },
  { key: "awaiting_payment", label: "รอชำระเงิน" },
  { key: "paid", label: "ชำระแล้ว" },
  { key: "creating_oa", label: "กำลังสร้าง OA" },
  { key: "ready", label: "พร้อมใช้งาน" },
];

export const requests: { id: string; client: string; owner: string; members: number; status: RequestStatus }[] = [
  { id: "r1", client: "ลูกค้าตัวอย่าง A", owner: "พี่เอ", members: 3, status: "ready" },
  { id: "r2", client: "ลูกค้าตัวอย่าง B", owner: "คุณบี", members: 5, status: "creating_oa" },
  { id: "r3", client: "ลูกค้าตัวอย่าง C", owner: "คุณซี", members: 8, status: "awaiting_payment" },
  { id: "r4", client: "ลูกค้าตัวอย่าง D", owner: "คุณดี", members: 2, status: "received" },
];

export const qaItems = [
  { id: "q1", question: "ลางานต้องแจ้งล่วงหน้ากี่วัน", category: "ลางาน", status: "เปิดใช้" },
  { id: "q2", question: "เบิกค่าเดินทางต้องแนบอะไรบ้าง", category: "เบิกค่าใช้จ่าย", status: "เปิดใช้" },
  { id: "q3", question: "สวัสดิการประกันสุขภาพครอบคลุมอะไร", category: "สวัสดิการ", status: "ปิดชั่วคราว" },
];

export const unanswered = [
  { id: "u1", text: "ขอเปลี่ยนวันหยุดชดเชยได้ไหม", at: "วันนี้ 10:42" },
  { id: "u2", text: "ลืมรหัสเข้าระบบเบิกจ่าย ต้องทำอย่างไร", at: "เมื่อวาน 16:05" },
];

export const members = [
  { id: "m1", name: "สมาชิกตัวอย่าง 1", team: "ทีมขาย", position: "Sales", status: "ใช้งาน" },
  { id: "m2", name: "สมาชิกตัวอย่าง 2", team: "ทีมขาย", position: "Sales", status: "ใช้งาน" },
  { id: "m3", name: "สมาชิกตัวอย่าง 3", team: "ทีมบริการ", position: "Support", status: "รออนุมัติ" },
];

export const menus = [
  { key: "a", name: "Sales Campaign" },
  { key: "b", name: "Training" },
  { key: "c", name: "Application" },
  { key: "d", name: "Appointment" },
  { key: "e", name: "Documents" },
  { key: "f", name: "Q&A" },
];
