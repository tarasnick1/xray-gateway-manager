package main

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var probes = map[string][]string{
	"youtube":   {"www.youtube.com", "i.ytimg.com", "redirector.googlevideo.com", "youtubei.googleapis.com"},
	"telegram":  {"web.telegram.org", "t.me", "telegram.org"},
	"whatsapp":  {"web.whatsapp.com", "whatsapp.net"},
	"instagram": {"www.instagram.com", "i.instagram.com"},
	"chatgpt":   {"chatgpt.com", "api.openai.com", "cdn.oaistatic.com"},
}

// The router owns DNS TTLs. Never convert CDN answers into permanent routes.
func (r Router) probe(s Service) error {
	if _, e := r.client(); e != nil {
		return e
	}
	u, _ := url.Parse(r.URL)
	addr := net.JoinHostPort(u.Hostname(), "53")
	if r.URL == "https://172.30.83.2:8443" {
		addr = "172.30.83.2:1053"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	res := net.Resolver{PreferGo: true, Dial: func(c context.Context, n, _ string) (net.Conn, error) { return new(net.Dialer).DialContext(c, n, addr) }}
	var ok atomic.Int32
	var group sync.WaitGroup
	hosts := probes[s.ID]
	if s.Custom {
		for _, v := range s.effective() {
			if !isIP(v) {
				hosts = append(hosts, strings.TrimPrefix(v, "full:"))
			}
			if len(hosts) == 5 {
				break
			}
		}
		if len(hosts) == 0 {
			return nil
		}
	}
	for _, host := range hosts {
		included := false
		for _, v := range s.effective() {
			if host == strings.TrimPrefix(v, "full:") || strings.HasSuffix(host, "."+v) {
				included = true
				break
			}
		}
		if !included {
			continue
		}
		group.Go(func() {
			ips, e := res.LookupIP(ctx, "ip4", host+".")
			if e == nil {
				for _, ip := range ips {
					if _, e = network(ip.String()); e == nil {
						ok.Add(1)
						break
					}
				}
			}
		})
	}
	group.Wait()
	if ok.Load() == 0 {
		return errors.New("нет публичных IPv4 в ответах DNS выбранного роутера")
	}
	return nil
}
