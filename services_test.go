package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestManualCatalog(t *testing.T) {
	a := App{dir: t.TempDir()}
	a.st.Services = slices.Clone(catalog)
	req := Request{Action: "createService", ID: "claude", Name: "Claude", Manual: "Claude.ai\nclaude.ai\nfull:api.anthropic.com"}
	if _, err := a.work(req, false); err != nil {
		t.Fatal(err)
	}
	s := a.st.Services[len(catalog)]
	if !s.Custom || s.ID != "svc-claude" || len(s.effective()) != 2 || s.Auto || s.Route != "" {
		t.Fatal(s)
	}
	if _, err := a.work(req, false); err == nil {
		t.Fatal("duplicate")
	}
	for _, id := range []string{"", "../x", "UPPER", "a/1", "<script>"} {
		req.ID = id
		if _, err := a.work(req, false); err == nil {
			t.Fatal(id)
		}
	}
	if _, err := a.work(Request{Action: "removeLocal", ID: "youtube"}, false); err == nil {
		t.Fatal("deleted builtin")
	}
	if _, err := a.work(Request{Action: "removeLocal", ID: s.ID}, false); err != nil || len(a.st.Services) != len(catalog) {
		t.Fatal(err)
	}
}
func fixture() []Row {
	var out []Row
	for _, proto := range []string{"tcp", "udp"} {
		ports, id := "80,443", "*5"
		if proto == "udp" {
			ports, id = "443", "*6"
		}
		out = append(out, Row{".id": id, "action": "mark-routing", "chain": "prerouting", "dst-address-list": "youtube", "dst-address-type": "!local", "in-interface": "br1", "new-routing-mark": "to-youtube", "passthrough": "false", "protocol": proto, "dst-port": ports, "dynamic": "false"})
	}
	return out
}
func TestRoutingOwnership(t *testing.T) {
	rows := fixture()
	s := Service{ID: "telegram"}
	p, e := routePlan(s, "web", rows)
	if e != nil || len(p.Add) != 2 {
		t.Fatal(p, e)
	}
	for i, x := range p.Add {
		if x.Fields["in-interface"] != "br1" || x.Fields["dst-address-list"] != "telegram" {
			t.Fatal(x)
		}
		x.Fields[".id"] = []string{"*7", "*8"}[i]
		rows = append(rows, x.Fields)
	}
	q, e := routePlan(s, "web", rows)
	if e != nil || len(q.Add)+len(q.Remove) != 0 {
		t.Fatal(q, e)
	}
	q, e = routePlan(s, "all", rows)
	if e != nil || len(q.Add) != 2 {
		t.Fatal(q, e)
	}
	q, e = routePlan(s, "off", rows)
	if e != nil || len(q.Remove) != 2 {
		t.Fatal(q, e)
	}
	rows[2]["comment"] = "manual"
	if _, e = routePlan(s, "web", rows); e == nil {
		t.Fatal("manual overlap")
	}
	q, e = routePlan(s, "off", rows)
	if e != nil || len(q.Remove) != 1 {
		t.Fatal(q, e)
	}
	rows[0]["src-address"] = "192.168.1.2"
	if _, e = routePlan(s, "web", rows[:2]); e == nil {
		t.Fatal("widened source")
	}
}

func TestRouteLifecycle(t *testing.T) {
	rows := fixture()
	writes := 0
	next := 10
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch {
		case q.URL.Path == "/rest/ip/route":
			fmt.Fprint(w, `[{"routing-table":"to-youtube","active":"true"}]`)
		case q.Method == "GET" && q.URL.Path == "/rest"+manglePath:
			json.NewEncoder(w).Encode(rows)
		case q.Method == "PUT" && q.URL.Path == "/rest"+manglePath:
			var rule Row
			if json.NewDecoder(q.Body).Decode(&rule) != nil || rule["dst-address-list"] != "telegram" {
				t.Error("bad payload")
			}
			rule[".id"] = fmt.Sprintf("*%X", next)
			next++
			writes++
			rows = append(rows, rule)
		case q.Method == "DELETE" && strings.HasPrefix(q.URL.Path, "/rest"+manglePath+"/*"):
			writes++
			rows = slices.DeleteFunc(rows, func(row Row) bool { return strings.HasSuffix(q.URL.Path, "/"+row[".id"]) })
		default:
			t.Error(q.Method, q.URL)
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	a := App{dir: t.TempDir()}
	a.st.Router = Router{srv.URL, "user", "secret", fingerprint(srv.Certificate().Raw)}
	a.st.Services = []Service{{ID: "telegram", Name: "Telegram", Applied: 1}}
	for _, mode := range []string{"web", "all", "off"} {
		in := Request{Action: "routePreview", ID: "telegram", Mode: mode}
		v, e := a.work(in, false)
		if e != nil {
			t.Fatal(e)
		}
		before := writes
		in.Action = "routeApply"
		in.Token = "stale"
		if _, e = a.work(in, false); e == nil || writes != before {
			t.Fatal("accepted stale plan")
		}
		in.Token = v.(Plan).Token
		if _, e = a.work(in, false); e != nil {
			t.Fatal(e)
		}
		if mode != "off" {
			if len(rows) != 4 || rows[2]["dst-address-list"] != "telegram" {
				t.Fatal(rows)
			}
			if mode == "all" && rows[2]["dst-port"] != "" {
				t.Fatal("port filter not cleared")
			}
			rows = rows[:3]
			if e = a.st.Router.reconcile(a.st.Services[0], nil); e != nil || len(rows) != 4 {
				t.Fatal("restore", e)
			}
		}
	}
	if len(rows) != 2 || rows[0][".id"] != "*5" || rows[1][".id"] != "*6" {
		t.Fatal(rows)
	}
}

func TestCleanupAfterInterruptedReplacement(t *testing.T) {
	rows := fixture()
	rows[0]["dst-address-list"] = "telegram"
	rows[0]["comment"] = routeTag("telegram", "tcp")
	second := maps.Clone(rows[0])
	second[".id"] = "*9"
	delete(second, "dst-port")
	rows = append(rows, second)
	p, e := routePlan(Service{ID: "telegram"}, "off", rows)
	if e != nil || len(p.Remove) != 2 {
		t.Fatalf("cannot safely clean up partial plan: %v", e)
	}
}

func TestYouTubeMigration(t *testing.T) {
	rows := fixture()
	rows[0]["comment"] = "YouTube Xray TCP"
	rows[1]["comment"] = "YouTube Xray QUIC"
	s := Service{ID: "youtube", Applied: 1}
	p, e := routePlan(s, "adopt", rows)
	if e != nil || len(p.Add) != 2 || len(p.Remove) != 0 {
		t.Fatal(p, e)
	}
	for i, c := range p.Add {
		if c.ID != rows[i][".id"] || c.Value != rows[i]["comment"] || len(c.Fields) != 1 || c.Fields["comment"] != routeTag("youtube", rows[i]["protocol"]) {
			t.Fatal(c)
		}
		rows[i]["comment"] = c.Fields["comment"]
		again, e := routePlan(s, "adopt", rows)
		if e != nil || len(again.Add) != 1-i {
			t.Fatal(again, e)
		}
	}
	if _, e = routePlan(Service{ID: "telegram"}, "adopt", rows); e == nil {
		t.Fatal("adopted wrong service")
	}
	rows[1]["in-interface"] = "other"
	if _, e = routePlan(s, "adopt", rows); e == nil {
		t.Fatal("scope mismatch")
	}
}

func TestYouTubeAdoptionAPI(t *testing.T) {
	rows := fixture()
	rows[0]["comment"] = "YouTube Xray TCP"
	rows[1]["comment"] = "YouTube Xray QUIC"
	writes := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch {
		case q.URL.Path == "/rest/ip/route":
			fmt.Fprint(w, `[{"routing-table":"to-youtube","active":"true"}]`)
		case q.Method == "GET" && q.URL.Path == "/rest"+manglePath:
			json.NewEncoder(w).Encode(rows)
		case q.Method == "PATCH":
			var fields Row
			if json.NewDecoder(q.Body).Decode(&fields) != nil || len(fields) != 1 || fields["comment"] == "" {
				t.Error("only comments may change")
			}
			for _, row := range rows {
				if q.URL.Path == "/rest"+manglePath+"/"+row[".id"] {
					row["comment"] = fields["comment"]
					writes++
					return
				}
			}
			t.Error("unknown ID")
		default:
			t.Error("unexpected request", q.Method, q.URL)
		}
	}))
	defer srv.Close()
	a := App{dir: t.TempDir()}
	a.st.Router = Router{srv.URL, "user", "secret", fingerprint(srv.Certificate().Raw)}
	a.st.Services = []Service{{ID: "youtube", Applied: 1}}
	in := Request{Action: "routePreview", ID: "youtube", Mode: "adopt"}
	v, e := a.work(in, false)
	if e != nil || writes != 0 {
		t.Fatal(e)
	}
	in.Action = "routeApply"
	in.Token = v.(Plan).Token
	rows[0]["comment"] = "changed"
	if _, e = a.work(in, false); e == nil || writes != 0 {
		t.Fatal("stale comment accepted")
	}
	rows[0]["comment"] = "YouTube Xray TCP"
	rows[1]["packets"] = "42"
	if _, e = a.work(in, false); e != nil || writes != 2 {
		t.Fatal(e, writes)
	}
	if a.st.Services[0].Route != "web" || a.st.RouteTemplate["in-interface"] != "br1" {
		t.Fatal(a.st.RouteTemplate)
	}
	for _, id := range []string{"youtube", "telegram"} {
		p, e := planFromScope(Service{ID: id}, "web", nil, a.st.RouteTemplate)
		if e != nil || len(p.Add) != 2 || p.Add[0].Fields["in-interface"] != "br1" {
			t.Fatal(p, e)
		}
	}
	p, e := planFromScope(a.st.Services[0], "web", rows, a.st.RouteTemplate)
	if e != nil || len(p.Remove)+len(p.Add) != 0 {
		t.Fatal(p, e)
	}
}
