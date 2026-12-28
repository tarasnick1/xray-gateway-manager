package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func authRequest(t *testing.T, a *App, c *http.Cookie, want int, body map[string]string) *http.Cookie {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api", bytes.NewReader(b))
	r.Header.Set("X-XGM", "1")
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	a.api(w, r)
	if w.Code != want {
		t.Fatalf("%s got %d, want %d", body["Action"], w.Code, want)
	}
	if cookies := w.Result().Cookies(); len(cookies) > 0 {
		return cookies[0]
	}
	return nil
}
func TestAdminPasswordFlow(t *testing.T) {
	a := &App{dir: t.TempDir()}
	if e := a.load(); e != nil {
		t.Fatal(e)
	}
	login := map[string]string{"Action": "login", "User": "admin", "Password": "admin"}
	wrong := map[string]string{"Action": "login", "User": "other", "Password": "admin"}
	change := map[string]string{"Action": "changePassword", "Password": "admin", "NewPassword": "correct-local-password"}
	authRequest(t, a, nil, 401, wrong)
	authRequest(t, a, nil, 401, change)
	c := authRequest(t, a, nil, 200, login)
	other := authRequest(t, a, nil, 200, login)
	for _, act := range []string{"state", "metrics", "gateway", "feed", "connect", "stop"} {
		authRequest(t, a, c, 403, map[string]string{"Action": act})
	}
	authRequest(t, a, c, 400, map[string]string{"Action": "changePassword", "Password": "admin", "NewPassword": "short"})
	authRequest(t, a, c, 200, change)
	state := map[string]string{"Action": "state"}
	authRequest(t, a, c, 401, state)
	authRequest(t, a, other, 401, state)
	b, e := os.ReadFile(filepath.Join(a.dir, "admin-password.txt"))
	if e != nil || bytes.Contains(b, []byte(change["NewPassword"])) {
		t.Fatal("unsafe credential storage")
	}
	a = &App{dir: a.dir}
	if e := a.load(); e != nil {
		t.Fatal(e)
	}
	authRequest(t, a, nil, 401, login)
	login["Password"] = change["NewPassword"]
	c = authRequest(t, a, nil, 200, login)
	authRequest(t, a, c, 200, state)
	change["NewPassword"] = "newer-unique-password"
	authRequest(t, a, c, 400, change)
	change["Password"] = login["Password"]
	authRequest(t, a, c, 200, change)
	authRequest(t, a, c, 401, state)
	authRequest(t, a, nil, 401, login)
	login["Password"] = change["NewPassword"]
	authRequest(t, a, nil, 200, login)
}
func TestExistingAdmin(t *testing.T) {
	a := &App{dir: t.TempDir()}
	path := filepath.Join(a.dir, "admin-password.txt")
	if err := os.WriteFile(path, []byte("existing-generated-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	authRequest(t, a, nil, 401, map[string]string{"Action": "login", "User": "admin", "Password": "admin"})
	c := authRequest(t, a, nil, 200, map[string]string{"Action": "login", "User": "admin", "Password": "existing-generated-secret"})
	authRequest(t, a, c, 200, map[string]string{"Action": "state"})
	authRequest(t, a, c, 200, map[string]string{"Action": "changePassword", "Password": "existing-generated-secret", "NewPassword": "changed-existing-password"})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if a.load() == nil {
		t.Fatal("must not restore defaults over an existing data directory")
	}
}
