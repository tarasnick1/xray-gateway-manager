package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestKeepsOld(t *testing.T) {
	s := Service{ID: "telegram", Current: Snapshot{At: 1, Entries: []string{"old.org"}}}
	if update(&s, func(u string) (string, error) {
		if u == tg {
			return "", errors.New("down")
		}
		return "telegram.org", nil
	}) == nil || s.Current.At != 1 || s.Previous != nil {
		t.Fatal("partial feed replaced snapshot")
	}
	err := update(&s, func(u string) (string, error) {
		switch u {
		case tg:
			return "149.154.160.0/20", nil
		case base + "telegram":
			return "include:tg\ntelegram.org", nil
		default:
			return "include:telegram\nt.me", nil
		}
	})
	if err != nil || !slices.Equal(s.Current.Entries, []string{"149.154.160.0/20", "t.me", "telegram.org"}) || s.Previous.At != 1 {
		t.Fatal(s, err)
	}
}
func TestDisableAutoAfterEdit(t *testing.T) {
	a := App{dir: t.TempDir()}
	if e := a.load(); e != nil {
		t.Fatal(e)
	}
	a.st.Services[0].Applied = 1
	a.st.Services[0].Auto = true
	if _, e := a.work(Request{ID: "youtube", Action: "edit", Manual: "video.test"}, false); e != nil {
		t.Fatal(e)
	}
	if a.st.Services[0].Auto || a.st.Services[0].Applied != 0 {
		t.Fatal("stale approval")
	}
}
func TestNoCredentialLeak(t *testing.T) {
	a := App{dir: t.TempDir()}
	if err := a.load(); err != nil {
		t.Fatal(err)
	}
	if err := a.storePassword("temporary-test-password"); err != nil {
		t.Fatal(err)
	}
	a.st.Router.Password = "test-unique-secret"
	a.sessions["test"] = time.Now().Add(time.Minute)
	for _, valid := range []bool{false, true} {
		q := httptest.NewRequest("POST", "/api", strings.NewReader(`{"Action":"state"}`))
		q.Header.Set("X-XGM", "1")
		if valid {
			q.AddCookie(&http.Cookie{Name: "xgm", Value: "test"})
		}
		w := httptest.NewRecorder()
		a.api(w, q)
		if strings.Contains(w.Body.String(), a.st.Router.Password) || valid != (w.Code == 200) || !json.Valid(w.Body.Bytes()) {
			t.Fatal("session or secret error")
		}
	}
}
