package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

var serviceKey = regexp.MustCompile("^[a-z][a-z0-9-]{0,30}$")
var serviceName = regexp.MustCompile(`^[\pL\pN][\pL\pN ._()+-]{0,47}$`)

func (a *App) customService(in Request) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := in.ID
	if in.Action == "createService" {
		if !serviceKey.MatchString(id) {
			return nil, errors.New("Код должен начинаться с буквы a–z. Допустимы цифры и дефис, до 31 знака")
		}
		id = "svc-" + id
	}
	i := slices.IndexFunc(a.st.Services, func(v Service) bool { return v.ID == id })
	if in.Action == "createService" {
		if i >= 0 {
			return nil, errors.New("Этот код уже занят")
		}
	} else if i < 0 || !a.st.Services[i].Custom {
		return nil, errors.New("Нужен пользовательский сервис")
	}
	before := slices.Clone(a.st.Services)
	if in.Action == "removeLocal" {
		if before[i].Published || before[i].Route != "" {
			return nil, errors.New("Сначала удалите записи панели с роутера")
		}
		a.st.Services = slices.Delete(a.st.Services, i, i+1)
	} else {
		name := strings.TrimSpace(in.Name)
		if !serviceName.MatchString(name) {
			return nil, errors.New("Укажите название до 48 знаков без специальных символов")
		}
		entries, e := manual(in.Manual)
		if e != nil {
			return nil, e
		}
		if len(entries) == 0 {
			return nil, errors.New("Укажите хотя бы один домен или IPv4")
		}
		s := Service{ID: id, Custom: true}
		if i >= 0 {
			s = before[i]
		}
		s.Name = name
		s.Manual = entries
		s.Auto = false
		s.Applied = 0
		s.Current.At = time.Now().Unix()
		s.Error = ""
		if i < 0 {
			a.st.Services = append(a.st.Services, s)
		} else {
			a.st.Services[i] = s
		}
	}
	if e := a.save(); e != nil {
		a.st.Services = before
		return nil, e
	}
	return id, nil
}

const manglePath = "/ip/firewall/mangle"

func routeTag(id, proto string) string { return "xgm:route:" + id + ":" + proto }
func ownedRoute(r Row, id string) bool {
	proto := r["protocol"]
	return (proto == "tcp" || proto == "udp") && r["comment"] == routeTag(id, proto) && r["dst-address-list"] == id && r["chain"] == "prerouting" && r["action"] == "mark-routing" && r["dynamic"] != "true" && validID.MatchString(r[".id"])
}
func routeFields(row Row) Row {
	fields := maps.Clone(row)
	for _, k := range []string{".id", "bytes", "packets", "dynamic", "invalid", "disabled", "log", "log-prefix", "comment", "creation-time", "last-matched"} {
		delete(fields, k)
	}
	return fields
}

// Adoption changes only the two comments. A retry can finish a partial migration.
func adoptYouTube(s Service, rows []Row) (Plan, error) {
	if s.ID != "youtube" {
		return Plan{}, errors.New("Перенос доступен только для YouTube")
	}
	var pair []Row
	for _, row := range rows {
		if row["dst-address-list"] != "youtube" || row["chain"] != "prerouting" || row["action"] != "mark-routing" {
			continue
		}
		if row["disabled"] == "true" || row["invalid"] == "true" || row["dynamic"] == "true" || !validID.MatchString(row[".id"]) {
			return Plan{}, errors.New("Проверьте состояние правил YouTube в Mangle")
		}
		pair = append(pair, row)
	}
	if len(pair) != 2 {
		return Plan{}, errors.New("Для переноса нужна одна пара правил YouTube. Не удаляйте её вручную")
	}
	// Validate all matchers with the same checks as for a new service.
	template, err := routePlan(Service{ID: "template"}, "web", pair)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Scope: template.Scope}
	for _, row := range pair {
		if ownedRoute(row, s.ID) {
			p.Matched++
			continue
		}
		p.Add = append(p.Add, Change{manglePath, row[".id"], row["comment"], Row{"comment": routeTag(s.ID, row["protocol"])}})
	}
	return p, nil
}

// Only reuse a simple, unambiguous LAN policy. Unknown matchers must not be dropped.
func routePlan(s Service, mode string, rows []Row) (Plan, error) {
	if mode == "adopt" {
		return adoptYouTube(s, rows)
	}
	return planFromScope(s, mode, rows, nil)
}
func planFromScope(s Service, mode string, rows []Row, scope Row) (Plan, error) {
	var p Plan
	if mode != "web" && mode != "all" && mode != "off" {
		return p, errors.New("Неизвестный режим")
	}
	own := map[string]Row{}
	base := map[string]Row{}
	for _, row := range rows {
		proto := row["protocol"]
		if ownedRoute(row, s.ID) {
			if mode == "off" {
				p.Remove = append(p.Remove, Change{manglePath, row[".id"], row["comment"], nil})
				continue
			}
			if own[proto] != nil {
				return p, errors.New("Дубликат правила XGM. Сначала выберите «Без правил XGM» и проверьте удаление")
			}
			own[proto] = row
			continue
		}
		if mode == "off" {
			continue
		}
		if row["dst-address-list"] == s.ID && row["chain"] == "prerouting" && row["action"] == "mark-routing" {
			return p, errors.New("Для списка уже есть ручные правила. Панель не создаёт дубликаты")
		}
		if scope != nil {
			if row["dst-address-list"] == "youtube" && row["action"] == "mark-routing" && row["chain"] == "prerouting" && (!ownedRoute(row, "youtube") || !maps.Equal(scope, ruleScope(row))) {
				return p, errors.New("Условия YouTube изменены вручную. Сверьте их перед применением")
			}
			continue
		}
		if row["dst-address-list"] != "youtube" || row["action"] != "mark-routing" || row["chain"] != "prerouting" || row["disabled"] == "true" || row["invalid"] == "true" || row["dynamic"] == "true" {
			continue
		}
		if base[proto] != nil {
			return p, errors.New("Неоднозначные правила YouTube")
		}
		fields := routeFields(row)
		for k := range fields {
			switch k {
			case "chain", "action", "in-interface", "in-interface-list", "src-address", "src-address-list", "dst-address-type", "dst-address-list", "protocol", "dst-port", "new-routing-mark", "passthrough", "connection-mark":
			default:
				return p, fmt.Errorf("Неподдерживаемое условие YouTube: %s", k)
			}
		}
		base[proto] = fields
	}
	if mode != "off" {
		if scope != nil {
			for _, proto := range []string{"tcp", "udp"} {
				fields := maps.Clone(scope)
				fields["protocol"] = proto
				fields["dst-port"] = "443"
				if proto == "tcp" {
					fields["dst-port"] = "80,443"
				}
				base[proto] = fields
			}
		}
		tcp, udp := base["tcp"], base["udp"]
		if tcp == nil || udp == nil || tcp["dst-port"] != "80,443" || udp["dst-port"] != "443" || tcp["dst-address-type"] != "!local" || tcp["passthrough"] != "false" || tcp["new-routing-mark"] == "" || tcp["new-routing-mark"] == "main" ||
			(tcp["in-interface"] == "" && tcp["in-interface-list"] == "") || strings.HasPrefix(tcp["in-interface"]+tcp["in-interface-list"], "!") {
			return p, errors.New("Нужна активная пара правил YouTube для LAN, TCP 80,443 и UDP 443 с отдельной таблицей")
		}
		for k, v := range tcp {
			if k != "protocol" && k != "dst-port" && udp[k] != v {
				return p, errors.New("Правила YouTube имеют разную область действия")
			}
		}
		if len(tcp) != len(udp) {
			return p, errors.New("Разные условия TCP и UDP")
		}
		p.Scope = maps.Clone(tcp)
		delete(p.Scope, "protocol")
		delete(p.Scope, "dst-port")
		delete(p.Scope, "dst-address-list")
	}
	for _, proto := range []string{"tcp", "udp"} {
		old := own[proto]
		tag := routeTag(s.ID, proto)
		if mode == "off" {
			return p, nil
		}
		want := base[proto]
		want["dst-address-list"] = s.ID
		if mode == "all" {
			delete(want, "dst-port")
		}
		if old != nil {
			if maps.Equal(routeFields(old), want) && old["disabled"] != "true" && old["invalid"] != "true" {
				p.Matched++
				continue
			}
			// Recreate to remove obsolete matchers such as dst-port.
			p.Remove = append(p.Remove, Change{manglePath, old[".id"], tag, nil})
		}
		want["comment"] = tag
		p.Add = append(p.Add, Change{manglePath, "", tag, want})
	}
	return p, nil
}
func ruleScope(row Row) Row {
	f := routeFields(row)
	delete(f, "protocol")
	delete(f, "dst-port")
	delete(f, "dst-address-list")
	return f
}
func (r Router) routes() ([]Row, error) {
	c, e := r.client()
	if e != nil {
		return nil, e
	}
	defer c.CloseIdleConnections()
	var rows []Row
	e = r.req(c, "GET", manglePath+"?chain=prerouting", nil, &rows)
	return rows, e
}
func (r Router) routePreview(s Service, mode string, scope Row) (Plan, error) {
	rows, e := r.routes()
	if e != nil {
		return Plan{}, e
	}
	var p Plan
	if mode == "adopt" {
		p, e = adoptYouTube(s, rows)
	} else {
		p, e = planFromScope(s, mode, rows, scope)
	}
	if e != nil {
		return Plan{}, e
	}
	if mode != "off" {
		c, e := r.client()
		if e != nil {
			return Plan{}, e
		}
		defer c.CloseIdleConnections()
		var routes []Row
		if e = r.req(c, "GET", "/ip/route?dst-address=0.0.0.0/0&.proplist=routing-table,active,disabled", nil, &routes); e != nil {
			return Plan{}, e
		}
		if !slices.ContainsFunc(routes, func(v Row) bool {
			return v["routing-table"] == p.Scope["new-routing-mark"] && v["active"] == "true" && v["disabled"] != "true"
		}) {
			return Plan{}, errors.New("Нет активного маршрута по умолчанию в таблице Xray")
		}
	}
	p.Mode = mode
	// Counter increments must not invalidate the confirmation.
	var managed []Row
	for _, row := range rows {
		if ownedRoute(row, s.ID) || mode == "adopt" && row["dst-address-list"] == "youtube" {
			delete(row, "bytes")
			delete(row, "packets")
			delete(row, "last-matched")
			managed = append(managed, row)
		}
	}
	b, _ := json.Marshal([]any{r.URL, r.Pin, s.ID, p, managed})
	p.Token = fingerprint(b)
	return p, nil
}
func (r Router) routeStatus() (map[string]string, error) {
	rows, e := r.routes()
	if e != nil {
		return nil, e
	}
	status := map[string]string{}
	masks := map[string]int{}
	for _, row := range rows {
		id := row["dst-address-list"]
		if id == "" || row["action"] != "mark-routing" || row["disabled"] == "true" || row["invalid"] == "true" {
			continue
		}
		if !ownedRoute(row, id) {
			status[id] = "Вручную"
			continue
		}
		if status[id] == "Вручную" {
			continue
		}
		if row["protocol"] == "tcp" {
			masks[id] |= 1
		} else {
			masks[id] |= 2
		}
		if masks[id] != 3 {
			status[id] = "Частично"
		} else {
			status[id] = "XGM"
		}
	}
	return status, nil
}

// Called with the same writer lock as list synchronization.
func (a *App) routing(in Request, r Router, i int, s Service) (any, error) {
	clear := in.Action == "cleanPreview" || in.Action == "cleanApply"
	var p Plan
	var e error
	if clear {
		if !s.Custom || s.Route != "" {
			return nil, errors.New("Сначала отключите проксирование пользовательского списка")
		}
		off, err := r.routePreview(s, "off", a.st.RouteTemplate)
		if err != nil {
			return nil, err
		}
		if len(off.Remove) > 0 {
			return nil, errors.New("Отключите правила XGM на роутере")
		}
		p, e = r.preview(Service{ID: s.ID})
	} else {
		if in.Mode != "off" && s.Applied == 0 {
			return nil, errors.New("Сначала сравните и отправьте список на MikroTik")
		}
		p, e = r.routePreview(s, in.Mode, a.st.RouteTemplate)
	}
	if e != nil {
		return nil, e
	}
	if in.Action == "routePreview" || in.Action == "cleanPreview" {
		return p, nil
	}
	if p.Token == "" || in.Token != p.Token {
		return nil, errors.New("План изменился. Повторите сравнение")
	}
	if e = r.apply(p); e != nil {
		return nil, e
	}
	if clear {
		check, err := r.preview(Service{ID: s.ID})
		if err != nil {
			return nil, err
		}
		if len(check.Remove) != 0 {
			return nil, errors.New("Повторите очистку")
		}
		s.Auto = false
		s.Published = false
		s.Applied = 0
	} else {
		after, err := r.routePreview(s, in.Mode, a.st.RouteTemplate)
		if err != nil {
			return nil, err
		}
		if len(after.Add)+len(after.Remove) > 0 {
			return nil, errors.New("Правила не совпали. Повторите сравнение")
		}
		s.Route = in.Mode
		if in.Mode == "adopt" {
			s.Route = "web"
		}
		s.Scope = after.Scope
		if s.Route == "off" {
			s.Route = ""
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.st.Services[i] = s
	if in.Mode == "adopt" && !clear {
		a.st.RouteTemplate = maps.Clone(s.Scope)
	}
	label := "Mangle " + in.Mode
	if clear {
		label = "Очистка списка"
	}
	msg := fmt.Sprintf("%s · %s · добавлено %d, удалено %d", s.Name, label, len(p.Add), len(p.Remove))
	if !clear && in.Mode == "adopt" {
		msg = fmt.Sprintf("YouTube · правила переданы панели, изменено комментариев: %d", len(p.Add))
	}
	a.record(s.ID, msg, false)
	return p, a.save()
}
func (r Router) reconcile(s Service, scope Row) error {
	p, e := r.routePreview(s, s.Route, scope)
	if e != nil {
		return e
	}
	if !maps.Equal(s.Scope, p.Scope) || len(p.Remove) > 0 {
		return errors.New("Условия маршрутизации изменились. Сравните правила вручную")
	}
	if len(p.Add) == 0 {
		return nil
	}
	if e = r.apply(p); e != nil {
		return e
	}
	after, e := r.routePreview(s, s.Route, scope)
	if e != nil {
		return e
	}
	if len(after.Add)+len(after.Remove) > 0 {
		return errors.New("Проверьте правила после восстановления")
	}
	return nil
}
