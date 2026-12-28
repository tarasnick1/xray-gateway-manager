package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestVLESS(t *testing.T) {
	const auth = "00000000-1111-4222-8333-abcdefabcdef"
	raw := "vless://" + auth + "@se1.protectconnect.xyz:443?security=reality&type=tcp&pbk=test&fp=chrome&flow=xtls-rprx-vision&sni=example.org#Stockholm"
	pairs, e := parseFeed("sub", []byte(base64.StdEncoding.EncodeToString([]byte(raw+"\n"+raw))))
	if e != nil || len(pairs) != 1 {
		t.Fatal(e, len(pairs))
	}
	n := pairs[0]
	if n.Name != "Stockholm" || n.Port != 443 || n.Type != "tcp" {
		t.Fatal(n.Name)
	}
	data, _ := json.Marshal(n.Node)
	if strings.Contains(string(data), auth) || strings.Contains(string(data), "pbk=") {
		t.Fatal("leaked credentials")
	}
	cfg, e := coreConfig(n, 1080)
	if e != nil || !strings.Contains(string(cfg), "xtls-rprx-vision") || !strings.Contains(string(cfg), auth) {
		t.Fatal("bad config", e)
	}
	if _, e = parseFeed("sub", []byte("vless://bad@127.0.0.1:22")); e == nil {
		t.Fatal("invalid endpoint")
	}
}
func TestFeedURL(t *testing.T) {
	for _, s := range []string{"http://bot.protectconnect.xyz/link", "https://127.0.0.1", "https://bot.protectconnect.xyz.evil.invalid/sub", "https://evil.invalid@bot.protectconnect.xyz/abc"} {
		if allowedFeed(s) {
			t.Fatal(s)
		}
	}
	if !allowedFeed("https://bot.protectconnect.xyz/example") {
		t.Fatal("rejected")
	}
}

func TestFailedSwitchPreservesSelection(t *testing.T) {
	t.Setenv("XGM_XRAY", t.TempDir()+"/missing")
	g := Gateway{file: t.TempDir() + "/proxies.json", db: DB{Active: "old", Feeds: []Feed{{URL: "https://bot.protectconnect.xyz/private-link", Nodes: []Pair{
		{Node: Node{ID: "old"}},
		{Node: Node{ID: "new"}, Raw: "vless://private-uuid@example.com:443"},
	}}}}}
	if g.check("new", true) == nil {
		t.Fatal("activated without a working core")
	}
	info := g.info()
	if info.Active != "old" || info.Nodes[1].Error == "" || info.Testing != "" {
		t.Fatal("failed switch corrupted state")
	}
	b, e := json.Marshal(info)
	if e != nil || strings.Contains(string(b), "private-") {
		t.Fatal("gateway response included secrets")
	}
}
func TestBatchCancellation(t *testing.T) {
	a := App{}
	a.g.batch = true
	a.g.changing.Lock()
	defer a.g.changing.Unlock()
	if e := a.gatewayAction(Request{Action: "cancel"}); e != nil || !a.g.cancel {
		t.Fatal("batch cannot be cancelled")
	}
}
