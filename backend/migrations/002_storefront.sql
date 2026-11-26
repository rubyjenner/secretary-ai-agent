-- Storefront (OA #1 / marketplace) additions. MOCK package data: real names/prices wait for the partner.

CREATE TABLE packages (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name         text NOT NULL,
  description  text NOT NULL DEFAULT '',
  price_satang bigint NOT NULL,
  max_members  int,
  active       boolean NOT NULL DEFAULT true,
  sort         int NOT NULL DEFAULT 0
);

ALTER TABLE clients ADD COLUMN package_id uuid REFERENCES packages(id);
-- Short code the requester uses to track a request (and to link it to their LINE account).
ALTER TABLE clients ADD COLUMN request_code text UNIQUE;

INSERT INTO packages (name, description, price_satang, max_members, sort) VALUES
  ('Starter',  'ข้อมูลจำลอง: เหมาะกับทีมเล็ก',        99000,  5,   1),
  ('Team',     'ข้อมูลจำลอง: เหมาะกับทีมขนาดกลาง',   299000, 20,  2),
  ('Business', 'ข้อมูลจำลอง: เหมาะกับหลายทีม',        799000, 100, 3);
