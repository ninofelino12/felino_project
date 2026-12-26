package main

import (
	"context"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"strings"

	"admin/internal/auth"
	"admin/internal/config"
	"admin/internal/database"
	"admin/internal/handlers"
	"admin/internal/users"
)

//go:embed all:web
var webFS embed.FS

//go:embed all:migrations
var migFS embed.FS

func serveFile(w http.ResponseWriter, r *http.Request, sub fs.FS, name string) {
	http.ServeFileFS(w, r, sub, name)
}

func main() {
	cfg := config.Load()

	var db *database.DB
	var repo *users.Repository
	if cfg.DatabaseURL != "" {
		ctx := context.Background()
		d, err := database.Connect(ctx, cfg.DatabaseURL)
		if err != nil {
			log.Printf("database connect failed: %v", err)
		} else {
			db = d
			repo = users.NewRepository(db.Pool)
			if data, err := migFS.ReadFile("migrations/001_create_res_users.sql"); err == nil {
				if _, err := db.Pool.Exec(ctx, string(data)); err != nil {
					log.Printf("migration failed: %v", err)
				}
			}
			list, _ := repo.List(ctx)
			if len(list) == 0 {
				if err := repo.Create(ctx, "admin", "Administrator", "admin", 0); err != nil {
					log.Printf("seed admin failed: %v", err)
				} else {
					log.Println("seeded default admin user: admin / admin")
				}
			}
		}
	}

	defer func() {
		if db != nil {
			db.Close()
		}
	}()

	sess := auth.NewStore()
	deps := &handlers.Deps{Users: repo, Session: sess}

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()

	fileServer := http.FileServer(http.FS(sub))
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if _, ok := deps.CurrentUser(r); ok {
			http.Redirect(w, r, "/admin", http.StatusFound)
		} else {
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	})

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			serveFile(w, r, sub, "login.html")
			return
		}
		deps.Login(w, r)
	})

	mux.HandleFunc("/admin", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := deps.CurrentUser(r); !ok {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		serveFile(w, r, sub, "admin.html")
	})

	mux.HandleFunc("/api/logout", deps.Logout)
	mux.HandleFunc("/api/me", deps.Me)
	mux.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			deps.UsersList(w, r)
		case http.MethodPost:
			deps.UsersCreate(w, r)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/users/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/password") {
			deps.UserPassword(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/active") {
			deps.UserToggle(w, r)
			return
		}
		http.NotFound(w, r)
	})

	log.Printf("admin listening on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, mux); err != nil {
		log.Fatal(err)
	}
}
