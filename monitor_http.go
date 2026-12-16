package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

const monitorHTTPAddress = "127.0.0.1:18765"

type monitorRate struct {
	Down float64 `json:"download_bps"`
	Up   float64 `json:"upload_bps"`
}

type monitorTraffic struct {
	Rate    *monitorRate `json:"rate"`
	DayDown uint64       `json:"today_download_bytes"`
	DayUp   uint64       `json:"today_upload_bytes"`
}

type monitorProcess struct {
	Name string `json:"name"`
	monitorRate
}

type monitorStatus struct {
	LocalReady     bool   `json:"local_ready"`
	ProxyConnected bool   `json:"proxy_connected"`
	ProxyRunning   bool   `json:"proxy_running"`
	LostEvents     uint64 `json:"lost_events"`
	Overflow       bool   `json:"overflow"`
}

type monitorSample struct {
	Minutes   minuteStore `json:"-"`
	History   processHistory            `json:"-"`
	At        time.Time                 `json:"sampled_at"`
	Traffic   map[string]monitorTraffic `json:"traffic"`
	Processes []monitorProcess          `json:"processes"`
	Status    monitorStatus             `json:"status"`
}

func monitorTrafficValue(down, up, dayDown, dayUp uint64, seconds float64, ready bool) monitorTraffic {
	v := monitorTraffic{DayDown: dayDown, DayUp: dayUp}
	if ready && seconds > 0 {
		v.Rate = &monitorRate{float64(down) / seconds, float64(up) / seconds}
	}
	return v
}

func addMonitorProcess(m map[string]monitorRate, name string, down, up uint64, seconds float64) {
	if seconds <= 0 {
		return
	}
	// Expose only the executable basename, never a path or destination.
	name = strings.ReplaceAll(name, "\\", "/")
	name = name[strings.LastIndex(name, "/")+1:]
	if name == "" {
		name = "未知程序"
	}
	v := m[name]
	v.Down += float64(down) / seconds
	v.Up += float64(up) / seconds
	m[name] = v
}

func topMonitorProcesses(m map[string]monitorRate) []monitorProcess {
	out := make([]monitorProcess, 0, len(m))
	for name, v := range m {
		if v.Down+v.Up > 0 {
			out = append(out, monitorProcess{name, v})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Down+out[i].Up, out[j].Down+out[j].Up
		if a == b {
			return out[i].Name < out[j].Name
		}
		return a > b
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

type monitorHTTP struct {
	latest atomic.Pointer[monitorSample]
	server *http.Server
}

func startMonitorHTTP() (*monitorHTTP, error) {
	listener, err := net.Listen("tcp4", monitorHTTPAddress)
	if err != nil {
		return nil, err
	}
	a := &monitorHTTP{}
	a.server = &http.Server{Handler: a.handler(monitorHTTPAddress), ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192}
	go func() { _ = a.server.Serve(listener) }()
	return a, nil
}

func (a *monitorHTTP) close() { _ = a.server.Close() }

func (a *monitorHTTP) handler(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		write := func(code int, value any) { w.WriteHeader(code); _ = json.NewEncoder(w).Encode(value) }
		fail := func(code int, message string) { write(code, map[string]any{"ok": false, "error": message}) }
		// No CORS, reject browser origins and DNS-rebinding hostnames.
		// The explicit header prevents ordinary cross-site browser GET requests.
		if r.Host != host || r.Header.Get("Origin") != "" || r.Header.Get("X-PcTrafficMonitor-Client") != "local" {
			fail(http.StatusForbidden, "local client required")
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			fail(http.StatusMethodNotAllowed, "GET only")
			return
		}
		if r.URL.Path != "/api/traffic" && r.URL.Path != "/api/processes" && r.URL.Path != "/api/status" && r.URL.Path != "/api/processes/history" {
			fail(http.StatusNotFound, "unknown endpoint")
			return
		}
		s := a.latest.Load()
		if s == nil {
			fail(http.StatusServiceUnavailable, "waiting for first sample")
			return
		}
		if time.Since(s.At) > 5*time.Second {
			fail(http.StatusServiceUnavailable, "sample is stale")
			return
		}
		out := map[string]any{"ok": true, "sampled_at": s.At, "date": s.At.Format("2006-01-02"), "status": s.Status}
		switch r.URL.Path {
		case "/api/processes/history":
			query, err := url.ParseQuery(r.URL.RawQuery)
			report, valid, readErr := s.Minutes.report(s.History, s.At, query)
			if readErr != nil {
				fail(http.StatusInternalServerError, "minute history unavailable")
				return
			}
			if err != nil || !valid {
				fail(http.StatusBadRequest, "expected start/end YYYY-MM-DD within last 90 days and optional from/to HH:MM")
				return
			}
			for key, value := range report {
				out[key] = value
			}
		case "/api/traffic":
			out["traffic"] = s.Traffic
		case "/api/processes":
			out["processes"] = s.Processes
		}
		write(http.StatusOK, out)
	})
}
