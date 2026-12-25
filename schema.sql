CREATE DATABASE IF NOT EXISTS sanatorium CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE sanatorium;
CREATE TABLE IF NOT EXISTS guests (
  id INT AUTO_INCREMENT PRIMARY KEY,
  full_name VARCHAR(100) NOT NULL,
  phone VARCHAR(30) NOT NULL
);
CREATE TABLE IF NOT EXISTS rooms (
  id INT AUTO_INCREMENT PRIMARY KEY,
  room_number VARCHAR(20) NOT NULL UNIQUE,
  room_type VARCHAR(60) NOT NULL,
  daily_rate DECIMAL(10,2) NOT NULL CHECK(daily_rate >= 0)
);
CREATE TABLE IF NOT EXISTS procedures (
  id INT AUTO_INCREMENT PRIMARY KEY,
  title VARCHAR(100) NOT NULL,
  price DECIMAL(10,2) NOT NULL CHECK(price >= 0)
);
CREATE TABLE IF NOT EXISTS bookings (
  id INT AUTO_INCREMENT PRIMARY KEY,
  guest_id INT NOT NULL,
  room_id INT NOT NULL,
  check_in DATE NOT NULL,
  check_out DATE NOT NULL,
  CHECK(check_out > check_in),
  FOREIGN KEY(guest_id) REFERENCES guests(id),
  FOREIGN KEY(room_id) REFERENCES rooms(id)
);
CREATE TABLE IF NOT EXISTS appointments (
  id INT AUTO_INCREMENT PRIMARY KEY,
  booking_id INT NOT NULL,
  procedure_id INT NOT NULL,
  visit_date DATE NOT NULL,
  FOREIGN KEY(booking_id) REFERENCES bookings(id),
  FOREIGN KEY(procedure_id) REFERENCES procedures(id)
);
INSERT IGNORE INTO guests(id,full_name,phone) VALUES
  (1,'Олена Коваль','0500000001'),(2,'Іван Бондар','0500000002'),(3,'Марія Лисенко','0500000003');
INSERT IGNORE INTO rooms(id,room_number,room_type,daily_rate) VALUES
  (1,'101','Стандарт',900),(2,'102','Комфорт',1200),(3,'201','Люкс',1800);
INSERT IGNORE INTO procedures(id,title,price) VALUES
  (1,'Лікувальний масаж',450),(2,'Гідротерапія',350),(3,'ЛФК',250);
INSERT IGNORE INTO bookings(id,guest_id,room_id,check_in,check_out) VALUES
  (1,1,1,'2026-12-20','2026-12-27'),(2,2,2,'2026-12-21','2026-12-28'),(3,3,1,'2027-01-02','2027-01-07');
INSERT IGNORE INTO appointments(id,booking_id,procedure_id,visit_date) VALUES
  (1,1,1,'2026-12-21'),(2,1,2,'2026-12-22'),(3,2,1,'2026-12-23');
