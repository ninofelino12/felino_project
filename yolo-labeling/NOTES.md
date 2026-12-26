# Catatan Data (YOLO Labeling)

Folder ini menyimpan semua data yang dipakai aplikasi labeling.

## Struktur Folder

- `yolo-labeling/`
  - `dataset/`
    - `images/` : file gambar (`.jpg`, `.jpeg`, `.png`, `.bmp`, `.webp`).
    - `labels/` : file label YOLO dengan nama yang sama dengan gambar (stem sama), ekstensi `.txt`.
  - `classes.txt` : daftar nama kelas, satu kelas per baris. Urutan baris = id kelas (mulai 0).
  - `models/` : file model YOLO (contoh `yolov8n.pt`). Diabaikan git.
  - `templates/`, `static/` : UI web.

## Format Label YOLO

Setiap baris di file `.txt` mewakili satu bounding box:

```
class_id x_center y_center width height
```

- Semua nilai koordinat dinormalisasi ke rentang 0.0 - 1.0.
- `x_center`, `y_center` = pusat box.
- `width`, `height` = lebar dan tinggi box.
- Satu baris per box. File kosong berarti tidak ada label.

Contoh:

```
0 0.512345 0.432100 0.200000 0.300000
1 0.120000 0.800000 0.150000 0.100000
```

## Penamaan Gambar

- Capture kamera / upload / import Neon: `img_<10 hex>.jpg` (atau ekstensi sesuai upload).
- Label file: `img_<10 hex>.txt` dengan stem yang sama.

## Kelas (classes.txt)

- Baris 1 = kelas id 0, baris 2 = id 1, dst.
- Default bila file kosong/tidak ada: `object` (id 0).
- Auto-annotate dapat menambah kelas baru dari nama model YOLO dan menyimpannya kembali ke `classes.txt`.

## Sumber Data Gambar

1. Kamera (RTSP atau index webcam). Jika tidak ada, placeholder 640x480.
2. Upload file dari browser.
3. Import dari Neon (PostgreSQL):
   - Tabel: `yolo.photos`
   - Kolom yang dibaca: `id`, `tanggal`, `gps`, `mode`, `tag`, `photo` (bytes), `created_at`.
   - Endpoint daftar: `GET /api/neon/photos?limit=&offset=`
   - Endpoint gambar: `GET /api/neon/photo/<id>`
   - Endpoint import: `POST /api/neon/import/<id>` menyimpan foto ke `dataset/images/`.

## Konfigurasi (.env root)

- `YOLO_MODEL_PATH` : path model (default `./models/yolov8n.pt`).
- `YOLO_CONFIDENCE` : ambang confidence auto-annotate (default `0.5`).
- `DATABASE_URL` : koneksi PostgreSQL (Neon) untuk import foto.
- `CAMERA_RTSP_URL` : URL RTSP (opsional).
- `CAMERA_INDEX` : index webcam (default `0`).
- `YOLO_PORT` : port server (default `5000`).

## Endpoint Penting

- `GET /` : UI.
- `GET /video_feed` : stream MJPEG kamera.
- `GET /api/images` : daftar gambar lokal.
- `POST /api/capture` : ambil frame kamera.
- `POST /api/upload` : upload gambar.
- `GET/POST /api/classes` : baca/tambah kelas.
- `GET/POST /api/labels/<name>` : baca/simpan label (pixel diubah ke normalized).
- `POST /api/annotate/<name>` : auto-annotate dengan YOLO.
- `GET /api/neon/photos` : daftar foto Neon.
- `GET /api/neon/photo/<id>` : gambar foto Neon.
- `POST /api/neon/import/<id>` : import foto Neon ke dataset.
- `GET /api/health` : status.

## Catatan

- `dataset/` diabaikan git (lihat `.gitignore`).
- File model besar dan `.env` tidak boleh di-commit.
- Peringatan NNPACK ("Unsupported hardware") dari PyTorch bersifat tidak berbahaya; aplikasi menonaktifkan NNPACK agar log bersih dan inferensi tetap jalan di CPU.
- Label disimpan lokal; Neon hanya sumber gambar, bukan label.