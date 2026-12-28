package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParse(t *testing.T) {
	a, n, err := parse("youtube.com\nyoutube.com # duplicate\nfull:yt.test\nregexp:^bad\nads.test @ads\n", false)
	if err != nil || !slices.Equal(a, []string{"full:yt.test", "youtube.com"}) || n != 2 {
		t.Fatal(a, n, err)
	}
	b, n, err := parse("149.154.160.0/20\n2001:b28:f23d::/48", true)
	if err != nil || n != 1 || len(b) != 1 {
		t.Fatal(b, n, err)
	}
	for _, s := range []string{"0.0.0.0/0", "10.0.0.1", "100.64.0.1", "198.18.0.12", "127.0.0.1", "192.168.9.0/24", "x.test;", "1.2.3.4/8", "bad..test", "bad.test\"", "example.com\n:execute"} {
		if _, err := manual(s); err == nil {
			t.Error("accepted", s)
		}
	}
}
func TestSafety(t *testing.T) {
	s := Service{ID: "youtube", Current: Snapshot{Entries: []string{"youtube.com", "full:youtubei.googleapis.com", "8.8.8.8"}}}
	d := []Row{{".id": "*1", "name": "youtube.com", "address-list": "youtube", "type": "FWD"}, {"name": "youtubei.googleapis.com", "type": "FWD", "address-list": "youtube", "match-subdomain": "true"}, {".id": "*2", "name": "old.test", "comment": "xgm:youtube", "address-list": "youtube", "type": "FWD"}, {".id": "*3", "name": "mine.test", "address-list": "youtube", "type": "FWD"}}
	a := []Row{{".id": "*4", "dynamic": "true", "comment": "xgm:youtube", "list": "youtube", "address": "8.8.4.4"}}
	p := plan(s, d, a)
	if len(p.Add) != 1 || len(p.Remove) != 1 || p.Remove[0].ID != "*2" || p.Add[0].Value != "8.8.8.8" || len(p.Live) != 1 {
		t.Fatal(p)
	}
}
func TestRouterTLS(t *testing.T) {
	var writes atomic.Int32
	r := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		u, p, ok := q.BasicAuth()
		if !ok || u != "user" || p != "secret" {
			t.Error("auth")
		}
		if !strings.HasPrefix(q.URL.Path, "/rest/ip/") {
			t.Error(q.URL)
		}
		switch q.Method {
		case "GET":
			fmt.Fprint(w, "[]")
		case "PUT":
			writes.Add(1)
			var v Row
			json.NewDecoder(q.Body).Decode(&v)
			if v["comment"] != "xgm:telegram" {
				t.Error(v)
			}
			fmt.Fprint(w, "{}")
		default:
			t.Error(q.Method)
		}
	}))
	defer r.Close()
	c := Router{URL: r.URL, User: "user", Password: "secret", Pin: fingerprint(r.Certificate().Raw)}
	p, err := c.preview(Service{ID: "telegram", Current: Snapshot{Entries: []string{"telegram.org", "91.108.4.0/22"}}})
	if err != nil || len(p.Add) != 2 || writes.Load() != 0 {
		t.Fatal(p, err)
	}
	if err = c.apply(p); err != nil || writes.Load() != 2 {
		t.Fatal(err)
	}
	c.Pin = strings.Repeat("a", 64)
	if _, err = c.preview(Service{ID: "telegram"}); err == nil {
		t.Fatal("wrong certificate accepted")
	}
}
