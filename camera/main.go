package main

import (
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

func main() {
	// Load .env from project root (parent of camera/)
	if err := godotenv.Load("../.env"); err != nil {
		log.Println("no .env file found, using environment")
	}

	rtsp := os.Getenv("CAMERA_RTSP_URL")
	fmt.Println("Camera app started. RTSP:", rtsp)
	// TODO: implement camera capture
}
