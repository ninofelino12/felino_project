import os
from dotenv import load_dotenv

# Load shared .env from project root
load_dotenv("../.env")

def main():
    model_path = os.getenv("YOLO_MODEL_PATH", "./models/yolov8n.pt")
    conf = float(os.getenv("YOLO_CONFIDENCE", "0.5"))
    print(f"YOLO labeling started. model={model_path} conf={conf}")
    # TODO: implement labeling UI

if __name__ == "__main__":
    main()
