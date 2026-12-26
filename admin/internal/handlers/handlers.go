package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"admin/internal/auth"
	"admin/internal/users"
)

type Deps struct {
	Users   *users.Repository
	Session *auth.Store
}

func (d *Deps) currentUser(r *http.Request) (int, bool) {
	c, err := r.Cookie(auth.CookieName())
	if err != nil {
		return 0, false
	}
	return d.Session.Get(c.Value)
}

func (d *Deps) CurrentUser(r *http.Request) (int, bool) {
	c, err := r.Cookie(auth.CookieName())
	if err != nil {
		return 0, false
	}
	return d.Session.Get(c.Value)
}

func (d *Deps) requireAuth(w http.ResponseWriter, r *http.Request) (int, bool) {
	uid, ok := d.currentUser(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return 0, false
	}
	return uid, true
}

func writeJSON(w http.ResponseWriter, v any, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (d *Deps) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	login := r.FormValue("login")
	password := r.FormValue("password")
	u, err := d.Users.GetByLogin(r.Context(), login)
	if err != nil || !u.Active || !d.Users.CheckPassword(u, password) {
		http.Redirect(w, r, "/login?error=1", http.StatusFound)
		return
	}
	token := d.Session.Create(u.ID)
	auth.SetCookie(w, token)
	http.Redirect(w, r, "/admin", http.StatusFound)
}

func (d *Deps) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.CookieName()); err == nil {
		d.Session.Delete(c.Value)
	}
	auth.ClearCookie(w)
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (d *Deps) Me(w http.ResponseWriter, r *http.Request) {
	uid, ok := d.requireAuth(w, r)
	if !ok {
		return
	}
	writeJSON(w, map[string]int{"id": uid}, http.StatusOK)
}

func (d *Deps) UsersList(w http.ResponseWriter, r *http.Request) {
	if _, ok := d.requireAuth(w, r); !ok {
		return
	}
	list, err := d.Users.List(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	type out struct {
		ID     int    `json:"id"`
		Login  string `json:"login"`
		Name   string `json:"name"`
		Active bool   `json:"active"`
	}
	var res []out
	for _, u := range list {
		res = append(res, out{ID: u.ID, Login: u.Login, Name: u.Name, Active: u.Active})
	}
	writeJSON(w, res, http.StatusOK)
}

func (d *Deps) UsersCreate(w http.ResponseWriter, r *http.Request) {
	uid, ok := d.requireAuth(w, r)
	if !ok {
		return
	}
	var body struct {
		Login    string `json:"login"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if body.Login == "" || body.Password == "" {
		http.Error(w, "login and password required", http.StatusBadRequest)
		return
	}
	if err := d.Users.Create(r.Context(), body.Login, body.Name, body.Password, uid); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"}, http.StatusCreated)
}

func (d *Deps) UserPassword(w http.ResponseWriter, r *http.Request) {
	uid, ok := d.requireAuth(w, r)
	if !ok {
		return
	}
	// path: /api/users/{id}/password
	idStr := strings.TrimPrefix(r.URL.Path, "/api/users/")
	idStr = strings.TrimSuffix(idStr, "/password")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Password == "" {
		http.Error(w, "password required", http.StatusBadRequest)
		return
	}
	if err := d.Users.SetPassword(r.Context(), id, body.Password, uid); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"}, http.StatusOK)
}

func (d *Deps) UserToggle(w http.ResponseWriter, r *http.Request) {
	uid, ok := d.requireAuth(w, r)
	if !ok {
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/api/users/")
	idStr = strings.TrimSuffix(idStr, "/active")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "bad id", http.StatusBadRequest)
		return
	}
	var body struct {
		Active bool `json:"active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if err := d.Users.SetActive(r.Context(), id, body.Active, uid); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"}, http.StatusOK)
}
