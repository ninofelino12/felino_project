# Team Project (Monorepo)

Satu repo untuk 4 komponen, masing-masing dimiliki oleh satu anggota tim.

## Struktur

- `camera/` - Aplikasi kamera (Go) - User 1
- `yolo-labeling/` - Aplikasi labeling YOLO (Python) - User 2
- `backend/` - Backend (User 3)
- `api/` - API, membaca `.env` bersama (User 4)

## Setup

1. Salin `.env.example` menjadi `.env` dan isi nilainya.
2. Masuk ke folder komponen masing-masing dan jalankan sesuai README-nya.

## Aturan

- Jangan commit `.env`. Commit hanya `.env.example`.
- Buat branch fitur, merge via Pull Request.
- Minimal satu review sebelum merge ke `main`.
