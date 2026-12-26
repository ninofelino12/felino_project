const statusEl = document.getElementById("status");
const camImg = document.getElementById("cam");
const captureBtn = document.getElementById("captureBtn");
const uploadBtn = document.getElementById("uploadBtn");
const fileInput = document.getElementById("fileInput");
const loadNeonBtn = document.getElementById("loadNeonBtn");
const neonList = document.getElementById("neonList");
const hamburger = document.getElementById("hamburger");
const drawer = document.getElementById("drawer");
if (hamburger && drawer) {
  hamburger.addEventListener("click", () => drawer.classList.toggle("open"));
  drawer.querySelectorAll("a").forEach(a => {
    a.addEventListener("click", () => drawer.classList.remove("open"));
  });
}
const classSelect = document.getElementById("classSelect");
const newClassInput = document.getElementById("newClass");
const addClassBtn = document.getElementById("addClassBtn");
const canvas = document.getElementById("canvas");
const ctx = canvas.getContext("2d");
const gallery = document.getElementById("gallery");
const infoEl = document.getElementById("info");

const autoBtn = document.getElementById("autoBtn");
const confInput = document.getElementById("confInput");
const saveBtn = document.getElementById("saveBtn");
const undoBtn = document.getElementById("undoBtn");
const clearBtn = document.getElementById("clearBtn");

let classes = [];
let currentClass = 0;
let currentImage = null; // filename
let img = new Image();
let boxes = []; // {cls, x1,y1,x2,y2} in image pixels
let drawing = false;
let startPt = null;
let preview = null;
let imageW = 0, imageH = 0;

function setStatus(t){ statusEl.textContent = t; }

async function api(path, opts){ 
  const res = await fetch(path, opts);
  if(!res.ok){
    let msg = await res.text();
    try { const j = JSON.parse(msg); msg = j.error || j.message || msg; } catch(e) {}
    throw new Error(msg);
  }
  return res.json();
}

async function loadClasses(){
  const data = await api("/api/classes");
  classes = data.classes;
  renderClassSelect();
}

function renderClassSelect(){
  classSelect.innerHTML = "";
  classes.forEach((c, i) => {
    const o = document.createElement("option");
    o.value = i;
    o.textContent = `${i}: ${c}`;
    classSelect.appendChild(o);
  });
  if (currentClass >= classes.length) currentClass = 0;
  classSelect.value = currentClass;
}

classSelect.addEventListener("change", () => { currentClass = parseInt(classSelect.value,10); });

addClassBtn.addEventListener("click", async () => {
  const name = newClassInput.value.trim();
  if(!name) return;
  await api("/api/classes", {method:"POST", headers:{"Content-Type":"application/json"}, body: JSON.stringify({name})});
  newClassInput.value = "";
  await loadClasses();
});

async function loadImages(){
  const data = await api("/api/images");
  gallery.innerHTML = "";
  data.images.forEach(name => {
    const div = document.createElement("div");
    div.className = "thumb" + (name === currentImage ? " active" : "");
    const im = document.createElement("img");
    im.src = "/dataset/images/" + encodeURIComponent(name);
    const lab = document.createElement("div");
    lab.className = "name";
    lab.textContent = name;
    div.appendChild(im);
    div.appendChild(lab);
    div.addEventListener("click", () => selectImage(name));
    gallery.appendChild(div);
  });
}

function canvasCoords(e){
  const rect = canvas.getBoundingClientRect();
  const scaleX = canvas.width / rect.width;
  const scaleY = canvas.height / rect.height;
  return {
    x: (e.clientX - rect.left) * scaleX,
    y: (e.clientY - rect.top) * scaleY
  };
}

function draw(){
  ctx.clearRect(0,0,canvas.width,canvas.height);
  if (img.complete && img.naturalWidth) {
    ctx.drawImage(img, 0, 0);
  }
  // boxes
  boxes.forEach(b => {
    const color = colorForClass(b.cls);
    ctx.strokeStyle = color;
    ctx.lineWidth = 2;
    ctx.strokeRect(b.x1, b.y1, b.x2-b.x1, b.y2-b.y1);
    const baseLabel = (classes[b.cls] || b.cls) + "";
    const label = typeof b.conf === "number" ? `${baseLabel} ${(b.conf * 100).toFixed(0)}%` : baseLabel;
    ctx.fillStyle = color;
    ctx.font = "14px sans-serif";
    const tw = ctx.measureText(label).width;
    ctx.fillRect(b.x1, Math.max(0, b.y1-18), tw+6, 18);
    ctx.fillStyle = "#fff";
    ctx.fillText(label, b.x1+3, Math.max(12, b.y1-4));
  });
  if (preview) {
    ctx.strokeStyle = colorForClass(currentClass);
    ctx.setLineDash([6,4]);
    ctx.lineWidth = 2;
    ctx.strokeRect(preview.x1, preview.y1, preview.x2-preview.x1, preview.y2-preview.y1);
    ctx.setLineDash([]);
  }
}

function colorForClass(c){
  const colors = ["#ff5252","#ffeb3b","#69f0ae","#40c4ff","#e040fb","#ff9e40","#b2ff59","#82b1ff","#ff80ab","#ffd740"];
  return colors[(c||0) % colors.length];
}

canvas.addEventListener("mousedown", e => {
  if (!currentImage) return;
  drawing = true;
  const p = canvasCoords(e);
  startPt = p;
  preview = {x1:p.x, y1:p.y, x2:p.x, y2:p.y};
});

canvas.addEventListener("mousemove", e => {
  if (!drawing) return;
  const p = canvasCoords(e);
  preview.x2 = p.x;
  preview.y2 = p.y;
  draw();
});

canvas.addEventListener("mouseup", e => {
  if (!drawing) return;
  drawing = false;
  const p = canvasCoords(e);
  const x1 = Math.min(startPt.x, p.x);
  const y1 = Math.min(startPt.y, p.y);
  const x2 = Math.max(startPt.x, p.x);
  const y2 = Math.max(startPt.y, p.y);
  if ((x2-x1) > 5 && (y2-y1) > 5) {
    boxes.push({cls: currentClass, x1, y1, x2, y2});
  }
  preview = null;
  draw();
});

async function selectImage(name){
  currentImage = name;
  boxes = [];
  // load image
  img = new Image();
  img.onload = async () => {
    imageW = img.naturalWidth;
    imageH = img.naturalHeight;
    canvas.width = imageW;
    canvas.height = imageH;
    // load labels
    try {
      const data = await api("/api/labels/" + encodeURIComponent(name));
      boxes = (data.boxes||[]).map(b => ({
        cls: b.class_id,
        x1: b.xc * imageW - (b.w*imageW)/2,
        y1: b.yc * imageH - (b.h*imageH)/2,
        x2: b.xc * imageW + (b.w*imageW)/2,
        y2: b.yc * imageH + (b.h*imageH)/2,
      }));
    } catch(e){ console.error(e); }
    draw();
    infoEl.textContent = `Editing: ${name} (${imageW}x${imageH})`;
  };
  img.src = "/dataset/images/" + encodeURIComponent(name);
  await loadImages();
}

captureBtn.addEventListener("click", async () => {
  try {
    setStatus("Capturing...");
    const data = await api("/api/capture", {method:"POST"});
    await loadImages();
    await selectImage(data.name);
    setStatus("Captured " + data.name);
  } catch(e){ setStatus("Capture failed: " + e.message); }
});

uploadBtn.addEventListener("click", () => fileInput.click());
fileInput.addEventListener("change", async () => {
  const f = fileInput.files[0];
  if(!f) return;
  const fd = new FormData();
  fd.append("file", f);
  try {
    setStatus("Uploading...");
    const res = await fetch("/api/upload", {method:"POST", body: fd});
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || "Upload failed");
    }
    await loadImages();
    await selectImage(data.name);
    setStatus("Uploaded " + data.name);
  } catch(e){ setStatus("Upload failed: " + e.message); }
  fileInput.value = "";
});

autoBtn.addEventListener("click", async () => {
  if(!currentImage){ setStatus("No image selected"); return; }
  try {
    setStatus("Annotating...");
    const conf = confInput ? parseFloat(confInput.value) || 0.25 : 0.25;
    const data = await api("/api/annotate/" + encodeURIComponent(currentImage), {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({conf})
    });
    if (data.classes) {
      classes = data.classes;
      renderClassSelect();
    }
    const found = (data.boxes||[]).map(b => ({
      cls: b.class_id,
      x1: b.x1, y1: b.y1, x2: b.x2, y2: b.y2,
      conf: b.conf
    }));
    if (found.length === 0) {
      const usedConf = typeof data.conf === "number" ? data.conf : conf;
      const modelName = data.model || "model";
      setStatus(`0 boxes found (${modelName}, conf=${usedConf}) — coba turunkan Conf atau label manual`);
      return;
    }
    boxes = found;
    draw();
    setStatus(`Found ${boxes.length} boxes (conf=${data.conf ?? conf})`);
  } catch(e){
    const msg = e.message || "unknown error";
    let solution = "Check server logs and try again.";
    const low = msg.toLowerCase();
    if (low.includes("model not available") || low.includes("model") || low.includes("ultralytics") || low.includes(".pt")) {
      solution = "Install the model: set YOLO_MODEL_PATH in ../.env to a valid .pt file (e.g. yolo-labeling/models/yolov8n.pt), download the model, then restart the app.";
    } else if (low.includes("image not found") || low.includes("not found")) {
      solution = "Select a valid image first, or capture/import an image, then retry.";
    } else if (low.includes("database") || low.includes("neon")) {
      solution = "Check DATABASE_URL in ../.env and Neon connection, then retry.";
    } else if (low.includes("nnpack") || low.includes("unsupported hardware")) {
      solution = "This is a harmless CPU warning. Inference still runs on CPU; you can ignore it or disable NNPACK in the app (already done).";
    }
    setStatus("Annotate failed: " + msg);
    alert("Annotate failed: " + msg + "\n\nSolution: " + solution);
  }
});

saveBtn.addEventListener("click", async () => {
  if(!currentImage){ setStatus("No image selected"); return; }
  const normBoxes = boxes.map(b => {
    const x1 = Math.min(b.x1,b.x2), x2 = Math.max(b.x1,b.x2);
    const y1 = Math.min(b.y1,b.y2), y2 = Math.max(b.y1,b.y2);
    return {
      class_id: b.cls,
      x1, y1, x2, y2
    };
  });
  try {
    setStatus("Saving...");
    const data = await api("/api/labels/" + encodeURIComponent(currentImage), {
      method:"POST",
      headers:{"Content-Type":"application/json"},
      body: JSON.stringify({boxes: normBoxes})
    });
    setStatus(`Saved ${data.saved} labels`);
  } catch(e){ setStatus("Save failed: " + e.message); }
});

undoBtn.addEventListener("click", () => { boxes.pop(); draw(); });
clearBtn.addEventListener("click", () => { boxes = []; draw(); });

loadNeonBtn.addEventListener("click", async () => {
  try {
    setStatus("Loading Neon photos...");
    const data = await api("/api/neon/photos");
    neonList.innerHTML = "";
    (data.items || []).forEach(item => {
      const div = document.createElement("div");
      div.className = "neon-item";
      const img = document.createElement("img");
      img.src = "/api/neon/photo/" + encodeURIComponent(item.id);
      const info = document.createElement("div");
      info.textContent = item.id;
      const btn = document.createElement("button");
      btn.textContent = "Import";
      btn.addEventListener("click", async () => {
        try {
          setStatus("Importing " + item.id + "...");
          const res = await api("/api/neon/import/" + encodeURIComponent(item.id), {method:"POST"});
          await loadImages();
          await selectImage(res.name);
          setStatus("Imported " + res.name);
        } catch(e){ setStatus("Import failed: " + e.message); }
      });
      div.appendChild(img);
      div.appendChild(info);
      div.appendChild(btn);
      neonList.appendChild(div);
    });
    setStatus(`Loaded ${data.items ? data.items.length : 0} Neon photos`);
  } catch(e){ setStatus("Neon load failed: " + e.message); }
});

// init
(async function init(){
  await loadClasses();
  await loadImages();
  setStatus("Ready");
})();
