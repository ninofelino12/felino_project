# Deploy Kamera ke Vercel

## URL produksi

https://camera-ivory-pi.vercel.app

## Deploy manual (CLI)

Dari folder `camera/`:

```
cd camera
vercel          # preview
vercel --prod   # production
```

## Environment variables di Vercel

Set di dashboard Vercel (Project → Settings → Environment Variables) atau CLI:

```
vercel env add DATABASE_URL
vercel env add PORT
```

`DATABASE_URL` opsional (Neon PostgreSQL). `PORT` default 8080 (Vercel mengatur port sendiri).

## Auto deploy dari GitHub (monorepo)

1. Buka project di Vercel → Settings → Git.
2. Connect repository `ninofelino12/felino_project`.
3. Set Root Directory = `camera`.
4. Set Environment Variables.
5. Setiap push ke `main` (via PR) akan trigger deploy.

## Cara pemakaian folder camera/

1. Salin env: `cp .env.example .env` di root project, isi `DATABASE_URL` jika perlu.
2. Jalankan lokal: `cd camera && ./run.sh`.
3. Buka `http://localhost:8080`.
4. Deploy: lihat bagian deploy manual di atas.
5. Migration DB: jalankan `migrations/001_create_yolo_photos.sql` di Neon sebelum pakai fitur foto.
