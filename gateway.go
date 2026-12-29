package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Node struct {
	ID, Feed, Name, Host, Type, Security string
	Port                                 int
	Checked, Latency                     int64
	Error                                string
}
type Pair struct {
	Node
	Raw string
}
type Subscription struct {
	ID, Name, Host string
	At             int64
	Count          int
	Error          string
}
type Feed struct {
	Subscription
	URL   string
	Nodes []Pair
}
type DB struct {
	Feeds  []Feed
	Active string
}
type GatewayInfo struct {
	Deploy          Deployment
	Feeds           []Subscription
	Nodes           []Node
	Active, Testing string
	Running, Batch  bool
	Started         int64
	Bytes           uint64
}
type Gateway struct {
	mu            sync.Mutex
	changing      sync.Mutex
	db            DB
	file          string
	testing       string
	batch, cancel bool
	active        *Core
	bytes         atomic.Uint64
}
type Core struct {
	addr    string
	child   *exec.Cmd
	done    chan struct{}
	started int64
}

func (p *Core) stop() {
	if p != nil {
		_ = p.child.Process.Kill()
		<-p.done
	}
}
func (p *Core) running() bool {
	if p == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}
func allowedFeed(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.User == nil && strings.EqualFold(u.Host, "bot.protectconnect.xyz") && len(u.Path) > 1 && len(raw) <= 2048 && u.Fragment == ""
}

var uuidPattern = regexp.MustCompile(`(?i)^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func parseFeed(id string, b []byte) ([]Pair, error) {
	raw := strings.TrimSpace(string(b))
	if !strings.HasPrefix(raw, "vless://") {
		raw = strings.TrimRight(raw, "=\n\r ")
		d, e := base64.RawStdEncoding.DecodeString(raw)
		if e != nil {
			d, e = base64.RawURLEncoding.DecodeString(raw)
		}
		if e != nil {
			return nil, errors.New("неверный формат подписки")
		}
		raw = string(d)
	}
	var rows []Pair
	seen := map[string]bool{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		v, e := url.Parse(line)
		if e != nil || v.Scheme != "vless" || v.User == nil || !uuidPattern.MatchString(v.User.Username()) || len(line) > 16384 {
			continue
		}
		h := strings.ToLower(v.Hostname())
		if !domain(h) || !(strings.HasSuffix(h, ".protectconnect.xyz") || h == "protectnew.online" || strings.HasSuffix(h, ".protectnew.online")) {
			continue
		}
		port, e := strconv.Atoi(v.Port())
		if e != nil || port <= 0 || port > 65535 {
			continue
		}
		q := v.Query()
		typ, security := q.Get("type"), q.Get("security")
		if typ == "" {
			typ = "tcp"
		}
		if !slices.Contains([]string{"ws", "tcp", "xhttp", "raw"}, typ) || !slices.Contains([]string{"tls", "reality"}, security) {
			continue
		}
		name := strings.TrimSpace(v.Fragment)
		if name == "" {
			name = h
		}
		if strings.Contains(name, v.User.Username()) || len(name) > 180 {
			name = h
		}
		key := fingerprint([]byte(id + "|" + h + "|" + v.Port() + "|" + typ + "|" + security + "|" + name))[:20]
		if seen[key] {
			continue
		}
		seen[key] = true
		rows = append(rows, Pair{Node: Node{ID: key, Name: name, Feed: id, Host: h, Port: port, Type: typ, Security: security}, Raw: line})
	}
	if len(rows) == 0 || len(rows) > 300 {
		return nil, errors.New("нет поддерживаемых узлов VLESS или превышен лимит")
	}
	return rows, nil
}
func getFeed(id, name, link string) (Feed, error) {
	if !allowedFeed(link) || len(name) > 80 || strings.TrimSpace(name) == "" {
		return Feed{}, errors.New("нужны название и HTTPS-ссылка bot.protectconnect.xyz")
	}
	req, _ := http.NewRequest("GET", link, nil)
	req.Header.Set("User-Agent", "Shadowrocket/2.2.65")
	c := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := c.Do(req)
	if e != nil {
		return Feed{}, errors.New("не удалось подключиться к провайдеру по HTTPS")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return Feed{}, fmt.Errorf("подписка вернула HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 1048577))
	if e != nil || len(b) > 1048576 {
		return Feed{}, errors.New("не удалось прочитать подписку")
	}
	nodes, e := parseFeed(id, b)
	if e != nil {
		return Feed{}, e
	}
	return Feed{Subscription: Subscription{ID: id, Name: strings.TrimSpace(name), Host: req.URL.Hostname(), At: time.Now().Unix(), Count: len(nodes)}, URL: link, Nodes: nodes}, nil
}
func coreConfig(n Pair, port int) ([]byte, error) {
	v, e := url.Parse(n.Raw)
	if e != nil || v.User == nil {
		return nil, errors.New("неверный формат узла")
	}
	q := v.Query()
	type M = map[string]any
	sni := q.Get("sni")
	if sni == "" {
		sni = n.Host
	}
	settings := M{"address": n.Host, "port": n.Port, "id": v.User.Username(), "encryption": "none"}
	if f := q.Get("flow"); f != "" {
		settings["flow"] = f
	}
	params := M{"serverName": sni}
	if fp := q.Get("fp"); fp != "" {
		params["fingerprint"] = fp
	}
	if n.Security == "reality" {
		params["publicKey"] = q.Get("pbk")
		params["shortId"] = q.Get("sid")
		if q.Get("spx") != "" {
			params["spiderX"] = q.Get("spx")
		}
	} else if v := q.Get("alpn"); v != "" {
		params["alpn"] = strings.Split(v, ",")
	}
	stream := M{"network": n.Type, "security": n.Security, n.Security + "Settings": params}
	if n.Type == "ws" || n.Type == "xhttp" {
		opt := M{"path": q.Get("path"), "host": q.Get("host")}
		if n.Type == "xhttp" {
			opt["mode"] = q.Get("mode")
			var ext M
			if json.Unmarshal([]byte(q.Get("extra")), &ext) == nil {
				safe := M{}
				for _, k := range []string{"xPaddingBytes", "noGRPCHeader", "scMaxEachPostBytes", "scMinPostsIntervalMs", "scMaxBufferedPosts", "scStreamUpServerSecs", "noSSEHeader"} {
					if val, ok := ext[k]; ok {
						safe[k] = val
					}
				}
				opt["extra"] = safe
			}
		}
		stream[n.Type+"Settings"] = opt
	}
	cfg := M{"log": M{"loglevel": "error", "access": "none"}, "inbounds": []M{{"listen": "127.0.0.1", "port": port, "protocol": "socks", "settings": M{"auth": "noauth", "udp": false}}}, "outbounds": []M{{"protocol": "vless", "settings": settings, "streamSettings": stream}}}
	return json.Marshal(cfg)
}
func startCore(n Pair) (*Core, error) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	addr := l.Addr().String()
	cfg, e := coreConfig(n, l.Addr().(*net.TCPAddr).Port)
	l.Close()
	if e != nil {
		return nil, e
	}
	binary := os.Getenv("XGM_XRAY")
	if binary == "" {
		binary = "/xray"
	}
	cmd := exec.Command(binary, "run", "-format", "json", "-c", "stdin:")
	cmd.Stdin = bytes.NewReader(cfg)
	cmd.Env = []string{"GOMEMLIMIT=64MiB", "GOMAXPROCS=2"}
	if e = cmd.Start(); e != nil {
		return nil, errors.New("не удалось запустить Xray")
	}
	p := &Core{addr, cmd, make(chan struct{}), time.Now().Unix()}
	go func() { _ = cmd.Wait(); close(p.done) }()
	for i := 0; i < 100; i++ {
		if !p.running() {
			return nil, errors.New("Xray отклонил конфигурацию узла")
		}
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return p, nil
		}
		time.Sleep(40 * time.Millisecond)
	}
	p.stop()
	return nil, errors.New("Xray не открыл локальный порт")
}
func (c *Core) test() (int64, error) {
	u, _ := url.Parse("socks5://" + c.addr)
	client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}, Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	begin := time.Now()
	r, e := client.Get("https://www.youtube.com/generate_204")
	if e != nil {
		return 0, errors.New("нет ответа HTTPS через Xray")
	}
	r.Body.Close()
	if r.StatusCode != 204 {
		return 0, fmt.Errorf("YouTube ответил HTTP %d", r.StatusCode)
	}
	return time.Since(begin).Milliseconds(), nil
}
func (g *Gateway) save() error {
	b, e := json.Marshal(g.db)
	if e != nil {
		return e
	}
	if e = os.WriteFile(g.file+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(g.file+".tmp", g.file)
}
func (g *Gateway) find(id string) *Pair {
	for _, s := range g.db.Feeds {
		for i := range s.Nodes {
			if s.Nodes[i].ID == id {
				return &s.Nodes[i]
			}
		}
	}
	return nil
}
func (g *Gateway) info() GatewayInfo {
	g.mu.Lock()
	defer g.mu.Unlock()
	ret := GatewayInfo{Active: g.db.Active, Running: g.active.running(), Testing: g.testing, Batch: g.batch, Bytes: g.bytes.Load()}
	if ret.Running {
		ret.Started = g.active.started
	}
	for _, s := range g.db.Feeds {
		ret.Feeds = append(ret.Feeds, s.Subscription)
		for _, p := range s.Nodes {
			ret.Nodes = append(ret.Nodes, p.Node)
		}
	}
	return ret
}
func (g *Gateway) refresh(in Request) error {
	g.mu.Lock()
	idx := -1
	for i, f := range g.db.Feeds {
		if f.ID == in.ID {
			idx = i
			if in.URL == "" {
				in.URL = f.URL
			}
			if in.Name == "" {
				in.Name = f.Name
			}
		}
	}
	if in.ID != "" && idx < 0 {
		g.mu.Unlock()
		return errors.New("подписка не найдена")
	}
	if in.ID == "" {
		in.ID = token()[:12]
	}
	for _, f := range g.db.Feeds {
		if f.ID != in.ID && f.URL == in.URL {
			g.mu.Unlock()
			return errors.New("эта ссылка уже добавлена")
		}
	}
	g.mu.Unlock()
	next, e := getFeed(in.ID, in.Name, in.URL)
	g.mu.Lock()
	defer g.mu.Unlock()
	if e != nil {
		if idx >= 0 {
			g.db.Feeds[idx].Error = e.Error()
			_ = g.save()
		}
		return e
	}
	if idx < 0 {
		g.db.Feeds = append(g.db.Feeds, next)
		return g.save()
	}
	active := g.find(g.db.Active)
	if active != nil && active.Feed == in.ID {
		found := false
		for _, p := range next.Nodes {
			if p.ID == active.ID && p.Raw == active.Raw {
				found = true
			}
		}
		if !found {
			return errors.New("активный узел изменился. Остановите локальный шлюз или смените сервер, затем обновите список")
		}
	}
	for i, n := range next.Nodes {
		if old := g.find(n.ID); old != nil && n.Raw == old.Raw {
			next.Nodes[i].Node = old.Node
		}
	}
	g.db.Feeds[idx] = next
	return g.save()
}
func (g *Gateway) check(id string, activate bool) error {
	g.mu.Lock()
	node := g.find(id)
	if node == nil {
		g.mu.Unlock()
		return errors.New("узел не найден")
	}
	g.testing = id
	candidate := *node
	g.mu.Unlock()
	c, e := startCore(candidate)
	var ms int64
	if e == nil {
		ms, e = c.test()
	}
	g.mu.Lock()
	g.testing = ""
	node.Checked = time.Now().Unix()
	node.Latency = ms
	node.Error = ""
	if e != nil {
		node.Error = e.Error()
	}
	oldID := g.db.Active
	switchNow := activate && e == nil
	if switchNow {
		g.db.Active = id
	}
	if err := g.save(); err != nil {
		g.db.Active = oldID
		switchNow = false
		e = err
	}
	if switchNow {
		c, g.active = g.active, c
	}
	g.mu.Unlock()
	if c != nil {
		if switchNow {
			go func() { time.Sleep(10 * time.Second); c.stop() }()
		} else {
			c.stop()
		}
	}
	return e
}
func (a *App) gatewayAction(in Request) error {
	g := &a.g
	if in.Action == "cancel" {
		g.mu.Lock()
		defer g.mu.Unlock()
		if !g.batch {
			return errors.New("проверка уже завершена")
		}
		g.cancel = true
		return nil
	}
	if !g.changing.TryLock() {
		return errors.New("дождитесь завершения текущей проверки")
	}
	if in.Action == "batch" {
		g.mu.Lock()
		g.batch = true
		g.cancel = false
		g.mu.Unlock()
		go func() {
			defer g.changing.Unlock()
			ok, total := 0, 0
			cancelled := false
			for _, n := range g.info().Nodes {
				g.mu.Lock()
				cancelled = g.cancel
				g.mu.Unlock()
				if cancelled {
					break
				}
				if in.ID != "" && n.Feed != in.ID {
					continue
				}
				total++
				if g.check(n.ID, false) == nil {
					ok++
				}
			}
			g.mu.Lock()
			g.batch = false
			g.mu.Unlock()
			msg := fmt.Sprintf("Ответили %d из %d прокси", ok, total)
			if cancelled {
				msg = "Проверка прервана · " + msg
			}
			a.event(msg, ok == 0 && !cancelled)
		}()
		return nil
	}
	defer g.changing.Unlock()
	var e error
	msg := ""
	switch in.Action {
	case "feed":
		e = g.refresh(in)
		msg = "Обновление списка прокси"
	case "test", "switch":
		msg = "Тест прокси"
		if in.Action == "switch" {
			msg = "Переключение шлюза"
		}
		for _, n := range g.info().Nodes {
			if n.ID == in.ID {
				msg += " · " + n.Name
			}
		}
		e = g.check(in.ID, in.Action == "switch")
	case "stop", "forget":
		g.mu.Lock()
		if in.Action == "stop" {
			msg = "Локальный прокси остановлен"
			old := g.active
			g.active = nil
			g.db.Active = ""
			old.stop()
		} else {
			if n := g.find(g.db.Active); n != nil && n.Feed == in.ID {
				g.mu.Unlock()
				return errors.New("сначала остановите шлюз или выберите другую подписку")
			}
			msg = "Подписка удалена"
			g.db.Feeds = slices.DeleteFunc(g.db.Feeds, func(s Feed) bool { return s.ID == in.ID })
		}
		e = g.save()
		g.mu.Unlock()
	}
	if e != nil {
		msg += " · " + e.Error()
	}
	a.event(msg, e != nil)
	return e
}
func (a *App) event(msg string, failed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.record("gateway", msg, failed)
	_ = a.save()
}
func (g *Gateway) relay(conn net.Conn) {
	defer conn.Close()
	g.mu.Lock()
	p := g.active
	g.mu.Unlock()
	if !p.running() {
		return
	}
	dest, e := net.DialTimeout("tcp", p.addr, 2*time.Second)
	if e != nil {
		return
	}
	defer dest.Close()
	go func() { io.Copy(dest, conn); dest.(*net.TCPConn).CloseWrite() }()
	io.Copy(countingWriter{conn, &g.bytes}, dest)
}

type countingWriter struct {
	w     io.Writer
	bytes *atomic.Uint64
}

func (w countingWriter) Write(b []byte) (int, error) {
	n, e := w.w.Write(b)
	w.bytes.Add(uint64(n))
	return n, e
}
func (a *App) startGateway() error {
	g := &a.g
	g.file = filepath.Join(a.dir, "proxies.json")
	b, e := os.ReadFile(g.file)
	if e == nil {
		if e = json.Unmarshal(b, &g.db); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	addr := os.Getenv("XGM_SOCKS")
	if addr == "" {
		addr = "127.0.0.1:10881"
	}
	l, e := net.Listen("tcp4", addr)
	if e != nil {
		return e
	}
	if id := g.db.Active; id != "" {
		go func() { _ = a.gatewayAction(Request{Action: "switch", ID: id}) }()
	}
	go func() {
		for {
			conn, e := l.Accept()
			if e != nil {
				return
			}
			go g.relay(conn)
		}
	}()
	return nil
}
