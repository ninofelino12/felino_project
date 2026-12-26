# PRD: YOLO Labeling

## 1. Ringkasan Produk

YOLO Labeling adalah aplikasi web lokal berbasis Python (Flask) dan Ultralytics YOLOv8 untuk mengumpulkan gambar, mengelola kelas objek, memberi label bounding box berformat YOLO (manual maupun auto-annotate), serta menyiapkan dataset untuk training model custom.

Aplikasi ini menjadi penghubung antara pengumpulan foto di **YOLO Camera** (`../camera/`, tabel `yolo.photos`) dengan tahap training (`yolo detect train`), penyimpanan model (`yolo.models`), dan inferensi di backend Golang (hasil disimpan ke `yolo.labels`).

## 2. Tujuan

- Menyediakan UI web yang ringan untuk melabeli gambar dengan bounding box berformat YOLO.
- Mendukung tiga sumber gambar: kamera lokal/RTSP, upload file, dan impor dari Neon PostgreSQL (`yolo.photos`).
- Mempercepat pelabelan melalui **Auto-annotate** menggunakan model `.pt` dengan kontrol threshold confidence (**Conf**) langsung dari UI.
- Menyiapkan dataset bersih (`dataset/images/`, `dataset/labels/`, `classes.txt`) untuk training model custom.
- Mendukung alur pasca-training (evaluasi, active learning, export ONNX, upload ke `yolo.models`) agar model dapat dijalankan dari Golang.

## 3. Target Pengguna dan Platform

- Pengguna utama: developer/engineer yang menyiapkan dataset deteksi objek custom (termasuk komponen elektronik/IoT seperti ESP8266/NodeMCU, breadboard, dan modul GSM/GPS).
- Platform: dijalankan lokal (Linux/desktop) melalui browser modern, responsif untuk layar desktop maupun mobile (hamburger menu pada lebar `<= 900px`).

## 4. Ruang Lingkup Fitur

### 4.1 Sumber Gambar (Panel Camera)
- **Camera preview** (`/video_feed`, stream MJPEG) dari webcam lokal (`CAMERA_INDEX`) atau RTSP (`CAMERA_RTSP_URL`). Jika kamera tidak tersedia, tampilkan placeholder `No camera available`.
- **Capture**: menyimpan satu frame kamera ke `dataset/images/`.
- **Upload Image**: unggah file gambar valid (`.jpg`, `.jpeg`, `.png`, `.bmp`, `.webp`); file tidak valid ditolak dan tidak disimpan.
- **Neon (camera DB)**:
  - **Load Neon Photos** membaca daftar foto dari `yolo.photos` (`DATABASE_URL`).
  - **Import** menyalin gambar dari Neon ke `dataset/images/` dan memvalidasinya dengan OpenCV.

### 4.2 Manajemen Kelas (`classes.txt`)
- Dropdown daftar kelas aktif (`id: nama_kelas`, 0-indexed).
- Tambah kelas custom baru melalui tombol **Add**; otomatis disimpan ke `classes.txt`.
- Auto-annotate menambahkan kelas baru dari model jika ada objek terdeteksi.

### 4.3 Pelabelan & Auto-annotate (Panel Labeling)
- **Manual labeling**: pilih gambar → pilih kelas → *drag* pada canvas untuk menggambar bounding box.
- **Auto-annotate**: menjalankan prediksi YOLOv8 pada gambar terpilih dengan nilai **Conf** yang bisa diatur di UI (`0.01`–`0.99`, default `0.25`).
  - Menampilkan persentase confidence pada label bounding box.
  - Jika hasil `0 boxes found`, tampilkan pesan informatif tanpa menghapus box manual yang sudah ada.
- **Undo** menghapus kotak terakhir; **Clear** menghapus seluruh kotak pada canvas.
- **Save Labels** menyimpan kotak ke `dataset/labels/<stem>.txt` dalam format YOLO ternormalisasi (`0.0–1.0`).

### 4.4 Galeri (Panel Images)
- Menampilkan semua gambar lokal dari `dataset/images/` dalam grid thumbnail.
- Klik thumbnail untuk memuat gambar beserta label `.txt` yang sudah ada.

## 5. Arsitektur Teknis

- **Backend**: Python 3, Flask, OpenCV (`cv2`), NumPy, PyTorch (CPU, NNPACK dinonaktifkan), Ultralytics YOLOv8, `python-dotenv`, `psycopg2-binary`.
- **Frontend**: HTML, CSS, JavaScript vanilla (`templates/index.html`, `static/app.js`, `static/style.css`).
- **Penyimpanan lokal**:
  - `dataset/images/` — gambar (`.jpg`, `.jpeg`, `.png`, `.bmp`, `.webp`).
  - `dataset/labels/` — file label `<stem>.txt`.
  - `classes.txt` — daftar kelas (1 baris = 1 kelas).
  - `models/yolov8n.pt` (atau model custom via `YOLO_MODEL_PATH`).
- **Database (opsional)**: Neon PostgreSQL (`schema: yolo`), terhubung melalui `DATABASE_URL` di `../.env` atau `.env`.

## 6. Konfigurasi (`.env`)

Konfigurasi dibaca dari `../.env` (root repo) dan dapat dioverride oleh `yolo-labeling/.env`:

| Variabel | Default | Keterangan |
| :--- | :--- | :--- |
| `YOLO_MODEL_PATH` | `./models/yolov8n.pt` | Path file model `.pt` (relatif atau absolut). |
| `YOLO_CONFIDENCE` | `0.25` | Ambang confidence default auto-annotate (`0.01`–`0.99`). |
| `YOLO_PORT` | `5000` | Port server Flask. |
| `CAMERA_RTSP_URL` | *(kosong)* | URL RTSP (opsional, diprioritaskan di atas webcam). |
| `CAMERA_INDEX` | `0` | Index webcam lokal. |
| `DATABASE_URL` | *(kosong)* | URL PostgreSQL Neon untuk impor foto dari `yolo.photos`. |

## 7. Format Data & Integrasi Database Neon (`yolo`)

### 7.1 Format Label YOLO (`.txt`)

```text
<class_id> <x_center> <y_center> <width> <height>
```

Semua koordinat dinormalisasi ke rentang `0.0–1.0`. Satu baris mewakili satu bounding box.

### 7.2 Integrasi Skema Neon `yolo`

- **`yolo.photos`** *(sudah ada)* — sumber gambar yang dapat diimpor ke `yolo-labeling/`.
- **`yolo.labels`** *(sudah ada)* — target penyimpanan hasil deteksi dari pipeline Golang (`photo_id`, `class_id`, `label`, `confidence`, `x_min`, `y_min`, `x_max`, `y_max`, `created_at`; opsional `model_id`).
- **`yolo.models`** *(rencana)* — registry model hasil training (`name`, `version`, `format`, `imgsz`, `conf_default`, `classes` JSONB, `metrics` JSONB, `model_sha256`, `model_bytes` BYTEA / `model_url`, `is_active`, `created_at`).

Detail SQL, script uploader, dan loader Golang terdokumentasi di [PANDUAN_DEPLOY_GO.md](PANDUAN_DEPLOY_GO.md).

## 8. Endpoint API

| Method & Path | Fungsi |
| :--- | :--- |
| `GET /` | Halaman UI utama. |
| `GET /video_feed` | Stream MJPEG kamera. |
| `GET /dataset/images/<name>` | Mengambil file gambar dataset lokal. |
| `GET /api/images` | Daftar gambar lokal. |
| `POST /api/capture` | Mengambil 1 frame kamera ke dataset. |
| `POST /api/upload` | Mengunggah gambar (validasi dengan OpenCV). |
| `GET/POST /api/classes` | Membaca atau menambah kelas ke `classes.txt`. |
| `GET/POST /api/labels/<name>` | Membaca atau menyimpan label YOLO (konversi pixel → normalized). |
| `POST /api/annotate/<name>` | Auto-annotate dengan YOLO; menerima `conf` opsional via JSON body/query param, mengembalikan `boxes`, `classes`, `conf`, dan `model`. |
| `GET /api/neon/photos` | Daftar foto dari `yolo.photos` (`limit`, `offset`). |
| `GET /api/neon/photo/<photo_id>` | Mengambil bytes gambar dari `yolo.photos`. |
| `POST /api/neon/import/<photo_id>` | Mengimpor foto Neon ke `dataset/images/`. |
| `GET /api/health` | Status server dan ketersediaan kamera. |

## 9. Alur End-to-End: Labeling → Training → Deploy Golang

1. **Kumpulkan gambar** dari `camera/` (`yolo.photos`), upload, atau capture langsung.
2. **Labeling & Auto-annotate** di `yolo-labeling/` (`classes.txt` + `dataset/labels/*.txt`).
3. **Training custom** dengan Ultralytics CLI:
   ```bash
   yolo detect train model=models/yolov8n.pt data=dataset/data.yaml epochs=50 imgsz=640
   ```
4. **Evaluasi** `runs/detect/train/weights/best.pt` (`results.png`, `confusion_matrix.png`, `yolo detect val`).
5. **Active learning** *(opsional)*: arahkan `YOLO_MODEL_PATH=./models/custom.pt` untuk mempercepat pelabelan batch berikutnya.
6. **Export ONNX**:
   ```bash
   yolo export model=runs/detect/train/weights/best.pt format=onnx imgsz=640 opset=12 simplify=True
   ```
7. **Distribusi ke Golang**: unggah `best.onnx` + `classes.txt` + metrik + SHA-256 ke `yolo.models` (`is_active = TRUE`), atau simpan ke object storage jika file besar. Backend Golang meng-cache model lokal berdasarkan `model_sha256`, menjalankan inferensi (ONNX Runtime / GoCV / fallback API Python), lalu menyimpan deteksi ke `yolo.labels`.

## 10. Keamanan & Privasi

- `DATABASE_URL` dan secret lainnya hanya dibaca di backend dari `.env`; jangan dikirim ke frontend atau di-commit ke git.
- `dataset/`, `models/`, dan `.env` diabaikan git.
- Upload dan impor gambar divalidasi dengan `cv2.imread` / `cv2.imdecode` sebelum disimpan.
- Gunakan query parameterized saat mengakses Neon PostgreSQL.

## 11. Acceptance Criteria

1. Server berjalan melalui `./run.sh` atau `python3 main.py` di port `YOLO_PORT` (default `5000`).
2. `GET /api/health` mengembalikan `{"status": "ok", ...}`.
3. Tidak ada error JavaScript di browser dan tidak ada karakter nyasar pada HTML/JS/CSS.
4. Capture, Upload, dan Import Neon hanya menyimpan gambar valid ke `dataset/images/`.
5. Pengguna dapat menambah kelas custom, menggambar/undo/clear box, dan menyimpan label YOLO `.txt` ternormalisasi.
6. Auto-annotate bekerja dengan parameter `Conf` dari UI (`0.01`–`0.99`), menampilkan confidence pada box, dan tidak menghapus box manual saat hasil `0 boxes`.
7. File `classes.txt` tidak berubah jika auto-annotate menghasilkan `0 boxes`.
8. Kegagalan koneksi Neon atau file model yang hilang ditangani dengan pesan error yang jelas (tanpa `UnboundLocalError` dan tanpa mengunci error model secara permanen).

## 12. Di Luar Ruang Lingkup

- Menjalankan training langsung dari tombol di web UI (training dijalankan via Ultralytics CLI).
- Autentikasi multi-user (aplikasi ditujukan untuk penggunaan lokal).
- Penyimpanan otomatis label ke Neon (label disimpan lokal di `dataset/labels/`; `yolo.labels` diisi oleh pipeline inferensi Golang).
- Object storage untuk model/foto berukuran besar.

## 13. Keputusan Produk

- Aplikasi berjalan lokal di `http://localhost:5000` menggunakan Flask + YOLOv8.
- Model default `models/yolov8n.pt` (COCO, 80 kelas) digunakan untuk uji coba awal; deteksi objek custom (mis. komponen PCB/IoT) menggunakan model hasil training sendiri.
- Threshold confidence default diturunkan dari `0.5` ke `0.25` (standar Ultralytics) dan dapat diubah langsung di UI.
- Output final training adalah `best.pt` → diekspor ke `best.onnx` → dikonsumsi Golang melalui tabel `yolo.models` (cache lokal SHA-256) dengan hasil deteksi disimpan di `yolo.labels`.
- Referensi terkait: [PANDUAN.md](PANDUAN.md), [PANDUAN_DEPLOY_GO.md](PANDUAN_DEPLOY_GO.md), [NOTES.md](NOTES.md), dan [../camera/prd.md](../camera/prd.md).
