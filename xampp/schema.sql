CREATE DATABASE db_nasiuduk CHARACTER SET utf8mb4;
USE db_nasiuduk;

CREATE TABLE users (
  id INT AUTO_INCREMENT PRIMARY KEY,
  username VARCHAR(50) NOT NULL UNIQUE,
  password VARCHAR(255) NOT NULL,
  full_name VARCHAR(100) NOT NULL,
  phone VARCHAR(20) NOT NULL DEFAULT '',
  role ENUM('owner','admin','member') NOT NULL DEFAULT 'member',
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE categories (
  id INT AUTO_INCREMENT PRIMARY KEY,
  name VARCHAR(50) NOT NULL UNIQUE
);

CREATE TABLE menu_items (
  id INT AUTO_INCREMENT PRIMARY KEY,
  category_id INT NOT NULL,
  name VARCHAR(100) NOT NULL,
  description VARCHAR(255) NOT NULL DEFAULT '',
  price INT NOT NULL,
  is_available TINYINT(1) NOT NULL DEFAULT 1,
  CONSTRAINT fk_menu_category FOREIGN KEY (category_id)
    REFERENCES categories(id) ON DELETE RESTRICT
);

CREATE TABLE orders (
  id INT AUTO_INCREMENT PRIMARY KEY,
  user_id INT NULL,
  customer_name VARCHAR(100) NOT NULL,
  phone VARCHAR(20) NOT NULL,
  address VARCHAR(255) NOT NULL,
  status ENUM('pending','confirmed','cooking','delivered','cancelled')
         NOT NULL DEFAULT 'pending',
  total INT NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT fk_order_user FOREIGN KEY (user_id)
    REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE order_items (
  id INT AUTO_INCREMENT PRIMARY KEY,
  order_id INT NOT NULL,
  menu_item_id INT NOT NULL,
  qty INT NOT NULL,
  unit_price INT NOT NULL,
  CONSTRAINT fk_oi_order FOREIGN KEY (order_id)
    REFERENCES orders(id) ON DELETE CASCADE,
  CONSTRAINT fk_oi_menu FOREIGN KEY (menu_item_id)
    REFERENCES menu_items(id) ON DELETE RESTRICT
);

INSERT INTO categories (name) VALUES ('Makanan'), ('Lauk'), ('Minuman');

INSERT INTO menu_items (category_id, name, description, price) VALUES
(1, 'Nasi Uduk Komplit', 'Nasi uduk, ayam, tempe orek, telur, sambal', 25000),
(1, 'Nasi Uduk Polos', 'Nasi uduk dengan sambal dan bawang goreng', 8000),
(2, 'Ayam Goreng', 'Ayam goreng bumbu kuning', 15000),
(2, 'Tempe Orek', 'Tempe orek manis pedas', 5000),
(2, 'Telur Dadar', 'Telur dadar tebal', 6000),
(3, 'Es Teh Manis', 'Teh manis dingin', 5000);