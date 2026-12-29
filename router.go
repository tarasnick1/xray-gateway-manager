package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

type Router struct{ URL, User, Password, Pin string }
type Row map[string]string
type Change struct {
	Path, ID, Value string
	Fields          Row
}
type Plan struct {
	Scope           Row
	Mode            string
	Add, Remove     []Change
	Live, Protected []string
	Matched         int
	Token           string
}

const dnsPath = "/ip/dns/static"
const ipPath = "/ip/firewall/address-list"

func fingerprint(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (r Router) client() (*http.Client, error) {
	u, e := url.Parse(r.URL)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || r.User == "" || r.Password == "" {
		return nil, errors.New("укажите https://IP:порт, логин и пароль")
	}
	a, e := netip.ParseAddr(u.Hostname())
	if e != nil || !a.Is4() || (!a.IsPrivate() && !a.IsLoopback()) {
		return nil, errors.New("нужен локальный IPv4 роутера")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if r.Pin != "" {
		if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(r.Pin) {
			return nil, errors.New("нужен SHA-256 сертификата из WinBox")
		}
		// A manually verified SHA-256 pin is the trust anchor for local certificates.
		cfg.InsecureSkipVerify = true
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			leaf := cs.PeerCertificates[0]
			if fingerprint(leaf.Raw) != r.Pin || time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
				return errors.New("сертификат не совпадает или истёк")
			}
			return nil
		}
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg, IdleConnTimeout: 15 * time.Second}, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
func (r Router) req(c *http.Client, method, path string, v any, out any) error {
	var body io.Reader
	if v != nil {
		b, _ := json.Marshal(v)
		body = bytes.NewReader(b)
	}
	q, e := http.NewRequest(method, r.URL+"/rest"+path, body)
	if e != nil {
		return e
	}
	q.Header.Set("Content-Type", "application/json")
	q.SetBasicAuth(r.User, r.Password)
	res, e := c.Do(q)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		if path == "/file/read" {
			var problem struct{ Detail string }
			// Do not expose arbitrary response content from RouterOS to the browser or logs.
			_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&problem)
			if problem.Detail == "not enough permissions (9)" || res.StatusCode == http.StatusForbidden {
				return errors.New("RouterOS отказал в чтении /file/read. Проверьте ftp и test. Если права уже добавлены, завершите старый сеанс пользователя панели в WinBox и повторите проверку")
			}
		}
		return fmt.Errorf("RouterOS %s %s: HTTP %d", method, strings.Split(path, "?")[0], res.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
	}
	_, e = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return e
}
func (r Router) identity() (string, error) {
	c, e := r.client()
	if e != nil {
		return "", e
	}
	defer c.CloseIdleConnections()
	var m Row
	e = r.req(c, "GET", "/system/identity", nil, &m)
	if e == nil && m["name"] == "" {
		e = errors.New("пустой ответ RouterOS")
	}
	return m["name"], e
}
func (r Router) preview(s Service) (Plan, error) {
	c, e := r.client()
	if e != nil {
		return Plan{}, e
	}
	defer c.CloseIdleConnections()
	var d, a []Row
	if e = r.req(c, "GET", dnsPath+"?.proplist=.id,name,type,comment,match-subdomain,address-list,disabled,dynamic", nil, &d); e != nil {
		return Plan{}, e
	}
	if e = r.req(c, "GET", ipPath+"?list="+url.QueryEscape(s.ID)+"&.proplist=.id,address,comment,list,dynamic,disabled", nil, &a); e != nil {
		return Plan{}, e
	}
	p := plan(s, d, a)
	p.Token = fingerprint([]byte(r.URL + "|" + r.Pin + "|" + p.Token))
	return p, nil
}
func plan(s Service, d, a []Row) Plan {
	p := Plan{}
	tag := "xgm:" + s.ID
	want := map[string]Change{}
	found := map[string]bool{}
	for _, v := range s.effective() {
		if isIP(v) {
			want[v] = Change{ipPath, "", v, Row{"list": s.ID, "address": v, "comment": tag}}
			continue
		}
		key := strings.TrimPrefix(v, "full:")
		sub := "true"
		if key != v {
			sub = "false"
		}
		if _, ok := want[key]; ok && sub == "false" {
			continue
		}
		want[key] = Change{dnsPath, "", v, Row{"type": "FWD", "name": key, "match-subdomain": sub, "address-list": s.ID, "comment": tag}}
	}
	for _, row := range d {
		k := strings.ToLower(row["name"])
		v, ok := want[k]
		own := row["comment"] == tag && row["address-list"] == s.ID && row["type"] == "FWD" && row["dynamic"] != "true"
		if ok {
			found[k] = true
			if !own {
				p.Protected = append(p.Protected, k)
				continue
			}
			if (row["match-subdomain"] == "true") != (v.Fields["match-subdomain"] == "true") || row["disabled"] == "true" {
				v.ID = row[".id"]
				v.Fields["disabled"] = "false"
				p.Add = append(p.Add, v)
			} else {
				p.Matched++
			}
		} else if own {
			p.Remove = append(p.Remove, Change{dnsPath, row[".id"], k, nil})
		}
	}
	for _, row := range a {
		if row["list"] != s.ID {
			continue
		}
		k := strings.TrimSuffix(row["address"], "/32")
		if row["dynamic"] == "true" {
			p.Live = append(p.Live, k)
			continue
		}
		if _, ok := want[k]; ok {
			found[k] = true
			if row["comment"] != tag {
				p.Protected = append(p.Protected, k)
			} else {
				p.Matched++
			}
		} else if row["comment"] == tag {
			p.Remove = append(p.Remove, Change{ipPath, row[".id"], k, nil})
		}
	}
	for k, v := range want {
		if !found[k] {
			p.Add = append(p.Add, v)
		}
	}
	for _, group := range [][]Change{p.Add, p.Remove} {
		sort.Slice(group, func(i, j int) bool { return group[i].Value < group[j].Value })
	}
	slices.Sort(p.Protected)
	slices.Sort(p.Live)
	b, _ := json.Marshal([]any{s.ID, p.Add, p.Remove, p.Protected})
	p.Token = fingerprint(b)
	return p
}

var validID = regexp.MustCompile(`^\*[0-9a-fA-F]+$`)

func (r Router) apply(p Plan) error {
	c, e := r.client()
	if e != nil {
		return e
	}
	defer c.CloseIdleConnections()
	for _, v := range p.Add {
		method, path := "PUT", v.Path
		if v.ID != "" {
			if !validID.MatchString(v.ID) {
				return errors.New("ошибка ID")
			}
			method = "PATCH"
			path += "/" + v.ID
		}
		if e = r.req(c, method, path, v.Fields, nil); e != nil {
			return fmt.Errorf("%s: %w", v.Value, e)
		}
	}
	for _, v := range p.Remove {
		if !validID.MatchString(v.ID) {
			return errors.New("ошибка ID удаления")
		}
		if e = r.req(c, "DELETE", v.Path+"/"+v.ID, nil, nil); e != nil {
			return e
		}
	}
	return nil
}
