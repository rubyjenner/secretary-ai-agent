import { requests, requestSteps } from "../mock";

export function Requests() {
  return (
    <>
      <h1>คำขอใช้บริการ</h1>
      <p className="lead">คำขอจาก LINE OA #1 เรียงตามขั้นตอนตั้งแต่รับเรื่องจนมี LINE OA เลขาให้ลูกค้า</p>

      <ol className="track">
        {requestSteps.map((s) => (
          <li key={s.key}>
            <strong>{requests.filter((r) => r.status === s.key).length}</strong>
            <span>{s.label}</span>
          </li>
        ))}
      </ol>

      <table>
        <thead>
          <tr>
            <th>ลูกค้า</th>
            <th>ผู้ขอใช้บริการ</th>
            <th>สมาชิกโดยประมาณ</th>
            <th>สถานะ</th>
          </tr>
        </thead>
        <tbody>
          {requests.map((r) => (
            <tr key={r.id}>
              <td>{r.client}</td>
              <td>{r.owner}</td>
              <td>{r.members}</td>
              <td>
                <span className={`chip ${r.status}`}>{requestSteps.find((s) => s.key === r.status)?.label}</span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      <p className="todo">
        รอตกลงกับ partner: วิธีสร้าง LINE OA ให้ลูกค้า (กึ่งอัตโนมัติ หรือให้ลูกค้าสร้างเอง) และช่องทางชำระเงิน
      </p>
    </>
  );
}

export function Clients() {
  return (
    <>
      <h1>ลูกค้า</h1>
      <p className="lead">รายชื่อลูกค้าทั้งหมด แพ็กเกจ และสถานะ LINE OA ของแต่ละราย</p>
      <p className="todo">ยังไม่ทำ: รอแพ็กเกจและโครงการชำระเงินจาก partner</p>
    </>
  );
}

export function Payments() {
  return (
    <>
      <h1>การชำระเงิน</h1>
      <p className="lead">ตรวจและยืนยันยอดที่ลูกค้าชำระ ก่อนเริ่มสร้าง LINE OA</p>
      <p className="todo">ยังไม่ทำ: รอเลือกช่องทางชำระเงิน (PromptPay / payment gateway)</p>
    </>
  );
}
