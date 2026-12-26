# Panduan Penggunaan YOLO Labeling

Aplikasi web ini digunakan untuk mengumpulkan gambar, memberi label bounding box berformat YOLO, melakukan auto-annotate dengan model YOLO, serta menyiapkan dataset untuk training model custom.

## 1. Menjalankan Aplikasi

Dari folder `yolo-labeling/`:

```bash
cd /home/ninofelino12/projects/yolo-labeling
./run.sh
```

Atau langsung dengan Python:

```bash
python3 main.py
```

Setelah berjalan, buka browser di:

- Lokal: `http://localhost:5000`
- Jika port diubah via `YOLO_PORT`: `http://localhost:<YOLO_PORT>`

Untuk menghentikan server yang berjalan di terminal, tekan `Ctrl+C`.

---

## 2. Konfigurasi (Opsional)

Konfigurasi dibaca dari `../.env` (root repo) dan dapat dioverride dengan `yolo-labeling/.env`:

| Variabel | Default | Fungsi |
| :--- | :--- | :--- |
| `YOLO_MODEL_PATH` | `./models/yolov8n.pt` | Path file model `.pt` (relatif terhadap `yolo-labeling/` atau absolut). |
| `YOLO_CONFIDENCE` | `0.25` | Threshold confidence default saat auto-annotate (`0.01`–`0.99`). |
| `YOLO_PORT` | `5000` | Port server web Flask. |
| `CAMERA_RTSP_URL` | *(kosong)* | URL stream kamera RTSP (jika diisi, diprioritaskan di atas webcam). |
| `CAMERA_INDEX` | `0` | Index webcam lokal (dipakai jika `CAMERA_RTSP_URL` kosong). |
| `DATABASE_URL` | *(kosong)* | URL PostgreSQL Neon untuk mengambil foto dari tabel `yolo.photos`. |

> Jika tidak ada kamera yang terhubung, preview kamera akan menampilkan gambar hitam bertuliskan `No camera available`. Anda tetap bisa memakai **Upload Image** atau **Load Neon Photos**.

---

## 3. Alur Penggunaan di Web UI

### A. Menambah Gambar
Di panel **Camera** ada 3 sumber gambar:
1. **Capture** — mengambil 1 frame dari kamera/RTSP.
2. **Upload Image** — mengunggah gambar dari perangkat (`.jpg`, `.jpeg`, `.png`, `.bmp`, `.webp`).
3. **Load Neon Photos** → **Import** — memuat daftar foto dari database Neon (`yolo.photos`) lalu mengimpor foto ke `dataset/images/`.

Semua gambar akan muncul di panel **Images** di sebelah kanan.

### B. Mengelola Kelas (`classes.txt`)
Di bagian **Classes**:
1. Pilih kelas aktif pada dropdown (format `id: nama_kelas`).
2. Untuk menambah kelas baru (mis. `esp8266`, `breadboard`, `gsm_module`), ketik nama di kolom `new class name` lalu klik **Add**.
3. Daftar kelas disimpan otomatis di `classes.txt` (urutan baris = `class_id`, dimulai dari `0`).

### C. Memberi Label Secara Manual
1. Klik salah satu thumbnail di panel **Images**.
2. Pilih kelas aktif pada dropdown **Classes**.
3. Klik dan tarik (*drag*) pada gambar di panel **Labeling** untuk menggambar kotak bounding box.
4. Gunakan **Undo** untuk menghapus kotak terakhir atau **Clear** untuk menghapus semua kotak pada gambar tersebut.
5. Klik **Save Labels** untuk menyimpan ke `dataset/labels/<nama_file>.txt`.

### D. Menggunakan Auto-annotate
1. Pilih gambar di panel **Images**.
2. Atur nilai **Conf** (default `0.25`):
   - Nilai lebih tinggi (mis. `0.50`): hanya deteksi yang sangat yakin.
   - Nilai lebih rendah (mis. `0.10`–`0.25`): menampilkan lebih banyak kandidat kotak (rawan salah deteksi).
3. Klik **Auto-annotate**.
   - Jika ditemukan objek, kotak beserta persentase confidence akan tampil di canvas dan kelas baru dari model otomatis ditambahkan ke `classes.txt`.
   - Jika hasilnya `0 boxes found`, kotak manual yang sudah ada **tidak dihapus**.
4. Periksa hasilnya (hapus/koreksi jika perlu), lalu **wajib klik `Save Labels`** agar tersimpan ke file `.txt`.

> **Catatan penting tentang `yolov8n.pt`:** Model bawaan ini dilatih pada dataset **COCO** (80 kelas umum: `person`, `bottle`, `laptop`, `cell phone`, dll.). Untuk objek khusus seperti PCB, ESP8266, breadboard, atau modul GSM/GPS, lakukan **label manual** terlebih dahulu lalu **train model custom** (lihat Bagian 5).

---

## 4. Format Output Dataset

Struktur folder:

- `dataset/images/` — file gambar.
- `dataset/labels/` — file label `.txt` dengan nama dasar (*stem*) sama dengan gambar.
- `classes.txt` — daftar kelas (1 baris = 1 kelas).

Format setiap baris di file `.txt` (koordinat dinormalisasi `0.0–1.0`):

```text
<class_id> <x_center> <y_center> <width> <height>
```

Contoh:

```text
0 0.512345 0.432100 0.200000 0.300000
```

Info struktur lebih lanjut tersedia di [NOTES.md](NOTES.md).

---

## 5. Melatih Model YOLO Custom (Agar Bisa Mengenali Objek Sendiri)

Setelah gambar dan label manual cukup terkumpul (idealnya minimal puluhan foto bervariasi per kelas):

1. Buat file `dataset/data.yaml`:

```yaml
path: /home/ninofelino12/projects/yolo-labeling/dataset
train: images
val: images

names:
  0: object
  1: esp8266
  2: breadboard
  3: gsm_module
```

*(Sesuaikan `names` dengan isi `classes.txt`. Untuk evaluasi lebih akurat, pisahkan sebagian gambar/label ke folder `val`.)*

2. Jalankan training dengan Ultralytics CLI:

```bash
yolo detect train model=models/yolov8n.pt data=dataset/data.yaml epochs=50 imgsz=640
```

3. Ambil file model hasil training (biasanya di `runs/detect/train/weights/best.pt`), salin ke `models/custom.pt` (atau langsung arahkan path-nya), lalu set di `.env`:

```env
YOLO_MODEL_PATH=./models/custom.pt
YOLO_CONFIDENCE=0.25
```

4. Restart aplikasi (`./run.sh`). Sekarang tombol **Auto-annotate** akan memakai model custom Anda.

Untuk langkah pasca-training lengkap, export ONNX, penyimpanan model ke skema Neon (`yolo.models`), dan implementasi Golang, lihat [PANDUAN_DEPLOY_GO.md](PANDUAN_DEPLOY_GO.md).

---

## 6. Pengujian Cepat via API (`curl`)

```bash
# Cek status server dan kamera
curl http://localhost:5000/api/health

# Daftar gambar
curl http://localhost:5000/api/images

# Auto-annotate dengan confidence tertentu
curl -X POST http://localhost:5000/api/annotate/img_5ccb1afd7f.jpg \
  -H "Content-Type: application/json" \
  -d '{"conf": 0.25}'
```

---

## 7. Troubleshooting

| Gejala | Penyebab & Solusi |
| :--- | :--- |
| `0 boxes found` saat Auto-annotate | Confidence terlalu tinggi atau objek tidak ada di 80 kelas COCO. Turunkan **Conf** (mis. `0.10`), gunakan gambar objek COCO untuk uji coba, atau label manual & train model custom. |
| `Model file not found` | Pastikan `models/yolov8n.pt` ada, atau perbaiki `YOLO_MODEL_PATH` di `.env`. |
| Preview kamera `No camera available` | Tidak ada webcam di `CAMERA_INDEX` atau URL `CAMERA_RTSP_URL` belum diisi/tidak dapat diakses. Gunakan **Upload Image** atau **Load Neon Photos**. |
| `DATABASE_URL is not set` / gagal muat Neon | Pastikan `DATABASE_URL` valid di `../.env` atau `.env` dan koneksi internet tersedia. |
| Request Auto-annotate pertama terasa lambat | Normal (sekitar 15–30 detik di CPU) karena `torch` dan model baru dimuat pertama kali ke memori; deteksi berikutnya jauh lebih cepat. |
| `Upload failed` | Pastikan file adalah gambar valid (`.jpg`, `.jpeg`, `.png`, `.bmp`, `.webp`). |
