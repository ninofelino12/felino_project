# SKILL.md - Standar Project Felino

## 1. Tujuan

File ini mendefinisikan standar yang wajib dipakai oleh semua aplikasi dalam repo ini:
- Design UI mobile minimalis modern dengan hamburger menu.
- Penamaan tabel dan field mengikuti konvensi Odoo, termasuk field wajib Odoo.

## 2. Standar UI (Mobile Minimalis Modern)

### 2.1 Prinsip
- Mobile-first. Layout dibuat untuk layar kecil dulu, lalu diperluas ke desktop.
- Minimalis: sedikit elemen, banyak ruang kosong, fokus pada konten.
- Modern: sudut membulat (8-12px), bayangan lembut, warna netral (putih/abu) + satu warna aksen.
- Font sistem atau satu font sans-serif. Ukuran dasar 16px.
- Ikon sederhana (outline). Hindari gambar berat.

### 2.2 Hamburger Menu (wajib)
- Setiap halaman punya navbar atas dengan tombol hamburger (☰) di kiri atau kanan.
- Hamburger membuka drawer/sidebar dari sisi kiri.
- Drawer berisi: logo/nama app, daftar menu, profil user, tombol logout.
- Drawer menutup saat klik di luar atau pilih menu.
- Di desktop (>=768px), drawer bisa menjadi sidebar tetap (collapsible).

### 2.3 Komponen wajib
- Navbar atas: hamburger, judul halaman, aksi cepat (kanan).
- Konten: card putih dengan radius 12px, padding 16px.
- Tombol: tinggi min 44px (touch target), radius 8px.
- Form: label di atas input, input tinggi 44px, border abu muda.
- Tabel data: di mobile tampil sebagai list card (bukan tabel horizontal scroll) kecuali data padat.
- Loading: skeleton atau spinner kecil.
- Empty state: teks singkat + tombol aksi.
- Toast/notifikasi: pojok atas atau bawah, hilang otomatis.

### 2.4 Warna (default)
- Background: #F8F9FA
- Card: #FFFFFF
- Teks utama: #1F2937
- Teks sekunder: #6B7280
- Aksen: #2563EB (biru) atau sesuaikan brand.
- Border: #E5E7EB
- Sukses: #10B981, Peringatan: #F59E0B, Error: #EF4444.

### 2.5 Responsif
- Breakpoint: mobile <768px, tablet 768-1024px, desktop >1024px.
- Touch target minimal 44x44px.
- Hindari hover-only interaction.

## 3. Standar Penamaan Database (Odoo-style)

### 3.1 Nama tabel
- Snake case, huruf kecil, bentuk tunggal sesuai model Odoo (contoh: `res_partner`, `sale_order`, `yolo_photo`).
- Modul prefix bila perlu: `yolo_photo`, `yolo_label`.
- Nama tabel tidak jamak (Odoo memakai singular).

### 3.2 Nama field
- Snake case, huruf kecil (contoh: `first_name`, `create_date`).
- Field relasi: `<nama>_id` (many2one) atau `<nama>_ids` (one2many/many2many).
- Field boolean: prefix `is_` atau `has_` (contoh: `is_active`), atau nama Odoo standar `active`.
- Field tanggal/waktu: suffix `_date` atau `_datetime`.
- Field uang: suffix `_amount` atau `_price`.

### 3.3 Field Odoo wajib (setiap tabel)
Setiap tabel wajib memiliki field berikut:

| Field | Tipe | Keterangan |
|---|---|---|
| `id` | integer (PK, auto) | Identitas unik baris |
| `create_uid` | integer (FK user) | User yang membuat record |
| `create_date` | timestamp | Waktu record dibuat |
| `write_uid` | integer (FK user) | User yang terakhir mengubah |
| `write_date` | timestamp | Waktu terakhir diubah |

### 3.4 Field Odoo yang disarankan (bila relevan)
- `name` (varchar): nama tampilan record.
- `active` (boolean, default true): soft delete / arsip.
- `state` (varchar): status alur (draft, confirmed, done, cancelled).
- `sequence` (integer): urutan tampil.
- `company_id` (integer FK): multi-company.
- `currency_id` (integer FK): mata uang.

### 3.5 Timestamps
- Gunakan UTC untuk semua timestamp.
- Format: `timestamp without time zone` atau `timestamptz` (prefer `timestamptz`).

### 3.6 Contoh tabel

```sql
CREATE TABLE yolo_photo (
    id          SERIAL PRIMARY KEY,
    name        VARCHAR(255),
    active      BOOLEAN DEFAULT TRUE,
    state       VARCHAR(32) DEFAULT 'draft',
    create_uid  INTEGER,
    create_date TIMESTAMPTZ DEFAULT NOW(),
    write_uid   INTEGER,
    write_date  TIMESTAMPTZ DEFAULT NOW()
);
```

## 4. Standar API

- Endpoint REST, JSON.
- Path: `/api/<resource>` (plural, snake/kebab).
- Response sukses: `{ "data": ..., "meta": ... }`.
- Response error: `{ "error": { "code": "...", "message": "..." } }`.
- HTTP status standar (200, 201, 400, 401, 403, 404, 500).
- Paginasi: `?page=1&limit=20`.

## 5. Standar Kode

- Satu komponen = satu folder per aplikasi.
- Konfigurasi via `.env` (shared di root).
- Jangan commit `.env`.
- Commit pesan singkat dalam bahasa Indonesia atau Inggris.

## 6. Checklist sebelum merge

- [ ] UI mobile-first dengan hamburger menu.
- [ ] Tabel punya field Odoo wajib (id, create_uid, create_date, write_uid, write_date).
- [ ] Nama tabel/field snake_case.
- [ ] Build/lint lulus.
- [ ] `.env.example` diperbarui jika ada variabel baru.
