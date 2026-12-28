package main

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const passwordFile = "admin-password.txt"
const hashPrefix = "xgm-pbkdf2-sha256-600000$"
const setupMarker = "xgm-initial-setup-v1"

type credentials struct {
	salt, digest []byte
	legacy       string
	first        bool
}

func (a *App) loadAdmin() error {
	path := filepath.Join(a.dir, passwordFile)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// A lost credential must never reactivate a known password over existing settings.
		for _, name := range []string{"state.json", "proxies.json"} {
			if _, e := os.Stat(filepath.Join(a.dir, name)); !os.IsNotExist(e) {
				return errors.New("admin credential missing from existing installation")
			}
		}
		data = []byte(setupMarker)
		err = os.WriteFile(path, data, 0600)
	}
	if err != nil {
		return err
	}
	text := strings.TrimSpace(string(data))
	switch {
	case text == setupMarker:
		a.admin = credentials{first: true}
	case strings.HasPrefix(text, hashPrefix):
		salt, key, ok := strings.Cut(strings.TrimPrefix(text, hashPrefix), "$")
		s, e1 := hex.DecodeString(salt)
		d, e2 := hex.DecodeString(key)
		if !ok || e1 != nil || e2 != nil || len(s) != 20 || len(d) != 32 {
			return errors.New("invalid admin credential")
		}
		a.admin = credentials{salt: s, digest: d}
	case len(text) >= 12 && !strings.HasPrefix(text, "xgm-"):
		a.admin = credentials{legacy: text}
	default:
		return errors.New("invalid admin credential")
	}
	return nil
}

func passwordKey(p string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, p, salt, 600000, 32)
}
func (c credentials) valid(p string) bool {
	if c.first {
		return p == "admin"
	}
	if c.legacy != "" {
		return subtle.ConstantTimeCompare([]byte(p), []byte(c.legacy)) == 1
	}
	if len(c.digest) != 32 {
		return false
	}
	k, err := passwordKey(p, c.salt)
	return err == nil && subtle.ConstantTimeCompare(k, c.digest) == 1
}
func (a *App) storePassword(p string) error {
	saltHex := token()
	salt, _ := hex.DecodeString(saltHex)
	key, e := passwordKey(p, salt)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(a.dir, ".password-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.WriteString(hashPrefix + saltHex + "$" + hex.EncodeToString(key) + "\n")
	if e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(a.dir, passwordFile)); e != nil {
		return e
	}
	a.admin = credentials{salt: salt, digest: key}
	clear(a.sessions)
	return nil
}
func (a *App) failedAuth(now time.Time) {
	a.failures++
	if a.failures >= 6 {
		a.until = now.Add(time.Minute)
		a.failures = 0
	}
}
func clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "xgm", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
}
func (a *App) changePassword(in Request, now time.Time) (int, string) {
	if now.Before(a.until) {
		return 429, "Повторите через минуту"
	}
	if !a.admin.valid(in.Password) {
		a.failedAuth(now)
		return 400, "Неверный текущий пароль"
	}
	a.failures = 0
	p := in.NewPassword
	if utf8.RuneCountInString(strings.TrimSpace(p)) < 12 || utf8.RuneCountInString(p) > 128 {
		return 400, "Пароль должен содержать от 12 до 128 символов"
	}
	if p == in.Password {
		return 400, "Новый пароль совпадает с текущим"
	}
	if e := a.storePassword(p); e != nil {
		return 500, "Не удалось сохранить пароль. Действует прежний пароль"
	}
	return 200, ""
}
