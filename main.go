package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed web
var web embed.FS

type Event struct {
	At          int64
	ID, Message string
	Failed      bool
}
type State struct {
	RouteTemplate Row
	Deploy        Deployment
	Services      []Service
	Router        Router
	Identity      string
	Events        []Event
}
type App struct {
	g        Gateway
	stats    history
	mu       sync.Mutex
	busy     sync.Mutex
	st       State
	dir      string
	admin    credentials
	sessions map[string]time.Time
	failures int
	until    time.Time
}

func token() string {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func (a *App) save() error {
	b, err := json.Marshal(a.st)
	if err != nil {
		return err
	}
	file := filepath.Join(a.dir, "state.json")
	if err = os.WriteFile(file+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}
func (a *App) record(id, msg string, bad bool) {
	a.st.Events = append([]Event{{time.Now().Unix(), id, msg, bad}}, a.st.Events...)
	if len(a.st.Events) > 100 {
		a.st.Events = a.st.Events[:100]
	}
}
func (a *App) load() error {
	if err := os.MkdirAll(a.dir, 0700); err != nil {
		return err
	}
	a.sessions = map[string]time.Time{}
	if e := a.loadAdmin(); e != nil {
		return e
	}
	b, e := os.ReadFile(filepath.Join(a.dir, "state.json"))
	if e == nil {
		return json.Unmarshal(b, &a.st)
	}
	if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	a.st.Services = slices.Clone(catalog)
	if pwFile := os.Getenv("XGM_PASSWORD_FILE"); pwFile != "" {
		raw, e := os.ReadFile(pwFile)
		if e != nil {
			return e
		}
		a.st.Router = Router{os.Getenv("XGM_ROUTER"), os.Getenv("XGM_USER"), strings.TrimSpace(string(raw)), os.Getenv("XGM_PIN")}
		a.st.Identity, e = a.st.Router.identity()
		if e != nil {
			return e
		}
		a.record("", "Подключён "+a.st.Identity, false)
	}
	return a.save()
}

type Request struct {
	Mode                                                                             string
	ID, Name, Action, Password, NewPassword, URL, User, Pin, Manual, Excluded, Token string
	Enable                                                                           bool
}

func (a *App) work(in Request, scheduled bool) (any, error) {
	if !a.busy.TryLock() {
		return nil, errors.New("идёт обновление, повторите после завершения")
	}
	defer a.busy.Unlock()
	a.mu.Lock()
	r := a.st.Router
	a.mu.Unlock()
	switch in.Action {
	case "createService", "saveService", "removeLocal":
		return a.customService(in)
	case "routeStatus":
		return r.routeStatus()
	}
	if in.Action == "connect" {
		if in.Password == "" && r.URL == in.URL && r.User == in.User && r.Pin == in.Pin {
			in.Password = r.Password
		}
		next := Router{strings.TrimRight(strings.TrimSpace(in.URL), "/"), strings.TrimSpace(in.User), in.Password, strings.ToLower(strings.ReplaceAll(strings.TrimSpace(in.Pin), ":", ""))}
		name, err := next.identity()
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if r != next {
			if r.URL != next.URL || r.Pin != next.Pin {
				a.st.Deploy = Deployment{}
				a.st.RouteTemplate = nil
			} else {
				a.st.Deploy.Follow = false
				a.st.Deploy.Failover = false
			}
			for i := range a.st.Services {
				s := &a.st.Services[i]
				s.Auto = false
				s.Route = ""
				s.Scope = nil
				s.Published = false
				s.Applied = 0
				s.Live = nil
				s.Observed = 0
			}
		}
		a.st.Router = next
		a.st.Identity = name
		a.record("", "HTTPS · "+name, false)
		return name, a.save()
	}
	var failed []string
	for i := range a.st.Services {
		a.mu.Lock()
		s := a.st.Services[i]
		a.mu.Unlock()
		if in.ID != s.ID && !(in.ID == "all" && (in.Action == "refresh" || in.Action == "dns")) {
			continue
		}
		if scheduled && time.Now().Unix()-s.Attempt < 86400 {
			continue
		}
		var msg string
		var err error
		var result any
		switch in.Action {
		case "routePreview", "routeApply", "cleanPreview", "cleanApply":
			return a.routing(in, r, i, s)
		case "refresh":
			was := s.Current.Entries
			s.Attempt = time.Now().Unix()
			err = update(&s, download)
			if err == nil && !slices.Equal(was, s.Current.Entries) {
				s.Applied = 0
			}
			if err == nil {
				msg = fmt.Sprintf("Загружено записей: %d", len(s.Current.Entries))
			}
		case "dns":
			err = r.probe(s)
			if err == nil {
				var p Plan
				p, err = r.preview(s)
				if err == nil {
					s.Live = p.Live
					s.Observed = time.Now().Unix()
					msg = fmt.Sprintf("DNS RouterOS · динамических IP: %d", len(p.Live))
				}
			}
		case "edit":
			if s.Custom {
				return nil, errors.New("Используйте редактор сервиса")
			}
			s.Manual, err = manual(in.Manual)
			if err != nil {
				return nil, err
			}
			s.Excluded, err = manual(in.Excluded)
			if err != nil {
				return nil, err
			}
			for _, v := range s.Manual {
				if slices.Contains(s.Excluded, v) {
					return nil, fmt.Errorf("%s есть в обоих списках", v)
				}
			}
			s.Auto = false
			s.Applied = 0
			msg = "Ручные изменения сохранены. Автосинхронизация выключена"
		case "rollback":
			if s.Previous == nil {
				return nil, errors.New("нет предыдущего снимка")
			}
			old := s.Current
			s.Current = *s.Previous
			s.Previous = &old
			s.Auto = false
			s.Applied = 0
			msg = "Восстановлен предыдущий снимок. Проверьте изменения перед отправкой"
		case "auto":
			if in.Enable && s.Applied == 0 {
				return nil, errors.New("сначала выполните синхронизацию")
			}
			s.Auto = in.Enable
			msg = "Автосинхронизация выключена"
			if s.Auto {
				msg = "Автосинхронизация включена"
			}
		case "preview", "apply":
		default:
			return nil, errors.New("неизвестная операция")
		}
		syncNow := in.Action == "apply" || in.Action == "refresh" && s.Auto
		if err == nil && in.Action == "refresh" && s.Auto {
			_ = r.probe(s)
		}
		if err == nil && (syncNow || in.Action == "preview") {
			if s.Current.At == 0 || len(s.effective()) == 0 {
				err = errors.New("нет проверенных данных для отправки")
			} else {
				var p Plan
				p, err = r.preview(s)
				if err == nil {
					s.Live = p.Live
					s.Observed = time.Now().Unix()
					if in.Action == "preview" {
						result = p
					}
					if syncNow {
						if in.Action == "apply" && in.Token != p.Token {
							err = errors.New("данные изменились, повторите сравнение")
						} else if in.Action == "refresh" && (len(p.Remove) > 10 || len(p.Remove)*4 > p.Matched+len(p.Remove) || len(p.Add) > 40) {
							err = errors.New("крупное изменение требует ручного сравнения")
						} else {
							if s.Custom && !s.Published {
								s.Published = true
								a.mu.Lock()
								a.st.Services[i] = s
								saveErr := a.save()
								a.mu.Unlock()
								if saveErr != nil {
									return nil, saveErr
								}
							}
							err = r.apply(p)
							if err == nil {
								var after Plan
								after, err = r.preview(s)
								if err == nil && (len(after.Add) > 0 || len(after.Remove) > 0) {
									err = errors.New("RouterOS ещё не совпадает со снимком, повторите сравнение")
								}
								if err == nil {
									s.Live = after.Live
									s.Applied = time.Now().Unix()
									msg = fmt.Sprintf("%s · записано %d, удалено %d, защищено %d", a.st.Identity, len(p.Add), len(p.Remove), len(p.Protected))
									result = after
								}
							}
						}
					}
				}
			}
		}
		if err == nil && in.Action == "refresh" && s.Auto && s.Route != "" {
			err = r.reconcile(s, a.st.RouteTemplate)
		}
		if err != nil {
			msg = err.Error()
			failed = append(failed, s.Name+" · "+msg)
			s.Error = msg
		} else if in.Action != "auto" && in.Action != "preview" {
			s.Error = ""
		}
		a.mu.Lock()
		a.st.Services[i] = s
		if msg != "" {
			a.record(s.ID, msg, err != nil)
		}
		saveErr := a.save()
		a.mu.Unlock()
		if saveErr != nil {
			return nil, saveErr
		}
		if in.ID != "all" {
			return result, err
		}
	}
	if len(failed) > 0 {
		return nil, errors.New(strings.Join(failed, " • "))
	}
	if in.ID != "all" {
		return nil, errors.New("неизвестный сервис")
	}
	return nil, nil
}
func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	send := func(code int, v any) { w.WriteHeader(code); json.NewEncoder(w).Encode(v) }
	fail := func(code int, msg string) { send(code, map[string]string{"error": msg}) }
	if r.Method != "POST" || r.Header.Get("X-XGM") != "1" {
		fail(403, "недопустимый запрос")
		return
	}
	var in Request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&in) != nil {
		fail(400, "проверьте запрос")
		return
	}
	a.mu.Lock()
	now := time.Now()
	for k, end := range a.sessions {
		if now.After(end) {
			delete(a.sessions, k)
		}
	}
	cookie, _ := r.Cookie("xgm")
	if in.Action == "auth" {
		status := map[string]bool{"SignedIn": cookie != nil && a.sessions[cookie.Value].After(now), "First": a.admin.first, "Legacy": a.admin.legacy != ""}
		a.mu.Unlock()
		send(200, status)
		return
	}
	if in.Action == "session" {
		allowed := cookie != nil && a.sessions[cookie.Value].After(now)
		a.mu.Unlock()
		send(200, allowed)
		return
	}
	if in.Action == "login" {
		defer a.mu.Unlock()
		if now.Before(a.until) {
			fail(429, "Повторите через минуту")
			return
		}
		if in.User != "admin" || !a.admin.valid(in.Password) {
			a.failedAuth(now)
			fail(401, "Неверный логин или пароль")
			return
		}
		a.failures = 0
		id := token()
		a.sessions[id] = now.Add(12 * time.Hour)
		http.SetCookie(w, &http.Cookie{Name: "xgm", Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
		send(200, true)
		return
	}
	if cookie == nil || !a.sessions[cookie.Value].After(now) {
		a.mu.Unlock()
		fail(401, "Войдите в панель")
		return
	}
	if in.Action == "logout" {
		delete(a.sessions, cookie.Value)
		clearCookie(w, r)
		a.mu.Unlock()
		send(200, true)
		return
	}
	if in.Action == "changePassword" {
		status, msg := a.changePassword(in, now)
		a.mu.Unlock()
		if status != 200 {
			fail(status, msg)
			return
		}
		clearCookie(w, r)
		send(200, true)
		return
	}
	if a.admin.first {
		a.mu.Unlock()
		fail(403, "Сначала задайте пароль администратора")
		return
	}
	if in.Action == "state" {
		out := a.st
		out.Router.Password = ""
		send(200, out)
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	switch in.Action {
	case "mtPush", "mtRestore", "mtInspect", "mtFailover", "mtFollow":
		if e := a.manage(in.Action, in.ID, in.Enable); e != nil {
			fail(400, e.Error())
		} else {
			send(200, true)
		}
		return
	case "gateway":
		info := a.g.info()
		a.mu.Lock()
		info.Deploy = a.st.Deploy
		a.mu.Unlock()
		send(200, info)
		return
	case "metrics":
		a.stats.Lock()
		send(200, a.stats.points)
		a.stats.Unlock()
		return
	case "feed", "test", "switch", "stop", "batch", "forget", "cancel":
		if err := a.gatewayAction(in); err != nil {
			fail(400, err.Error())
		} else {
			send(200, true)
		}
		return
	}
	res, e := a.work(in, false)
	if e != nil {
		fail(400, e.Error())
		return
	}
	send(200, res)
}
func main() {
	dir := os.Getenv("XGM_DATA")
	if dir == "" {
		dir = "data"
	}
	app := &App{dir: dir}
	if e := app.load(); e != nil {
		log.Fatal(e)
	}
	if e := app.startGateway(); e != nil {
		log.Fatal(e)
	}
	go app.monitor()
	go app.watchRouter()
	go func() {
		for {
			if _, e := app.work(Request{ID: "all", Action: "refresh"}, true); e != nil {
				log.Print(e)
			}
			time.Sleep(10 * time.Minute)
		}
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/api", app.api)
	root, _ := fs.Sub(web, "web")
	mux.Handle("/", http.FileServer(http.FS(root)))
	addr := os.Getenv("XGM_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
	log.Println("Xray Manager", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: http.NewCrossOriginProtection().Handler(handler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}).ListenAndServe())
}
