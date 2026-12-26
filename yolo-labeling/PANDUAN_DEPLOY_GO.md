# Panduan Pasca-Training YOLO, Database Neon (`yolo`), dan Implementasi Golang

Dokumen ini menjelaskan langkah setelah `yolo detect train` selesai, struktur hasil akhir training, penyimpanan model ke skema database `yolo` di Neon PostgreSQL, serta cara Golang memuat model dan menyimpan hasil deteksi ke tabel.

---

## 1. Hasil Akhir `yolo detect train`

Semua output training disimpan di folder `runs/detect/train/` (atau `train2`, `train3`, dst.):

- **`weights/best.pt`** — **hasil akhir utama** (bobot model dengan performa validasi terbaik).
- `weights/last.pt` — bobot di epoch terakhir (untuk lanjut training dengan `resume=True`).
- `results.png` — grafik loss dan metrik per epoch.
- `confusion_matrix.png` — matriks kesalahan antar kelas.
- `PR_curve.png` — kurva Precision-Recall.
- `results.csv` — tabel metrik numerik per epoch.
- `val_batch*_pred.jpg` — contoh visual hasil prediksi pada data validasi.

---

## 2. Langkah Setelah Training Selesai

### A. Evaluasi Kualitas Model
Periksa `results.png` dan `confusion_matrix.png`, atau jalankan validasi ulang:

```bash
yolo detect val model=runs/detect/train/weights/best.pt data=dataset/data.yaml
```

Metrik utama yang dilihat: `Precision`, `Recall`, `mAP50`, dan `mAP50-95`.
Jika performa belum memuaskan:
- Tambah variasi foto (sudut, pencahayaan, jarak).
- Perbaiki label yang kurang presisi.
- Hapus foto blur/duplikat, lalu train ulang.

### B. Uji Prediksi pada Gambar Baru

```bash
yolo detect predict model=runs/detect/train/weights/best.pt source=path/gambar_baru.jpg conf=0.25
```

### C. Active Learning di Web Labeling (Opsional)
Salin `best.pt` ke `models/custom.pt`, ubah `.env`:

```env
YOLO_MODEL_PATH=./models/custom.pt
YOLO_CONFIDENCE=0.25
```

Lalu restart aplikasi (`./run.sh`) agar **Auto-annotate** membantu melabeli batch data berikutnya.

### D. Export ke Format ONNX (Untuk Golang)

```bash
yolo export model=runs/detect/train/weights/best.pt format=onnx imgsz=640 opset=12 simplify=True
```

Hasil akhirnya: **`best.onnx`**.
Pastikan urutan kelas di `classes.txt` disimpan bersama model ini karena output `class_id` bergantung pada urutan tersebut.

---

## 3. Skema Database Neon (`yolo`)

Tabel yang **sudah ada** di skema `yolo`:

- **`yolo.photos`**: `id`, `tanggal`, `gps`, `mode`, `photo` (`bytea`), `created_at`, `tag`
- **`yolo.labels`**: `id`, `photo_id`, `class_id`, `label`, `confidence`, `x_min`, `y_min`, `x_max`, `y_max`, `created_at`

Untuk menyimpan model hasil training + metadata kelas + metrik, tambahkan tabel **`yolo.models`**:

```sql
CREATE TABLE IF NOT EXISTS yolo.models (
  id            BIGSERIAL PRIMARY KEY,
  name          TEXT NOT NULL,                 -- mis: 'pcb-detector'
  version       TEXT NOT NULL,                 -- mis: 'v1'
  format        TEXT NOT NULL DEFAULT 'onnx',  -- 'onnx' atau 'pt'
  imgsz         INTEGER NOT NULL DEFAULT 640,
  conf_default  REAL NOT NULL DEFAULT 0.25,
  classes       JSONB NOT NULL,                -- ["object","esp8266","breadboard","gsm_module"]
  metrics       JSONB,                         -- {"mAP50":0.87,"mAP50_95":0.62,"epochs":50}
  model_sha256  TEXT NOT NULL,                 -- kunci cache lokal di Go
  model_bytes   BYTEA,                         -- isi file best.onnx (wajar jika < ~20 MB)
  model_url     TEXT,                          -- alternatif jika file di object storage (R2/S3/GCS)
  is_active     BOOLEAN NOT NULL DEFAULT FALSE,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (name, version)
);

CREATE INDEX IF NOT EXISTS idx_yolo_models_active
  ON yolo.models (is_active, created_at DESC);
```

*(Opsional)* Lacak versi model pembuat label pada `yolo.labels`:

```sql
ALTER TABLE yolo.labels
  ADD COLUMN IF NOT EXISTS model_id BIGINT REFERENCES yolo.models(id);
```

### Catatan `BYTEA` vs Object Storage
- Model **`yolov8n`** (`best.pt` ~6,5 MB / `best.onnx` ~12 MB) masih wajar disimpan langsung di kolom `model_bytes` (`BYTEA`), sama seperti `photo` di `yolo.photos`.
- Model lebih besar (`yolov8s`/`m`/`l` > 25–100 MB) sebaiknya ditaruh di object storage (R2/S3/GCS) dan database hanya menyimpan `model_url` + `model_sha256`.
- **Aturan penting:** Aplikasi Golang **jangan** membaca `model_bytes` di setiap request deteksi. Cek metadata aktif saja, unduh ke cache lokal sekali berdasarkan `model_sha256`, lalu load model sekali ke memori.

---

## 4. Script Python Upload Model ke `yolo.models`

Contoh script `upload_model.py` untuk mengunggah `best.onnx` + `classes.txt` ke Neon:

```python
import hashlib
import json
import os
from pathlib import Path

import psycopg2
from dotenv import load_dotenv

load_dotenv("../.env")
load_dotenv(".env", override=True)

def upload_model(
    onnx_path: str,
    classes_path: str,
    name: str,
    version: str,
    imgsz: int = 640,
    conf_default: float = 0.25,
    metrics: dict | None = None,
    activate: bool = True,
):
    data = Path(onnx_path).read_bytes()
    sha256 = hashlib.sha256(data).hexdigest()
    classes = [l.strip() for l in Path(classes_path).read_text().splitlines() if l.strip()]

    conn = psycopg2.connect(os.environ["DATABASE_URL"])
    try:
        with conn, conn.cursor() as cur:
            if activate:
                cur.execute("UPDATE yolo.models SET is_active = FALSE WHERE name = %s", (name,))
            cur.execute(
                """
                INSERT INTO yolo.models
                  (name, version, format, imgsz, conf_default, classes, metrics, model_sha256, model_bytes, is_active)
                VALUES (%s, %s, 'onnx', %s, %s, %s::jsonb, %s::jsonb, %s, %s, %s)
                ON CONFLICT (name, version) DO UPDATE SET
                  imgsz = EXCLUDED.imgsz,
                  conf_default = EXCLUDED.conf_default,
                  classes = EXCLUDED.classes,
                  metrics = EXCLUDED.metrics,
                  model_sha256 = EXCLUDED.model_sha256,
                  model_bytes = EXCLUDED.model_bytes,
                  is_active = EXCLUDED.is_active
                """,
                (
                    name,
                    version,
                    imgsz,
                    conf_default,
                    json.dumps(classes),
                    json.dumps(metrics or {}),
                    sha256,
                    psycopg2.Binary(data),
                    activate,
                ),
            )
    finally:
        conn.close()
    print(f"Uploaded {name}:{version} ({len(data)} bytes, sha256={sha256[:12]}...)")

if __name__ == "__main__":
    upload_model(
        onnx_path="runs/detect/train/weights/best.onnx",
        classes_path="classes.txt",
        name="pcb-detector",
        version="v1",
        metrics={"epochs": 50},
    )
```

---

## 5. Implementasi di Golang

### Pilihan Arsitektur

| Opsi | Stack | Kelebihan | Kekurangan |
| :--- | :--- | :--- | :--- |
| **A. Native Go + ONNX Runtime** *(rekomendasi)* | `github.com/yalue/onnxruntime_go` + `libonnxruntime.so` | Cepat, tanpa Python saat production | Perlu preprocessing & NMS di Go |
| **B. Go + OpenCV (GoCV)** | `gocv.io/x/gocv` (`ReadNetFromONNX` + `NMSBoxes`) | Cocok untuk streaming kamera/RTSP di Go | Instalasi OpenCV C++ cukup berat |
| **C. Go → API Python** | Go `net/http` → Flask/FastAPI (`best.pt`) | Paling cepat dibangun | Harus menjalankan 2 service (Go + Python) |

### Alur Go + Tabel `yolo`

1. **Ambil metadata model aktif** dari `yolo.models`:
   ```sql
   SELECT id, name, version, imgsz, conf_default, classes, model_sha256
   FROM yolo.models
   WHERE is_active = TRUE
   ORDER BY created_at DESC
   LIMIT 1;
   ```
2. **Cache file model di disk lokal** (mis. `models_cache/<sha256>.onnx`):
   - Jika file sudah ada & hash cocok → langsung load.
   - Jika belum ada → baru jalankan `SELECT model_bytes FROM yolo.models WHERE id = $1` (atau download dari `model_url`), verifikasi SHA-256, lalu tulis ke disk.
3. **Jalankan inferensi ONNX** sekali per gambar:
   - Input tensor: `float32` shape `[1, 3, 640, 640]` (NCHW, RGB, dibagi `255.0`).
   - Output tensor YOLOv8: `float32` shape `[1, 4 + numClasses, 8400]`.
   - Channel `0..3` = `cx, cy, w, h` dalam ruang `640×640`; channel `4..4+C-1` = skor kelas.
4. **Simpan hasil deteksi ke `yolo.labels`**:
   ```sql
   INSERT INTO yolo.labels
     (photo_id, class_id, label, confidence, x_min, y_min, x_max, y_max)
   VALUES ($1, $2, $3, $4, $5, $6, $7, $8);
   ```

### Contoh Query Model & Cache di Golang (`database/sql`)

```go
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type ActiveModel struct {
	ID          int64
	Name        string
	Version     string
	ImgSz       int
	ConfDefault float32
	Classes     []string
	SHA256      string
	LocalPath   string
}

func LoadActiveModel(db *sql.DB, cacheDir string) (*ActiveModel, error) {
	var m ActiveModel
	var classesJSON []byte

	err := db.QueryRow(`
		SELECT id, name, version, imgsz, conf_default, classes, model_sha256
		FROM yolo.models
		WHERE is_active = TRUE
		ORDER BY created_at DESC
		LIMIT 1
	`).Scan(&m.ID, &m.Name, &m.Version, &m.ImgSz, &m.ConfDefault, &classesJSON, &m.SHA256)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(classesJSON, &m.Classes); err != nil {
		return nil, fmt.Errorf("parse classes json: %w", err)
	}

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return nil, err
	}
	m.LocalPath = filepath.Join(cacheDir, m.SHA256+".onnx")

	// Pakai cache lokal jika sudah ada
	if _, err := os.Stat(m.LocalPath); err == nil {
		return &m, nil
	}

	// Unduh binary hanya saat belum ada di cache
	var modelBytes []byte
	if err := db.QueryRow(`SELECT model_bytes FROM yolo.models WHERE id = $1`, m.ID).Scan(&modelBytes); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(modelBytes)
	if hex.EncodeToString(sum[:]) != m.SHA256 {
		return nil, fmt.Errorf("sha256 mismatch for model %s:%s", m.Name, m.Version)
	}
	if err := os.WriteFile(m.LocalPath, modelBytes, 0o644); err != nil {
		return nil, err
	}
	return &m, nil
}

func SaveDetections(db *sql.DB, photoID string, dets []Detection) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO yolo.labels
		  (photo_id, class_id, label, confidence, x_min, y_min, x_max, y_max)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, d := range dets {
		if _, err := stmt.Exec(
			photoID, d.ClassID, d.Label, d.Conf,
			int(d.X1), int(d.Y1), int(d.X2), int(d.Y2),
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
```

### Contoh Post-Processing Output YOLOv8 & NMS di Golang

```go
package main

import (
	"math"
	"sort"
)

type Detection struct {
	ClassID int
	Label   string
	Conf    float32
	X1, Y1  float32
	X2, Y2  float32
}

// ParseYOLOv8Output memproses output tensor datar shape [1, 4+numClasses, numBoxes] (biasanya 8400).
// scaleX/scaleY di atas mengasumsikan resize langsung ke inputSize x inputSize;
// jika memakai letterbox, kurangi offset padding terlebih dahulu lalu bagi faktor skala letterbox.
func ParseYOLOv8Output(
	out []float32,
	numClasses, numBoxes int,
	origW, origH int,
	inputSize int,
	confThresh, iouThresh float32,
	labels []string,
) []Detection {
	scaleX := float32(origW) / float32(inputSize)
	scaleY := float32(origH) / float32(inputSize)

	var candidates []Detection
	for i := 0; i < numBoxes; i++ {
		bestClass := -1
		var bestScore float32

		for c := 0; c < numClasses; c++ {
			score := out[(4+c)*numBoxes+i]
			if score > bestScore {
				bestScore = score
				bestClass = c
			}
		}
		if bestScore < confThresh {
			continue
		}

		cx := out[0*numBoxes+i]
		cy := out[1*numBoxes+i]
		w := out[2*numBoxes+i]
		h := out[3*numBoxes+i]

		label := ""
		if bestClass >= 0 && bestClass < len(labels) {
			label = labels[bestClass]
		}
		candidates = append(candidates, Detection{
			ClassID: bestClass,
			Label:   label,
			Conf:    bestScore,
			X1:      (cx - w/2) * scaleX,
			Y1:      (cy - h/2) * scaleY,
			X2:      (cx + w/2) * scaleX,
			Y2:      (cy + h/2) * scaleY,
		})
	}
	return nms(candidates, iouThresh)
}

func iou(a, b Detection) float32 {
	x1 := float32(math.Max(float64(a.X1), float64(b.X1)))
	y1 := float32(math.Max(float64(a.Y1), float64(b.Y1)))
	x2 := float32(math.Min(float64(a.X2), float64(b.X2)))
	y2 := float32(math.Min(float64(a.Y2), float64(b.Y2)))

	interW := float32(math.Max(0, float64(x2-x1)))
	interH := float32(math.Max(0, float64(y2-y1)))
	inter := interW * interH

	areaA := (a.X2 - a.X1) * (a.Y2 - a.Y1)
	areaB := (b.X2 - b.X1) * (b.Y2 - b.Y1)
	union := areaA + areaB - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

func nms(dets []Detection, iouThresh float32) []Detection {
	sort.Slice(dets, func(i, j int) bool {
		return dets[i].Conf > dets[j].Conf
	})
	var kept []Detection
	for _, d := range dets {
		suppress := false
		for _, k := range kept {
			if d.ClassID == k.ClassID && iou(d, k) > iouThresh {
				suppress = true
				break
			}
		}
		if !suppress {
			kept = append(kept, d)
		}
	}
	return kept
}
```

---

## 6. Keuntungan Alur Ini

- **Update model tanpa compile ulang Golang:** unggah versi `v2` ke `yolo.models` dengan `is_active = TRUE`.
- **Rollback cepat:** aktifkan kembali versi `v1`.
- **Kelas selalu sinkron:** array `classes` JSONB tersimpan satu paket dengan binary modelnya.
- **Alur data terpusat:** `yolo.photos` (input) → `yolo.models` (model) → `yolo.labels` (output).

Lihat juga [PANDUAN.md](PANDUAN.md) untuk penggunaan web labeling dan [NOTES.md](NOTES.md) untuk format dataset lokal.
