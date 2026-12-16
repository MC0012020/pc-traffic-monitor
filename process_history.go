package main

import (
	"maps"
	"net/url"
	"sort"
	"strings"
	"time"
)

const historyDays = 90
const dayLayout = "2006-01-02"

type processDay struct {
	First   time.Time `json:"first_sample"`
	Last    time.Time `json:"last_sample"`
	Samples int
	Apps    map[string]Bytes
	Routes  map[string][2]uint64 `json:"routes,omitempty"`
}
type processHistory map[string]processDay

func classified(b Bytes, pair [2]uint64) bool {
	return b.sum() > 0 && pair[Proxy] <= b.sum() && pair[Direct] == b.sum()-pair[Proxy]
}

// Filter before aggregation so old records cannot contaminate newer samples.
func (d *processDay) filterRoutes() bool {
	changed := false
	for name, b := range d.Apps {
		if !classified(b, d.Routes[name]) {
			delete(d.Apps, name)
			delete(d.Routes, name)
			changed = true
		}
	}
	for name := range d.Routes {
		if _, ok := d.Apps[name]; !ok {
			delete(d.Routes, name)
			changed = true
		}
	}
	return changed
}

func appName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimSpace(name[strings.LastIndex(name, "/")+1:])
	if name == "." || name == "未知程序" {
		return ""
	}
	return strings.ToLower(name)
}

// Copy on write keeps published snapshots immutable even after a clock change.
func (l *Ledger) recordApps(now time.Time, delta Counts, proxy, direct map[string]FlowDatum) {
	l.addSample(now, appSample(now, delta, proxy, direct))
}

func (l *Ledger) addSample(now time.Time, sample processDay) {
	if l.Apps == nil {
		l.Apps = make(processHistory)
	}
	today := now.Format(dayLayout)
	d := l.Apps[today]
	if d.Apps == nil {
		for key := range l.Apps {
			if key < now.AddDate(0, 0, 1-historyDays).Format(dayLayout) {
				delete(l.Apps, key)
			}
		}
		d.First = now
		d.Apps = map[string]Bytes{}
	} else {
		d.Apps = maps.Clone(d.Apps)
		d.Routes = maps.Clone(d.Routes)
	}
	d.merge(sample)
	l.Apps[today] = d
}

func (d *processDay) merge(s processDay) {
	if d.Apps == nil {
		d.Apps = map[string]Bytes{}
	}
	if d.First.IsZero() || s.First.Before(d.First) {
		d.First = s.First
	}
	if s.Last.After(d.Last) {
		d.Last = s.Last
	}
	d.Samples += s.Samples

	if d.Routes == nil {
		d.Routes = make(map[string][2]uint64)
	}
	for name, pair := range s.Routes {
		old := d.Routes[name]
		d.Routes[name] = [2]uint64{old[Proxy] + pair[Proxy], old[Direct] + pair[Direct]}
	}
	for n, b := range s.Apps {
		d.Apps[n] = d.Apps[n].add(b)
	}
}

func appSample(now time.Time, delta Counts, proxy, direct map[string]FlowDatum) processDay {
	d := processDay{First: now, Last: now, Samples: 1, Apps: map[string]Bytes{}}
	d.Routes = make(map[string][2]uint64)

	for kind, rows := range []map[string]FlowDatum{proxy, direct} {
		var observed Bytes
		for _, v := range rows {
			observed = observed.add(v.Bytes)
		}
		for _, v := range rows {
			name := appName(v.Name)
			if name == "" {
				continue
			}
			b := v.Bytes
			// If authoritative counts disagree, don't invent per-app attribution.
			if observed.Down > delta[kind].Down {
				b.Down = 0
			}
			if observed.Up > delta[kind].Up {
				b.Up = 0
			}
			if b.sum() > 0 {
				d.Apps[name] = d.Apps[name].add(b)
				routes := d.Routes[name]
				routes[kind] += b.sum()
				d.Routes[name] = routes

			}
		}

	}
	return d
}

func (h processHistory) snapshot() processHistory {
	return maps.Clone(h)
}

type rankedApp struct {
	Name        string `json:"name"`
	Down        uint64 `json:"download_bytes"`
	Up          uint64 `json:"upload_bytes"`
	Total       uint64 `json:"total_bytes"`
	ProxyBytes  uint64 `json:"proxy_bytes"`
	DirectBytes uint64 `json:"direct_bytes"`
}

func (h processHistory) report(now time.Time, q url.Values) (map[string]any, bool) {
	for k, v := range q {
		if (k != "start" && k != "end") || len(v) != 1 || v[0] == "" {
			return nil, false
		}
	}
	start, end := q.Get("start"), q.Get("end")
	today := now.Format(dayLayout)
	if end == "" {
		end = today
	}
	if start == "" {
		start = end
	}
	if _, err := time.Parse(dayLayout, start); err != nil {
		return nil, false
	}
	if _, err := time.Parse(dayLayout, end); err != nil {
		return nil, false
	}
	if start > end || end > today || start < now.AddDate(0, 0, 1-historyDays).Format(dayLayout) {
		return nil, false
	}
	var totals processDay
	dates := []string{}
	for date, d := range h {
		if date < start || date > end {
			continue
		}
		dates = append(dates, date)
		totals.merge(d)
	}
	sort.Strings(dates)
	rows := make([]rankedApp, 0, len(totals.Apps))
	var all rankedApp
	for name, b := range totals.Apps {
		pair := totals.Routes[name]
		p, d := pair[Proxy], pair[Direct]
		if !classified(b, pair) {
			continue
		}
		row := rankedApp{Name: name, Down: b.Down, Up: b.Up, Total: b.sum(), ProxyBytes: p, DirectBytes: d}
		rows = append(rows, row)
		all.Total += row.Total
		all.ProxyBytes += p
		all.DirectBytes += d

	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Total == rows[j].Total {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].Total > rows[j].Total
	})
	if len(rows) > 20 {
		rows = rows[:20]
	}
	out := map[string]any{"start": start, "end": end, "sampled_dates": dates, "samples": totals.Samples, "processes": rows,
		"proxy_bytes": all.ProxyBytes, "direct_bytes": all.DirectBytes}
	if totals.Samples > 0 {
		out["first_sample"] = totals.First
		out["last_sample"] = totals.Last
	}
	return out, true
}
