UPDATE packages SET description = 'ข้อมูลจำลอง: เหมาะกับทีมเล็ก' WHERE name = 'Starter';
UPDATE packages SET description = 'ข้อมูลจำลอง: เหมาะกับทีมขนาดกลาง' WHERE name = 'Team';
UPDATE packages SET description = 'ข้อมูลจำลอง: เหมาะกับหลายทีม' WHERE name = 'Business';
UPDATE clients SET name = 'ลูกค้าตัวอย่าง A', owner_name = 'คุณตัวอย่าง (mock)' WHERE id = '11111111-1111-1111-1111-111111111111';