package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

const base = "https://raw.githubusercontent.com/v2fly/domain-list-community/master/data/"
const tg = "https://core.telegram.org/resources/cidr.txt"

var catalog = []Service{{ID: "youtube", Name: "YouTube"}, {ID: "telegram", Name: "Telegram"}, {ID: "whatsapp", Name: "WhatsApp"}, {ID: "instagram", Name: "Instagram"}, {ID: "chatgpt", Name: "ChatGPT"}}

type Snapshot struct {
	Entries []string
	At      int64
	Skipped int
}
type Service struct {
	Custom, Published bool
	Route             string
	Scope             Row
	ID, Name          string
	Current           Snapshot
	Previous          *Snapshot
	Manual, Excluded  []string
	Auto              bool
	Error             string
	Attempt, Applied  int64
	Live              []string
	Observed          int64
}

func (s Service) effective() []string {
	excluded := map[string]bool{}
	for _, v := range s.Excluded {
		excluded[v] = true
	}
	out := slices.Clone(s.Manual)
	for _, v := range s.Current.Entries {
		if !excluded[v] {
			out = append(out, v)
		}
	}
	return unique(out)
}
func unique(v []string) []string { slices.Sort(v); return slices.Compact(v) }

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var tld = regexp.MustCompile(`^[a-z][a-z0-9-]+$`)

func domain(v string) bool {
	if len(v) > 253 {
		return false
	}
	a := strings.Split(v, ".")
	if len(a) < 2 || !tld.MatchString(a[len(a)-1]) {
		return false
	}
	for _, part := range a {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

var reserved = []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3"}

func network(v string) (string, error) {
	if !strings.Contains(v, "/") {
		v += "/32"
	}
	p, e := netip.ParsePrefix(v)
	if e != nil || !p.Addr().Is4() || p.Bits() < 8 || p != p.Masked() {
		return "", fmt.Errorf("некорректная IPv4-сеть %q", v)
	}
	for _, b := range reserved {
		if p.Overlaps(netip.MustParsePrefix(b)) {
			return "", fmt.Errorf("служебная сеть %s", v)
		}
	}
	if p.Bits() == 32 {
		return p.Addr().String(), nil
	}
	return p.String(), nil
}
func isIP(v string) bool      { return strings.Contains(v, "/") || netipAddr(v) }
func netipAddr(v string) bool { a, e := netip.ParseAddr(v); return e == nil && a.Is4() }
func manual(text string) ([]string, error) {
	var a []string
	for _, line := range strings.Split(text, "\n") {
		v := strings.ToLower(strings.TrimSpace(line))
		if v == "" {
			continue
		}
		if isIP(v) {
			var e error
			v, e = network(v)
			if e != nil {
				return nil, e
			}
		} else if !domain(strings.TrimPrefix(v, "full:")) {
			return nil, fmt.Errorf("проверьте значение %q", v)
		}
		a = append(a, v)
	}
	if len(a) > 1000 {
		return nil, errors.New("не более 1000 записей")
	}
	return unique(a), nil
}
func parse(text string, ip bool) ([]string, int, error) {
	var a []string
	skip := 0
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(strings.SplitN(line, "#", 2)[0])
		if len(f) == 0 {
			continue
		}
		v := strings.ToLower(f[0])
		if ip {
			if p, e := netip.ParsePrefix(v); e == nil && p.Addr().Is6() {
				skip++
				continue
			}
			n, e := network(v)
			if e != nil {
				return nil, skip, e
			}
			a = append(a, n)
			continue
		}
		if slices.Contains(f, "@ads") || slices.Contains(f, "@telemetry") || strings.HasPrefix(v, "regexp:") || strings.HasPrefix(v, "keyword:") {
			skip++
			continue
		}
		v = strings.TrimPrefix(v, "domain:")
		if !domain(strings.TrimPrefix(v, "full:")) {
			if label.MatchString(v) {
				skip++
				continue
			}
			return nil, skip, fmt.Errorf("недопустимый домен %q", v)
		}
		a = append(a, v)
	}
	a = unique(a)
	if len(a) == 0 || len(a) > 2000 {
		return nil, skip, errors.New("пустой или слишком большой список")
	}
	return a, skip, nil
}

type Fetch func(string) (string, error)

func download(url string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return "", e
	}
	c := http.Client{CheckRedirect: func(r *http.Request, p []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := c.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("%s: HTTP %d", req.URL.Host, res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 512*1024+1))
	if len(b) > 512*1024 {
		return "", errors.New("источник больше 512 КиБ")
	}
	return string(b), e
}

var category = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

func update(s *Service, get Fetch) error {
	if s.Custom {
		return nil
	}
	id := s.ID
	if id == "chatgpt" {
		id = "openai"
	}
	seen := map[string]bool{}
	var expand func(string) (string, error)
	expand = func(k string) (string, error) {
		if seen[k] {
			return "", nil
		}
		if !category.MatchString(k) || len(seen) >= 12 {
			return "", errors.New("неподдерживаемая вложенная категория")
		}
		seen[k] = true
		body, err := get(base + k)
		if err != nil {
			return "", err
		}
		var lines []string
		for _, line := range strings.Split(body, "\n") {
			v := strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
			if strings.HasPrefix(v, "include:") {
				v, err = expand(strings.TrimPrefix(v, "include:"))
				if err != nil {
					return "", err
				}
			}
			lines = append(lines, v)
		}
		return strings.Join(lines, "\n"), nil
	}
	text, e := expand(id)
	if e != nil {
		return e
	}
	entries, skip, e := parse(text, false)
	if e != nil {
		return e
	}
	// These two community categories also list typo and follower-sales domains.
	if id == "instagram" || id == "whatsapp" {
		roots := map[string][]string{"instagram": {"instagram.com", "cdninstagram.com", "ig.me", "igcdn.com", "igsonar.com", "igtv.com"}, "whatsapp": {"wa.me", "whatsapp.com", "whatsapp.net", "whatsapp.org", "whatsappbrand.com"}}[id]
		entries = slices.DeleteFunc(entries, func(v string) bool {
			d := strings.TrimPrefix(v, "full:")
			for _, root := range roots {
				if d == root || strings.HasSuffix(d, "."+root) {
					return false
				}
			}
			skip++
			return true
		})
	}
	required := map[string]string{"youtube": "googlevideo.com", "telegram": "telegram.org", "instagram": "instagram.com", "whatsapp": "whatsapp.com", "openai": "chatgpt.com"}
	if !slices.Contains(entries, required[id]) {
		return errors.New("отсутствует основной домен, оставлен предыдущий список")
	}
	if id == "telegram" {
		body, err := get(tg)
		if err != nil {
			return err
		}
		ips, n, err := parse(body, true)
		if err != nil {
			return err
		}
		entries = unique(append(entries, ips...))
		skip += n
	}
	if len(entries)*2 < len(s.Current.Entries) {
		return errors.New("список сократился более чем вдвое, оставлен предыдущий")
	}
	if s.Current.At > 0 && !slices.Equal(entries, s.Current.Entries) {
		old := s.Current
		s.Previous = &old
	}
	s.Current = Snapshot{entries, time.Now().Unix(), skip}
	return nil
}
