import { useState } from "react";
import { qaItems, unanswered, members, menus } from "../mock";

export function Overview() {
  return (
    <>
      <h1>ภาพรวม</h1>
      <p className="lead">ข้อมูลในหน้านี้เห็นได้เฉพาะลูกค้ารายนี้</p>
      <ul className="stats">
        <li><strong>{qaItems.length}</strong><span>คำถามในคลัง</span></li>
        <li><strong>{unanswered.length}</strong><span>คำถามที่ตอบไม่ได้</span></li>
        <li><strong>{members.length}</strong><span>สมาชิก</span></li>
      </ul>
    </>
  );
}

export function QA() {
  const [items, setItems] = useState(qaItems);
  const [question, setQuestion] = useState("");
  const [answer, setAnswer] = useState("");

  const add = () => {
    if (!question.trim() || !answer.trim()) return;
    setItems([{ id: crypto.randomUUID(), question, category: "ทั่วไป", status: "เปิดใช้" }, ...items]);
    setQuestion("");
    setAnswer("");
  };

  return (
    <>
      <h1>คลัง Q&A</h1>
      <p className="lead">เพิ่มและแก้คำถาม-คำตอบได้เองโดยไม่ต้องแก้โค้ด</p>

      <div className="form">
        <label>
          คำถาม
          <input value={question} onChange={(e) => setQuestion(e.target.value)} />
        </label>
        <label>
          คำตอบ
          <textarea rows={3} value={answer} onChange={(e) => setAnswer(e.target.value)} />
        </label>
        <button className="primary" onClick={add}>เพิ่มคำถาม</button>
      </div>

      <table>
        <thead>
          <tr><th>คำถาม</th><th>หมวด</th><th>สถานะ</th></tr>
        </thead>
        <tbody>
          {items.map((q) => (
            <tr key={q.id}>
              <td>{q.question}</td>
              <td>{q.category}</td>
              <td>{q.status}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

export function Unanswered() {
  return (
    <>
      <h1>คำถามที่ตอบไม่ได้</h1>
      <p className="lead">คำถามที่บอทหาคำตอบไม่เจอ กดเพิ่มเป็น Q&A ได้ทันที</p>
      <table>
        <thead><tr><th>ข้อความ</th><th>เมื่อ</th><th></th></tr></thead>
        <tbody>
          {unanswered.map((u) => (
            <tr key={u.id}>
              <td>{u.text}</td>
              <td>{u.at}</td>
              <td><button>เพิ่มเป็น Q&A</button></td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

export function Members() {
  return (
    <>
      <h1>สมาชิกและทีม</h1>
      <p className="lead">เชิญลูกน้องด้วยลิงก์หรือรหัสเชิญ สมาชิกเห็นเฉพาะข้อมูลของลูกค้ารายนี้</p>
      <table>
        <thead><tr><th>ชื่อ</th><th>ทีม</th><th>ตำแหน่ง</th><th>สถานะ</th></tr></thead>
        <tbody>
          {members.map((m) => (
            <tr key={m.id}>
              <td>{m.name}</td><td>{m.team}</td><td>{m.position}</td><td>{m.status}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p className="todo">รอตกลง: สมาชิกเข้าทีมด้วยรหัสเชิญได้เลย หรือ admin ของลูกค้าต้องอนุมัติ</p>
    </>
  );
}

export function Menus() {
  return (
    <>
      <h1>เมนูงานเลขา a–f</h1>
      <p className="lead">ตัวจัดการข้อมูลของแต่ละเมนูใน Rich menu 6 ปุ่ม</p>
      <div className="menus">
        {menus.map((m) => (
          <div key={m.key} className="menu">
            <span className="key">{m.key}</span>
            <span>{m.name}</span>
            <small>{m.key === "f" ? "ทำในเฟส 2" : "รอ requirement"}</small>
          </div>
        ))}
      </div>
    </>
  );
}
