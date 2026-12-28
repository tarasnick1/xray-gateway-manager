package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

type sample struct {
	At     int64
	Router Row
	CPU    []Row
	Local  float64
	Memory uint64
}
type history struct {
	sync.Mutex
	points []sample
}

func (a *App) monitor() {
	var prior uint64
	var last time.Time
	var previous Router
	for {
		a.mu.Lock()
		r := a.st.Router
		a.mu.Unlock()
		s := sample{Local: -1}
		if c, e := r.client(); e == nil {
			c.Timeout = 4 * time.Second
			if e = r.req(c, "GET", "/system/resource?.proplist=cpu-load,free-memory,total-memory,uptime,version,board-name", nil, &s.Router); e == nil {
				_ = r.req(c, "GET", "/system/resource/cpu?.proplist=cpu,load,irq", nil, &s.CPU)
			} else {
				s.Router = nil
			}
			c.CloseIdleConnections()
		}
		now := time.Now()
		s.At = now.Unix()
		b, _ := os.ReadFile("/sys/fs/cgroup/cpu.stat")
		var use uint64
		if _, e := fmt.Sscanf(string(b), "usage_usec %d", &use); e == nil {
			if !last.IsZero() && use >= prior {
				s.Local = float64(use-prior) / 10000 / now.Sub(last).Seconds()
			}
			prior = use
			last = now
		}
		b, _ = os.ReadFile("/sys/fs/cgroup/memory.current")
		fmt.Sscanf(string(b), "%d", &s.Memory)
		a.stats.Lock()
		if previous != r {
			a.stats.points = nil
			previous = r
		}
		a.stats.points = append(a.stats.points, s)
		if len(a.stats.points) > 60 {
			a.stats.points = a.stats.points[1:]
		}
		a.stats.Unlock()
		time.Sleep(5 * time.Second)
	}
}
