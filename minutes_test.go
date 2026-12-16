package main

import (
	"net/url"
	"testing"
	"time"
)

func TestMinuteRanges(t *testing.T) {
	s := minuteStore{dir: t.TempDir()}
	l := Ledger{}
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.Local)
	add := func(min int, amount uint64) {
		stamp := day.Add(time.Duration(min) * time.Minute)
		v := processDay{First: stamp, Last: stamp, Samples: 1, Apps: map[string]Bytes{"example.exe": {amount, 0}}, Routes: map[string][2]uint64{"example.exe": {amount, 0}}}
		l.addSample(stamp, v)
		if err := s.add(stamp, v); err != nil {
			t.Fatal(err)
		}
	}
	add(-1, 10)
	add(600, 100)
	snap := s
	add(600, 5)
	if snap.buckets[0].Apps["example.exe"].Down != 100 {
		t.Fatal("modified published snapshot")
	}
	add(719, 20)
	add(720, 50)
	add(900, 70)
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s = minuteStore{dir: s.dir}
	add(900, 10)
	now := day.Add(16 * time.Hour)
	for _, test := range []struct {
		start, from, to string
		want            uint64
	}{
		{"2026-12-16", "10:00", "12:00", 125}, {"2026-12-16", "12:00", "13:00", 50},
		{"2026-12-16", "15:00", "16:00", 80}, {"2026-12-15", "23:59", "10:01", 115},
		{"2026-12-16", "00:00", "24:00", 255}, {"2026-12-16", "11:59", "12:00", 20},
	} {
		q := url.Values{"start": {test.start}, "from": {test.from}, "to": {test.to}}
		r, ok, err := s.report(l.Apps, now, q)
		if err != nil || !ok || len(r["processes"].([]rankedApp)) != 1 || r["processes"].([]rankedApp)[0].Total != test.want {
			t.Fatal(test, r, err)
		}
	}
	for _, bad := range []string{"12:00", "09:59", "12:60", "25:00", "bad"} {
		if _, ok, _ := s.report(l.Apps, now, url.Values{"from": {"12:00"}, "to": {bad}}); ok {
			t.Fatal(bad)
		}
	}
	empty := minuteStore{dir: t.TempDir()}
	r, ok, _ := empty.report(l.Apps, now, url.Values{"from": {"10:00"}, "to": {"11:00"}})
	if !ok || r["samples"].(int) != 0 {
		t.Fatal("used daily totals as hourly data")
	}
}
