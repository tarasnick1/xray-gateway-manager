package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGatewayProfile(t *testing.T) {
	p := Pair{Node: Node{Host: "example.org", Port: 443, Type: "ws", Security: "tls"}, Raw: "vless://abc@example.org:443?security=tls&type=ws"}
	b, e := routerConfig(p)
	if e != nil || !json.Valid(b) || !strings.Contains(string(b), `"udp":true`) || !strings.Contains(string(b), `"port":1080`) {
		t.Fatal("router config", e)
	}
}
func TestDeployRollback(t *testing.T) {
	for _, fail := range []bool{true, false} {
		cur := "old"
		starts := 0
		d := target{read: func() (string, error) { return cur, nil }, write: func(s string) error { cur = s; return nil }, restart: func() error {
			starts++
			if fail && starts == 1 {
				return errors.New("failure")
			}
			return nil
		}}
		if d.replace("other", "new", nil) == nil || cur != "old" {
			t.Fatal("overwrote external changes")
		}
		e := d.replace("old", "new", nil)
		if fail && (e == nil || cur != "old" || starts != 2) || !fail && (e != nil || cur != "new" || starts != 1) {
			t.Fatal(e, cur, starts)
		}
	}
}

func TestFileREST(t *testing.T) {
	var writes int
	block := false
	denied := true
	text := "old"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/container":
			fmt.Fprint(w, `[{".id":"*4","running":"true","name":"xray-v5","mountlists":"xray-config"}]`)
		case "/rest/container/mounts":
			fmt.Fprint(w, `[{"src":"/xray-config","dst":"/etc/xray","list":"xray-config","mode":"ro"}]`)
		case "/rest/file/xray-config/config.json":
			if r.Method == "PATCH" {
				writes++
				var values Row
				json.NewDecoder(r.Body).Decode(&values)
				text = values["contents"]
			}
			json.NewEncoder(w).Encode(Row{"name": configPath, "size": fmt.Sprint(len(text))})
		case "/rest/file/read":
			if block {
				w.WriteHeader(500)
				if denied {
					fmt.Fprint(w, `{"detail":"not enough permissions (9)"}`)
				} else {
					fmt.Fprint(w, `{"detail":"private failure"}`)
				}
				return
			}
			json.NewEncoder(w).Encode([]Row{{"data": text}})
		default:
			t.Error("unexpected", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	r := Router{srv.URL, "user", "pass", fingerprint(srv.Certificate().Raw)}
	c, e := r.client()
	if e != nil {
		t.Fatal(e)
	}
	d, e := r.destination(c, false)
	if e != nil {
		t.Fatal(e)
	}
	block = true
	if e = d.replace("old", "new", nil); e == nil || writes != 0 {
		t.Fatal("missing permission must block writes")
	}
	if !strings.Contains(e.Error(), "сеанс") {
		t.Fatal("missing session hint", e)
	}
	denied = false
	if _, err := d.read(); err == nil || !strings.Contains(err.Error(), "HTTP 500") || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "ftp") {
		t.Fatal("wrong diagnostic", err)
	}
	block = false
	d.restart = func() error { return nil }
	if e = d.replace("old", "new", func() error { return errors.New("offline") }); e == nil || writes != 2 || text != "old" {
		t.Fatal("failed to restore", e)
	}
}
func TestAutomationGates(t *testing.T) {
	a := App{dir: t.TempDir()}
	if a.manage("mtFailover", "", true) == nil || a.st.Deploy.Follow {
		t.Fatal("armed without deployment")
	}
	if a.manage("mtWatch", "", false) != nil {
		t.Fatal("disabled watch")
	}
	a.st.Deploy = Deployment{Follow: true, Failover: true}
	if a.manage("mtFollow", "", false) != nil || a.st.Deploy.Failover {
		t.Fatal("failover remained enabled")
	}
}

func TestPickAfterFailures(t *testing.T) {
	s := Deployment{Changed: 100}
	active := Pair{Node: Node{ID: "a", Feed: "one"}}
	list := []Node{active.Node, {ID: "wrong", Feed: "two"}, {ID: "down", Feed: "one"}, {ID: "good", Feed: "one"}}
	attempts := 0
	check := func(id string) bool { attempts++; return id == "good" }
	for _, now := range []int64{160, 220, 280, 340} {
		if id := s.pick(now, active, list, check); id != "" {
			t.Fatal("premature switch", id)
		}
	}
	if attempts != 4 {
		t.Fatal("early fallback probes")
	}
	if id := s.pick(400, active, list, check); id != "good" || attempts != 7 {
		t.Fatal("wrong server", id, attempts)
	}
	if id := s.pick(460, active, list, func(string) bool { return true }); id != "" || s.Failures != 0 {
		t.Fatal("failure counter not reset")
	}
}

func TestDeploymentSingleJSONResponse(t *testing.T) {
	a := &App{dir: t.TempDir(), sessions: map[string]time.Time{"test": time.Now().Add(time.Minute)}}
	for _, tc := range []struct {
		action string
		enable bool
		want   int
	}{
		{"mtFollow", true, 400}, {"mtFailover", true, 400}, {"mtFollow", false, 200}, {"mtFailover", false, 200},
		{"mtInspect", false, 400}, {"mtPush", false, 400}, {"mtRestore", false, 400},
	} {
		body, _ := json.Marshal(Request{Action: tc.action, Enable: tc.enable})
		r := httptest.NewRequest("POST", "/api", strings.NewReader(string(body)))
		r.Header.Set("X-XGM", "1")
		r.AddCookie(&http.Cookie{Name: "xgm", Value: "test"})
		w := httptest.NewRecorder()
		a.api(w, r)
		if w.Code != tc.want || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s status=%d body=%q", tc.action, w.Code, w.Body.String())
		}
	}
}
