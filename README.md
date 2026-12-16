# Ricemary

### Deskripsi 

Ricemary adalah aplikasi web restoran nasi uduk dengan sistem order online dan level akses serta privilege berbeda untuk owner, admin, member, dan non-member.

---

### Hak Akses & Role Pengguna

| Role | Hak Akses & Fitur |
| :--- | :--- |
| **Non-Member (Guest)** | Melihat preview menu, menjelajahi daftar menu lengkap, menambah item ke cart, melakukan checkout tanpa diskon, dan mendaftar akun baru. |
| **Member** | Semua akses Non-Member, ditambah diskon 5% pada setiap checkout, melihat riwayat pesanan pribadi, serta membatalkan pesanan yang masih berstatus `pending`. |
| **Admin** | Semua akses Member, ditambah dashboard manajemen menu CRUD dan dashboard manajemen pesanan seluruh pelanggan untuk memperbarui status pesanan. |
| **Owner** | Semua akses Admin, ditambah dashboard manajemen pengguna untuk membuat akun baru, mengubah role pengguna, dan menghapus akun. |

---

### Fitur Utama & Implementasi Teknis

1. **CRUD Tabel Relasional (`db_nasiuduk`)**
   - Relasi kategori dan menu (`categories` → `menu_items`) dengan proteksi foreign key.
   - Relasi transaksi pesanan (`users`, `orders`, `order_items`, `menu_items`) menggunakan transaksi SQL (`BEGIN` / `COMMIT`).

2. **Integrasi External API (`external_api.go`)**
   - Mengambil data cuaca real-time Surabaya dari Open-Meteo API untuk menyesuaikan estimasi waktu pengantaran, lengkap dengan cache 10 menit.

3. **Secured JSON REST API (`api.go`)**
   - Menyediakan endpoint JSON (`/api/login`, `/api/me`, `/api/logout`, `/api/menus`, `/api/orders`) untuk klien eksternal.
   * Dilindungi cek sesi login (`401`), pembatasan role (`403`), validasi `X-CSRF-Token`, validasi input JSON ketat, serta perhitungan harga dan diskon 5% di sisi server.

4. **Security Hardening (`security.go`, `auth.go`)**
   * Hashing password dengan `bcrypt` dan manajemen sesi memakai cookie `HttpOnly` (`SameSite=Lax`).
   * Proteksi CSRF pada seluruh form dan API, serta rate limiter login berbasis IP untuk mencegah brute-force.
   * Security headers (`CSP`, `X-Frame-Options`, `X-Content-Type-Options`), batas ukuran request `1 MB`, dan prepared statements (`?`) untuk mencegah SQL Injection.