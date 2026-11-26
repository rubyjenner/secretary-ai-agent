// Mock data for the client-side (secretary) pages only. The storefront and platform pages use the real API.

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
