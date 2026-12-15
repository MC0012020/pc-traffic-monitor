package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMonitorHTTP(t *testing.T) {
	a := &monitorHTTP{}
	h := a.handler(monitorHTTPAddress)
	request := func(method, path, host, client, origin string, code int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+path, nil)
		r.Header.Set("X-PcTrafficMonitor-Client", client)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, code, w.Body.String())
		}
		var v map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("unexpected CORS")
		}
		return v
	}
	request("GET", "/api/traffic", monitorHTTPAddress, "local", "", 503)
	a.latest.Store(&monitorSample{At: time.Now(), Traffic: map[string]monitorTraffic{"proxy": monitorTrafficValue(400, 100, 600, 200, 2, true), "direct": monitorTrafficValue(0, 0, 1, 2, 1, false)}, Processes: []monitorProcess{{"app.exe", monitorRate{200, 50}}}, Status: monitorStatus{ProxyConnected: true}})
	v := request("GET", "/api/traffic", monitorHTTPAddress, "local", "", 200)
	proxy := v["traffic"].(map[string]any)["proxy"].(map[string]any)
	if proxy["rate"].(map[string]any)["download_bps"] != float64(200) || proxy["today_download_bytes"] != float64(600) {
		t.Fatal(v)
	}
	if v["traffic"].(map[string]any)["direct"].(map[string]any)["rate"] != nil {
		t.Fatal("unavailable rate must be null")
	}
	v = request("GET", "/api/processes", monitorHTTPAddress, "local", "", 200)
	if v["processes"].([]any)[0].(map[string]any)["download_bps"] != float64(200) {
		t.Fatal(v)
	}
	v = request("GET", "/api/status", monitorHTTPAddress, "local", "", 200)
	if v["status"].(map[string]any)["proxy_connected"] != true {
		t.Fatal(v)
	}
	request("POST", "/api/status", monitorHTTPAddress, "local", "", 405)
	request("GET", "/api/status", "evil.example", "local", "", 403)
	request("GET", "/api/status", monitorHTTPAddress, "", "", 403)
	request("GET", "/api/status", monitorHTTPAddress, "local", "https://evil.example", 403)
	request("GET", "/bad", monitorHTTPAddress, "local", "", 404)
	a.latest.Store(&monitorSample{At: time.Now().Add(-6 * time.Second)})
	request("GET", "/api/status", monitorHTTPAddress, "local", "", 503)
}

func TestMonitorProcesses(t *testing.T) {
	m := map[string]monitorRate{}
	addMonitorProcess(m, `C:\Users\Alice\app.exe`, 100, 50, 2)
	addMonitorProcess(m, "app.exe", 25, 25, 1)
	for i := 0; i < 30; i++ {
		addMonitorProcess(m, fmt.Sprintf("p%02d", i), 1, 0, 1)
	}
	rows := topMonitorProcesses(m)
	if len(rows) != 20 || rows[0].Name != "app.exe" || rows[0].Down != 75 || rows[0].Up != 50 {
		t.Fatal(rows)
	}
}

func TestMonitorListener(t *testing.T) {
	a, err := startMonitorHTTP()
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	a.latest.Store(&monitorSample{At: time.Now()})
	req, _ := http.NewRequest("GET", "http://"+monitorHTTPAddress+"/api/status", nil)
	req.Header.Set("X-PcTrafficMonitor-Client", "local")
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.StatusCode)
	}
}
