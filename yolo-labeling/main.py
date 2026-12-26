import os
import io
import json
import time
import threading
import uuid
from pathlib import Path

from dotenv import load_dotenv

BASE_DIR = Path(__file__).resolve().parent

# Load shared .env from project root (and optional local .env)
load_dotenv(BASE_DIR.parent / ".env")
load_dotenv(BASE_DIR / ".env", override=True)

import cv2
import numpy as np
from flask import (
    Flask,
    Response,
    request,
    jsonify,
    send_from_directory,
    render_template,
)

DATASET_DIR = BASE_DIR / "dataset"
IMG_DIR = DATASET_DIR / "images"
LBL_DIR = DATASET_DIR / "labels"
CLASSES_FILE = BASE_DIR / "classes.txt"

IMG_DIR.mkdir(parents=True, exist_ok=True)
LBL_DIR.mkdir(parents=True, exist_ok=True)

MODEL_PATH_RAW = os.getenv("YOLO_MODEL_PATH", "./models/yolov8n.pt")
MODEL_PATH = str((BASE_DIR / MODEL_PATH_RAW).resolve()) if not os.path.isabs(MODEL_PATH_RAW) else MODEL_PATH_RAW
CONF = float(os.getenv("YOLO_CONFIDENCE", "0.25"))
CAMERA_RTSP_URL = os.getenv("CAMERA_RTSP_URL", "").strip()
try:
    CAMERA_INDEX = int(os.getenv("CAMERA_INDEX", "0"))
except ValueError:
    CAMERA_INDEX = 0
PORT = int(os.getenv("YOLO_PORT", "5000"))

app = Flask(__name__, template_folder="templates", static_folder="static")

# ---------- Classes ----------
DEFAULT_CLASSES = ["object"]


def load_classes():
    if CLASSES_FILE.exists():
        lines = [l.strip() for l in CLASSES_FILE.read_text().splitlines()]
        classes = [l for l in lines if l]
        if classes:
            return classes
    return list(DEFAULT_CLASSES)


def save_classes(classes):
    CLASSES_FILE.write_text("\n".join(classes) + "\n")


# ---------- Camera ----------
_camera = None
_camera_lock = threading.Lock()
_camera_failed = False


def _open_camera():
    global _camera, _camera_failed
    if _camera is not None:
        return _camera
    if _camera_failed:
        return None
    try:
        if CAMERA_RTSP_URL:
            cap = cv2.VideoCapture(CAMERA_RTSP_URL)
        else:
            cap = cv2.VideoCapture(CAMERA_INDEX)
    except Exception:
        cap = None
    if cap is None or not cap.isOpened():
        if cap is not None:
            cap.release()
        _camera_failed = True
        _camera = None
        return None
    _camera = cap
    return _camera


def get_frame():
    global _camera, _camera_failed
    with _camera_lock:
        cap = _open_camera()
        if cap is None:
            img = np.zeros((480, 640, 3), dtype=np.uint8)
            cv2.putText(
                img,
                "No camera available",
                (150, 240),
                cv2.FONT_HERSHEY_SIMPLEX,
                1.0,
                (200, 200, 200),
                2,
            )
            return img
        ok, frame = cap.read()
        if not ok or frame is None:
            # try reopen once
            try:
                cap.release()
            except Exception:
                pass
            _camera = None
            _camera_failed = False
            cap = _open_camera()
            if cap is not None:
                ok, frame = cap.read()
            if not ok or frame is None:
                img = np.zeros((480, 640, 3), dtype=np.uint8)
                cv2.putText(
                    img,
                    "Camera read failed",
                    (150, 240),
                    cv2.FONT_HERSHEY_SIMPLEX,
                    1.0,
                    (200, 200, 200),
                    2,
                )
                return img
        return frame


def gen_frames():
    while True:
        frame = get_frame()
        ok, buf = cv2.imencode(".jpg", frame)
        if not ok:
            time.sleep(0.1)
            continue
        yield (
            b"--frame\r\n"
            b"Content-Type: image/jpeg\r\n\r\n" + buf.tobytes() + b"\r\n"
        )
        time.sleep(0.05)


# ---------- Model ----------
_model = None
_model_error = None


def get_model():
    global _model, _model_error
    if _model is not None:
        return _model
    if not Path(MODEL_PATH).exists():
        _model_error = f"Model file not found: {MODEL_PATH}"
        return None
    try:
        import os as _os
        _os.environ.setdefault("TORCH_CPP_LOG_LEVEL", "ERROR")
        import torch
        try:
            torch.backends.nnpack.enabled = False
        except Exception:
            pass
        from ultralytics import YOLO

        _model = YOLO(MODEL_PATH)
        _model_error = None
    except Exception as e:
        _model_error = str(e)
        _model = None
    return _model


# ---------- Helpers ----------
def image_path(name):
    return IMG_DIR / name


def label_path_for(image_name):
    stem = Path(image_name).stem
    return LBL_DIR / (stem + ".txt")


def read_labels(image_name):
    lp = label_path_for(image_name)
    boxes = []
    w, h = image_size(image_name)
    if not lp.exists():
        return boxes, w, h
    for line in lp.read_text().splitlines():
        parts = line.strip().split()
        if len(parts) != 5:
            continue
        try:
            cls = int(parts[0])
            xc, yc, bw, bh = (float(x) for x in parts[1:])
        except ValueError:
            continue
        boxes.append({"class_id": cls, "xc": xc, "yc": yc, "w": bw, "h": bh})
    return boxes, w, h


def image_size(image_name):
    p = image_path(image_name)
    if not p.exists():
        return 0, 0
    img = cv2.imread(str(p))
    if img is None:
        return 0, 0
    h, w = img.shape[:2]
    return w, h


def save_labels(image_name, boxes):
    # boxes: list of {class_id, xc, yc, w, h} normalized
    lp = label_path_for(image_name)
    lines = []
    for b in boxes:
        lines.append(
            f"{int(b['class_id'])} "
            f"{float(b['xc']):.6f} {float(b['yc']):.6f} "
            f"{float(b['w']):.6f} {float(b['h']):.6f}"
        )
    lp.write_text("\n".join(lines) + ("\n" if lines else ""))


def new_image_name():
    return f"img_{uuid.uuid4().hex[:10]}.jpg"


# ---------- Neon (PostgreSQL) ----------
def neon_available():
    if not os.getenv("DATABASE_URL", "").strip():
        return None, "DATABASE_URL is not set"
    try:
        import psycopg2  # noqa: F401
    except Exception as e:
        return False, f"psycopg2 is not installed: {e}"
    return True, None


def neon_connect():
    """Open a Neon connection. Returns None when there is no DATABASE_URL."""
    url = os.getenv("DATABASE_URL", "").strip()
    if not url:
        return None
    conn = None
    try:
        import psycopg2

        conn = psycopg2.connect(url)
        # Check the connection now, so a bad URL fails here and not later.
        conn.cursor().execute("SELECT 1")
        return conn
    except Exception:
        if conn is not None:
            try:
                conn.close()
            except Exception:
                pass
        return None



def neon_list(limit=50, offset=0):
    """Return photo rows, or None when the database cannot be reached."""
    conn = neon_connect()
    print("DEBUG neon_list: connected", file=__import__("sys").stderr)
    if conn is None:
        return None
    try:
        cur = conn.cursor()
        try:
            cur.execute(
                """SELECT id, tanggal, gps, mode, tag, (photo IS NOT NULL), created_at
                   FROM yolo.photos ORDER BY created_at DESC LIMIT %s OFFSET %s""",
                (limit, offset),
            )
            rows = cur.fetchall()
        finally:
            cur.close()
        out = []
        for r in rows:
            out.append(
                {
                    "id": r[0],
                    "tanggal": r[1].isoformat() if r[1] is not None else None,
                    "gps": r[2],
                    "mode": r[3],
                    "tag": r[4],
                    "has_photo": bool(r[5]),
                    "created_at": r[6].isoformat() if r[6] is not None else None,
                }
            )
        return out
    except Exception:
        return None
    finally:
        try:
            conn.close()
        except Exception:
            pass

def neon_get_photo(photo_id):
    conn = None
    try:
        conn = neon_connect()
        if conn is None:
            return None
        cur = conn.cursor()
        cur.execute("SELECT photo FROM yolo.photos WHERE id = %s", (photo_id,))
        row = cur.fetchone()
        cur.close()
        if not row or not row[0]:
            return None
        return bytes(row[0])
    except Exception:
        return None
    finally:
        if conn is not None:
            try:
                conn.close()
            except Exception:
                pass


# ---------- Routes ----------
@app.route("/")
def index():
    return render_template("index.html")


@app.route("/video_feed")
def video_feed():
    return Response(
        gen_frames(), mimetype="multipart/x-mixed-replace; boundary=frame"
    )


@app.route("/dataset/images/<path:name>")
def serve_image(name):
    return send_from_directory(str(IMG_DIR), name)


@app.route("/api/images")
def api_images():
    names = sorted(
        [p.name for p in IMG_DIR.iterdir() if p.suffix.lower() in (".jpg", ".jpeg", ".png", ".bmp", ".webp")]
    )
    return jsonify({"images": names})


@app.route("/api/capture", methods=["POST"])
def api_capture():
    frame = get_frame()
    name = new_image_name()
    cv2.imwrite(str(image_path(name)), frame)
    return jsonify({"name": name})


@app.route("/api/upload", methods=["POST"])
def api_upload():
    if "file" not in request.files:
        return jsonify({"error": "no file"}), 400
    f = request.files["file"]
    if not f.filename:
        return jsonify({"error": "empty filename"}), 400
    ext = Path(f.filename).suffix.lower() or ".jpg"
    if ext not in (".jpg", ".jpeg", ".png", ".bmp", ".webp"):
        ext = ".jpg"
    name = f"img_{uuid.uuid4().hex[:10]}{ext}"
    f.save(str(image_path(name)))
    # Validate the file. Some uploads are not real images; drop them so
    # the list and annotate endpoints never show a broken file.
    if cv2.imread(str(image_path(name))) is None:
        image_path(name).unlink(missing_ok=True)
        return jsonify({"error": "file is not a valid image"}), 400
    return jsonify({"name": name})


@app.route("/api/classes", methods=["GET", "POST"])
def api_classes():
    classes = load_classes()
    if request.method == "POST":
        data = request.get_json(silent=True) or {}
        name = (data.get("name") or "").strip()
        if name and name not in classes:
            classes.append(name)
            save_classes(classes)
    return jsonify({"classes": classes})


@app.route("/api/labels/<path:name>", methods=["GET", "POST"])
def api_labels(name):
    if request.method == "GET":
        boxes, w, h = read_labels(name)
        return jsonify({"width": w, "height": h, "boxes": boxes})
    data = request.get_json(silent=True) or {}
    boxes = data.get("boxes", [])
    # convert pixel boxes to normalized if needed
    w, h = image_size(name)
    norm_boxes = []
    for b in boxes:
        if "xc" in b:
            norm_boxes.append(b)
            continue
        # pixel coords
        x1, y1 = float(b["x1"]), float(b["y1"])
        x2, y2 = float(b["x2"]), float(b["y2"])
        if w <= 0 or h <= 0:
            continue
        xc = ((x1 + x2) / 2.0) / w
        yc = ((y1 + y2) / 2.0) / h
        bw = abs(x2 - x1) / w
        bh = abs(y2 - y1) / h
        norm_boxes.append(
            {
                "class_id": int(b["class_id"]),
                "xc": xc,
                "yc": yc,
                "w": bw,
                "h": bh,
            }
        )
    save_labels(name, norm_boxes)
    return jsonify({"saved": len(norm_boxes)})


@app.route("/api/annotate/<path:name>", methods=["POST"])
def api_annotate(name):
    model = get_model()
    if model is None:
        err = _model_error or "model not available"
        return jsonify({"error": err}), 500
    p = image_path(name)
    if not p.exists():
        return jsonify({"error": "image not found"}), 404
    data = request.get_json(silent=True) or {}
    conf_raw = data.get("conf", request.args.get("conf", CONF))
    try:
        used_conf = float(conf_raw)
    except (TypeError, ValueError):
        used_conf = CONF
    used_conf = max(0.01, min(0.99, used_conf))
    img = cv2.imread(str(p))
    if img is None:
        return jsonify({"error": "image file is not readable"}), 400
    try:
        results = model.predict(source=str(p), conf=used_conf, verbose=False)
    except Exception as e:
        return jsonify({"error": str(e)}), 500
    classes = load_classes()
    # Map detected model class names into our classes list.
    boxes = []
    for r in results:
        if r.boxes is None:
            continue
        for box in r.boxes:
            xyxy = box.xyxy[0].tolist()
            cls_id = int(box.cls[0].item()) if box.cls is not None else 0
            conf = float(box.conf[0].item()) if box.conf is not None else 0.0
            try:
                model_name = model.names.get(cls_id, str(cls_id))
            except Exception:
                model_name = str(cls_id)
            if model_name not in classes:
                classes.append(model_name)
            cid = classes.index(model_name)
            boxes.append(
                {
                    "class_id": cid,
                    "class_name": model_name,
                    "x1": float(xyxy[0]),
                    "y1": float(xyxy[1]),
                    "x2": float(xyxy[2]),
                    "y2": float(xyxy[3]),
                    "conf": conf,
                }
            )
    if boxes:
        save_classes(classes)
    return jsonify(
        {
            "boxes": boxes,
            "classes": classes,
            "conf": used_conf,
            "model": Path(MODEL_PATH).name,
        }
    )


@app.route("/api/neon/photos")
def api_neon_photos():
    ok, reason = neon_available()
    if not ok:
        return jsonify({"error": reason}), 503
    limit = request.args.get("limit", 50, type=int)
    offset = request.args.get("offset", 0, type=int)
    items = neon_list(limit, offset)
    if items is None:
        return jsonify({"error": "database is not available"}), 503
    return jsonify({"items": items})


@app.route("/api/neon/photo/<path:photo_id>")
def api_neon_photo(photo_id):
    ok, reason = neon_available()
    if not ok:
        return jsonify({"error": reason}), 503
    data = neon_get_photo(photo_id)
    if not data:
        return jsonify({"error": "photo not found"}), 404
    return Response(data, mimetype="image/jpeg")


@app.route("/api/neon/import/<path:photo_id>", methods=["POST"])
def api_neon_import(photo_id):
    ok, reason = neon_available()
    if not ok:
        return jsonify({"error": reason}), 503
    data = neon_get_photo(photo_id)
    if not data:
        return jsonify({"error": "photo not found"}), 404
    # Decode the image. Refuse files OpenCV cannot read so the dataset
    # never contains broken images.
    arr = np.frombuffer(data, dtype=np.uint8)
    img = cv2.imdecode(arr, cv2.IMREAD_COLOR)
    if img is None:
        return jsonify({"error": "stored photo is not a valid image"}), 400
    name = new_image_name()
    if not cv2.imwrite(str(image_path(name)), img):
        return jsonify({"error": "could not save image"}), 500
    return jsonify({"name": name, "photo_id": photo_id})


@app.route("/api/health")
def health():
    return jsonify({"status": "ok", "camera": _open_camera() is not None})


if __name__ == "__main__":
    print(f"YOLO labeling web app starting on http://localhost:{PORT}")
    print(f"Model: {MODEL_PATH} conf={CONF}")
    app.run(host="0.0.0.0", port=PORT, debug=False, threaded=True)
