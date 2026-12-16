package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProcessDays(t *testing.T) {
	now := time.Now()
	prev := now.AddDate(0, 0, -1)
	l := Ledger{}
	proxy := map[string]FlowDatum{"one": {Name: "C:\\Private\\B.exe", Bytes: Bytes{9, 1}}}
	direct := map[string]FlowDatum{"two": {Name: "b.exe", Bytes: Bytes{2, 2}}, "three": {Name: "a.exe", Bytes: Bytes{12, 0}}}
	l.recordApps(prev, Counts{{9, 1}}, proxy, nil)
	path := filepath.Join(t.TempDir(), "daily.json")
	if err := saveLedger(path, l); err != nil {
		t.Fatal(err)
	}
	l = loadLedger(path)
	l.recordApps(now, Counts{{}, {14, 2}, {2, 1}}, nil, direct)
	snap := l.Apps.snapshot()
	l.recordApps(now, Counts{{9, 1}}, proxy, nil)
	r, ok := snap.report(now, url.Values{})
	if !ok || r["processes"].([]rankedApp)[0].Name != "a.exe" || r["unattributed_bytes"] != uint64(3) {
		t.Fatal(r)
	}
	a := &monitorHTTP{}
	a.latest.Store(&monitorSample{At: now, History: snap})
	path = "/api/processes/history?start=" + prev.Format(dayLayout) + "&end=" + now.Format(dayLayout)
	req := httptest.NewRequest("GET", "http://"+monitorHTTPAddress+path, nil)
	req.Header.Set("X-PcTrafficMonitor-Client", "local")
	w := httptest.NewRecorder()
	a.handler(monitorHTTPAddress).ServeHTTP(w, req)
	var reply struct {
		Processes []rankedApp
		Samples   int
	}
	if w.Code != 200 || strings.Contains(w.Body.String(), "Private") || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Samples != 2 || len(reply.Processes) != 2 || reply.Processes[0] != (rankedApp{"b.exe", 11, 3, 14, 10, 4, 0}) {
		t.Fatal(w.Body.String())
	}
	for _, s := range []string{"bad", now.AddDate(0, 0, 1).Format(dayLayout), now.AddDate(0, 0, -90).Format(dayLayout)} {
		if _, valid := snap.report(now, url.Values{"start": {s}}); valid {
			t.Fatal(s)
		}
	}
	l.recordApps(now.AddDate(0, 0, 90), Counts{}, nil, nil)
	if len(l.Apps) != 1 {
		t.Fatal(l.Apps)
	}
}
func TestHistoryMissingAndUnknown(t *testing.T) {
	now := time.Now()
	l := Ledger{}
	l.recordApps(now, Counts{{5, 0}, {3, 0}}, map[string]FlowDatum{"a": {Name: "未知程序", Bytes: Bytes{5, 0}}}, nil)
	r, _ := l.Apps.report(now, nil)
	if r["unattributed_bytes"] != uint64(8) || len(r["processes"].([]rankedApp)) != 0 {
		t.Fatal(r)
	}
	yesterday := now.AddDate(0, 0, -1).Format(dayLayout)
	r, ok := l.Apps.report(now, url.Values{"end": {yesterday}})
	if !ok || r["samples"] != 0 || len(r["sampled_dates"].([]string)) != 0 {
		t.Fatal(r)
	}
}
func TestAllAppsBeforeTop20(t *testing.T) {
	l := Ledger{}
	now := time.Now()
	rows := map[string]FlowDatum{}
	for i := 1; i <= 25; i++ {
		name := fmt.Sprintf("%d.exe", i)
		rows[name] = FlowDatum{Name: name, Bytes: Bytes{uint64(i), 0}}
	}
	l.recordApps(now, Counts{{325, 0}}, rows, nil)
	l.recordApps(now, Counts{{100, 0}}, map[string]FlowDatum{"x": {Name: "1.exe", Bytes: Bytes{100, 0}}}, nil)
	r, _ := l.Apps.report(now, nil)
	top := r["processes"].([]rankedApp)
	if len(top) != 20 || top[0].Total != 101 {
		t.Fatal(top)
	}
}

func TestMinuteRouteSplitAndLegacy(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 32, 0, 0, time.Local)
	s := minuteStore{dir: t.TempDir()}
	old := processDay{First: now, Last: now, Samples: 1, Apps: map[string]Bytes{"app.exe": {40, 0}}}
	if err := s.add(now, old); err != nil {
		t.Fatal(err)
	}
	input := func(n uint64) map[string]FlowDatum {
		return map[string]FlowDatum{"x": {Name: "App.exe", Bytes: Bytes{n, 1}}}
	}
	stamp := now.Add(time.Second)
	sample := appSample(stamp, Counts{{9, 1}, {49, 1}}, input(9), input(49))
	if err := s.add(stamp, sample); err != nil {
		t.Fatal(err)
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	saved := minuteStore{dir: s.dir}
	report, ok, err := saved.report(nil, stamp, url.Values{"from": {"10:00"}, "to": {"11:00"}})
	if !ok || err != nil {
		t.Fatal(err)
	}
	got := report["processes"].([]rankedApp)[0]
	if got.ProxyBytes != 10 || got.DirectBytes != 50 || got.Unsplit != 40 || got.Total != 100 || report["unsplit_bytes"] != uint64(40) {
		t.Fatal(report)
	}
}
