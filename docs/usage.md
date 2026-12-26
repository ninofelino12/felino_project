# Cara Pemakaian Project

## 1. Persiapan awal

1. Clone repo:
   ```
   git clone <url-repo>
   cd <nama-repo>
   ```
2. Salin file env:
   ```
   cp .env.example .env
   ```
3. Isi nilai di `.env` (password, API key, URL kamera, dll).
4. Jangan commit `.env`. Hanya `.env.example` yang dicommit.

## 2. Menjalankan tiap komponen

### camera/ (Go) - User 1

Aplikasi web kamera (yolo-camera). Port default 8080.

```
cd camera
./run.sh
```

Atau:

```
cd camera
go run .
```

Variabel env: `DATABASE_URL` (opsional, Neon), `PORT` (default 8080). Baca `../.env` via run.sh.

### admin/ (Go) - Admin

Aplikasi admin untuk mengelola user dan password. Port default 8081.

```
cd admin
./run.sh
```

Buka `http://localhost:8081`. Login default: `admin` / `admin` (ubah setelah masuk).

Variabel env: `DATABASE_URL` (wajib, Neon), `ADMIN_PORT` (default 8081).

### yolo-labeling/ (Python) - User 2

```
cd yolo-labeling
python -m venv .venv
source .venv/bin/activate   # Windows: .venv\Scripts\activate
pip install -r requirements.txt
python main.py
```

Aplikasi membaca `../.env` (YOLO_MODEL_PATH, YOLO_CONFIDENCE).

### backend/ (User 3)

Belum ada kode. Tambahkan kode di folder ini. Baca konfigurasi dari `../.env`.

### api/ (User 4)

Belum ada kode. Tambahkan kode di folder ini. Baca konfigurasi dari `../.env`
(API_PORT, API_KEY, DB_*).

## 3. Alur kerja tim (4 user)

1. Buat branch fitur: `git checkout -b feature/<nama>`.
2. Kerjakan di folder milik Anda.
3. Commit dan push: `git push origin feature/<nama>`.
4. Buat Pull Request ke `main`.
5. Minimal 1 review sebelum merge.
6. Setelah merge, tarik perubahan: `git pull origin main`.

## 4. Aturan penting

- Jangan commit `.env`.
- Jangan commit file model besar (`*.pt`) atau binary.
- Satu PR = satu komponen / satu fitur.
- Update `.env.example` jika menambah variabel env baru.

## 5. Troubleshooting

- "no .env file found": pastikan `.env` ada di root project, bukan di folder komponen.
- Port bentrok: ubah `API_PORT` di `.env`.
- Modul Go tidak ditemukan: jalankan `go mod tidy` di folder `camera/`.
