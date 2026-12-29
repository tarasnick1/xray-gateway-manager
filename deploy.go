package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const configPath = "xray-config/config.json"

type Deployment struct {
	Node, Name, Digest, Backup, Message string
	Follow, Failover, Pending           bool
	Failures, Cursor                    int
	Checked, Changed                    int64
}
type target struct {
	read    func() (string, error)
	write   func(string) error
	restart func() error
}

func routerConfig(n Pair) ([]byte, error) {
	b, e := coreConfig(n, 1080)
	if e != nil {
		return nil, e
	}
	var cfg map[string]json.RawMessage
	if e = json.Unmarshal(b, &cfg); e != nil {
		return nil, e
	}
	cfg["inbounds"] = json.RawMessage(`[{"listen":"127.0.0.1","port":1080,"protocol":"socks","settings":{"auth":"noauth","ip":"127.0.0.1","udp":true}}]`)
	return json.Marshal(cfg)
}
func running(c Row) bool { return c["running"] == "true" || c["status"] == "running" }
func (r Router) container(c *http.Client) (Row, error) {
	var rows []Row
	if e := r.req(c, "GET", "/container?name=xray-v5&.proplist=.id,name,running,status,mountlists", nil, &rows); e != nil {
		return nil, e
	}
	if len(rows) != 1 || rows[0]["name"] != "xray-v5" || rows[0]["mountlists"] != "xray-config" || !validID.MatchString(rows[0][".id"]) {
		return nil, errors.New("Проверьте контейнер xray-v5 и mountlists=xray-config")
	}
	return rows[0], nil
}
func (r Router) destination(c *http.Client, restore bool) (target, error) {
	var d target
	row, e := r.container(c)
	if e != nil {
		return d, e
	}
	if !running(row) && !restore {
		return d, errors.New("Контейнер xray-v5 не запущен")
	}
	var mounts []Row
	if e = r.req(c, "GET", "/container/mounts?list=xray-config&.proplist=list,src,dst,mode", nil, &mounts); e != nil {
		return d, e
	}
	if len(mounts) != 1 || mounts[0]["list"] != "xray-config" || strings.TrimPrefix(mounts[0]["src"], "/") != "xray-config" || mounts[0]["dst"] != "/etc/xray" || mounts[0]["mode"] != "ro" {
		return d, errors.New("Ожидается /xray-config → /etc/xray в режиме ro")
	}
	path := "/file/" + url.PathEscape(configPath)
	d.read = func() (string, error) {
		var f Row
		if err := r.req(c, "GET", path, nil, &f); err != nil {
			return "", err
		}
		if f["name"] != configPath {
			return "", errors.New("Не найден " + configPath)
		}
		raw := f["contents"]
		if raw == "" && f["size"] != "0" {
			var parts []Row
			if err := r.req(c, "POST", "/file/read", Row{"file": configPath, "offset": "0", "chunk-size": "32768"}, &parts); err != nil {
				return "", fmt.Errorf("Не удалось прочитать config.json. %w", err)
			}
			for _, p := range parts {
				raw += p["data"]
			}
		}
		if len(raw) > 32000 || fmt.Sprint(len(raw)) != f["size"] {
			return "", errors.New("Файл прочитан не полностью или превышает 32 000 байт")
		}
		return raw, nil
	}
	d.write = func(s string) error { return r.req(c, "PATCH", path, Row{"contents": s}, nil) }
	d.restart = func() error {
		id := row[".id"]
		status := func() (bool, error) {
			now, err := r.container(c)
			if err != nil {
				return false, err
			}
			if now[".id"] != id {
				return false, errors.New("Контейнер был заменён")
			}
			return running(now), nil
		}
		up, err := status()
		if err != nil {
			return err
		}
		if up {
			if err = r.req(c, "POST", "/container/stop", Row{"numbers": id}, nil); err != nil {
				return err
			}
			for i := 0; i < 20 && up; i++ {
				time.Sleep(time.Second)
				up, err = status()
				if err != nil {
					return err
				}
			}
			if up {
				return errors.New("xray-v5 не остановился")
			}
		}
		if err = r.req(c, "POST", "/container/start", Row{"numbers": id}, nil); err != nil {
			return err
		}
		stable := 0
		for i := 0; i < 35; i++ {
			time.Sleep(time.Second)
			up, err = status()
			if err != nil {
				return err
			}
			if up {
				stable++
				if stable >= 25 {
					return nil
				}
			} else if stable > 0 {
				break
			}
		}
		return errors.New("Не подтверждён запуск xray-v5")
	}
	return d, nil
}

func (d target) put(s string) error {
	if e := d.write(s); e != nil {
		return e
	}
	got, e := d.read()
	if e != nil {
		return e
	}
	if got != s {
		return errors.New("Файл после записи отличается")
	}
	return nil
}

var unresolved = errors.New("нужна проверка файла и восстановление из копии")

func (d target) replace(old, next string, verify func() error) error {
	cur, e := d.read()
	if e != nil {
		return e
	}
	if cur != old {
		return errors.New("Файл изменён извне")
	}
	e = d.put(next)
	restarted := e == nil
	if restarted {
		e = d.restart()
	}
	if e == nil && verify != nil {
		e = verify()
	}
	if e == nil {
		return nil
	}
	cur, readErr := d.read()
	if readErr != nil || cur != old && cur != next && !strings.HasPrefix(next, cur) {
		return fmt.Errorf("%v · %w", e, unresolved)
	}
	if cur != old && d.put(old) != nil {
		return fmt.Errorf("%v · %w", e, unresolved)
	}
	if restarted && d.restart() != nil {
		return fmt.Errorf("%v · %w", e, unresolved)
	}
	return fmt.Errorf("%v · сохранён прежний файл", e)
}

func (a *App) storeDeploy(s Deployment, msg string, bad bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if msg != "" {
		s.Message = msg
		a.record("gateway", msg, bad)
	}
	a.st.Deploy = s
	return a.save()
}
func (a *App) backupPath(r Router) string {
	return filepath.Join(a.dir, "router-"+fingerprint([]byte(r.URL+"|"+r.Pin))+".backup")
}
func (a *App) deploy(r Router, s *Deployment, n Pair, action string) error {
	if r.Pin == "" {
		return errors.New("Для передачи нужен проверенный SHA-256 роутера")
	}
	c, e := r.client()
	if e != nil {
		return e
	}
	defer c.CloseIdleConnections()
	restore := action == "mtRestore"
	d, e := r.destination(c, restore)
	if e != nil {
		return e
	}
	old, e := d.read()
	if e != nil {
		return e
	}
	file := a.backupPath(r)
	if restore {
		b, err := os.ReadFile(file)
		if err != nil || s.Backup == "" || fingerprint(b) != s.Backup || !json.Valid(b) {
			return errors.New("Нет проверенной копии для этого роутера")
		}
		if fingerprint([]byte(old)) != s.Digest && fingerprint([]byte(old)) != s.Backup {
			return errors.New("Файл изменён вне панели. Автоматическая замена запрещена")
		}
		if old != string(b) {
			if e = d.put(string(b)); e != nil {
				return e
			}
		}
		if e = d.restart(); e != nil {
			return e
		}
		*s = Deployment{}
		return nil
	}
	var cfg struct{ Inbounds, Outbounds []json.RawMessage }
	if json.Unmarshal([]byte(old), &cfg) != nil || len(cfg.Inbounds) != 1 || len(cfg.Outbounds) != 1 {
		return errors.New("Нужен JSON с одним входом и одним выходом")
	}
	if action == "mtInspect" {
		return nil
	}
	if s.Pending {
		return unresolved
	}
	if action == "mtAuto" && fingerprint([]byte(old)) != s.Digest {
		return errors.New("Файл изменён вне панели. Повторите ручную отправку")
	}
	b, e := routerConfig(n)
	if e != nil || len(b) > 32000 {
		return errors.New("Не удалось подготовить конфигурацию")
	}
	if string(b) != old {
		candidate, err := startCore(n)
		if err != nil {
			return err
		}
		defer candidate.stop()
		if _, err = candidate.test(); err != nil {
			return err
		}
		if e = os.WriteFile(file+".tmp", []byte(old), 0600); e != nil {
			return e
		}
		if e = os.Rename(file+".tmp", file); e != nil {
			return e
		}
		s.Backup = fingerprint([]byte(old))
		s.Pending = true
		s.Digest = fingerprint(b)
		if e = a.storeDeploy(*s, "Создана копия. Обновление xray-v5", false); e != nil {
			return e
		}
		e = d.replace(old, string(b), func() error { _, err := candidate.test(); return err })
		s.Pending = errors.Is(e, unresolved)
		if e != nil {
			if !s.Pending {
				s.Digest = s.Backup
			}
			return e
		}
	}
	s.Digest = fingerprint(b)
	s.Changed = time.Now().Unix()
	s.Node = n.ID
	s.Name = n.Name
	s.Failures = 0
	s.Cursor = 0
	return nil
}

func (a *App) manage(action, id string, enable bool) error {
	if !a.busy.TryLock() {
		return errors.New("Идёт синхронизация, повторите позже")
	}
	defer a.busy.Unlock()
	if !a.g.changing.TryLock() {
		return errors.New("Идёт проверка узлов")
	}
	defer a.g.changing.Unlock()
	a.mu.Lock()
	r, s := a.st.Router, a.st.Deploy
	a.mu.Unlock()
	g := &a.g
	info := g.info()
	pair := func(id string) Pair {
		g.mu.Lock()
		defer g.mu.Unlock()
		if n := g.find(id); n != nil {
			return *n
		}
		return Pair{}
	}
	n := pair(info.Active)
	fail := func(e error) error {
		s.Follow = false
		s.Failover = false
		if err := a.storeDeploy(s, e.Error(), true); err != nil {
			return err
		}
		return e
	}
	if action == "mtFollow" || action == "mtFailover" {
		if enable && (s.Pending || s.Node == "" || s.Node != info.Active || !info.Running) {
			return errors.New("Сначала отправьте активный профиль на MikroTik")
		}
		if action == "mtFollow" {
			s.Follow = enable
			if !enable {
				s.Failover = false
			}
		} else {
			s.Failover = enable
			if enable {
				s.Follow = true
			}
		}
		s.Failures = 0
		return a.storeDeploy(s, "Настройки автоматизации сохранены", false)
	}
	if action == "mtWatch" {
		if !s.Follow || s.Pending || n.ID == "" {
			return nil
		}
		if n.ID == s.Node {
			if !s.Failover {
				return nil
			}
			chosen := s.pick(time.Now().Unix(), n, info.Nodes, func(id string) bool { return g.check(id, false) == nil })
			if chosen == "" {
				if s.Failures >= 3 && s.Checked-s.Changed >= 300 {
					return a.storeDeploy(s, "Нет проверенного запасного узла. Повтор через минуту", true)
				}
				if s.Failures == 0 {
					s.Message = "YouTube доступен через профиль на хосте панели"
				}
				return a.storeDeploy(s, "", false)
			}
			n = pair(chosen)
		} else if !info.Running {
			return nil
		}
		action = "mtAuto"
	}
	if action == "mtPush" && (id == "" || n.ID != id || !info.Running) {
		return errors.New("Выберите и запустите профиль заново")
	}
	if action == "mtRestore" {
		s.Follow = false
		s.Failover = false
	}
	if e := a.deploy(r, &s, n, action); e != nil {
		if action == "mtInspect" {
			return e
		}
		return fail(e)
	}
	if action == "mtAuto" && n.ID != info.Active {
		if e := g.check(n.ID, true); e != nil {
			if err := a.deploy(r, &s, Pair{}, "mtRestore"); err != nil {
				return fail(err)
			}
			return fail(errors.New("Локальное переключение не удалось. Возвращена копия"))
		}
	}
	msg := "Профиль на MikroTik · " + s.Name
	if action == "mtInspect" {
		msg = "xray-v5 работает. Монтирование и чтение файла проверены"
	}
	if action == "mtRestore" {
		msg = "Прежний файл восстановлен. Автоматика выключена"
	}
	return a.storeDeploy(s, msg, false)
}
func (a *App) watchRouter() {
	for range time.Tick(time.Minute) {
		a.mu.Lock()
		on := a.st.Deploy.Follow && !a.st.Deploy.Pending
		a.mu.Unlock()
		if on {
			_ = a.manage("mtWatch", "", false)
		}
	}
}

// Probe at most three alternatives per tick, staying within the active subscription.
func (s *Deployment) pick(now int64, current Pair, nodes []Node, ok func(string) bool) string {
	s.Checked = now
	if ok(current.ID) {
		s.Failures = 0
		return ""
	}
	s.Failures++
	if s.Failures < 3 || now-s.Changed < 300 {
		return ""
	}
	var pool []string
	for _, n := range nodes {
		if n.Feed == current.Feed && n.ID != current.ID {
			pool = append(pool, n.ID)
		}
	}
	for i := 0; i < 3 && i < len(pool); i++ {
		id := pool[s.Cursor%len(pool)]
		s.Cursor++
		if ok(id) {
			return id
		}
	}
	return ""
}
