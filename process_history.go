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
	First        time.Time `json:"first_sample"`
	Last         time.Time `json:"last_sample"`
	Samples      int
	Apps         map[string]Bytes
	Unattributed Bytes
}
type processHistory map[string]processDay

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
	d.Unattributed = d.Unattributed.add(s.Unattributed)
	for n, b := range s.Apps {
		d.Apps[n] = d.Apps[n].add(b)
	}
}

func appSample(now time.Time, delta Counts, proxy, direct map[string]FlowDatum) processDay {
	d := processDay{First: now, Last: now, Samples: 1, Apps: map[string]Bytes{}}
	d.Unattributed = d.Unattributed.add(delta[Unknown])
	for kind, rows := range []map[string]FlowDatum{proxy, direct} {
		var observed, credited Bytes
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
				credited = credited.add(b)
			}
		}
		d.Unattributed = d.Unattributed.add(delta[kind].sub(credited))
	}
	return d
}

func (h processHistory) snapshot() processHistory {
	return maps.Clone(h)
}

type rankedApp struct {
	Name  string `json:"name"`
	Down  uint64 `json:"download_bytes"`
	Up    uint64 `json:"upload_bytes"`
	Total uint64 `json:"total_bytes"`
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
	totals := map[string]Bytes{}
	dates := []string{}
	var first, last time.Time
	var unknown Bytes
	samples := 0
	for date, d := range h {
		if date < start || date > end {
			continue
		}
		dates = append(dates, date)
		if first.IsZero() || d.First.Before(first) {
			first = d.First
		}
		if d.Last.After(last) {
			last = d.Last
		}
		unknown = unknown.add(d.Unattributed)
		samples += d.Samples
		for name, b := range d.Apps {
			totals[name] = totals[name].add(b)
		}
	}
	sort.Strings(dates)
	rows := make([]rankedApp, 0, len(totals))
	for name, b := range totals {
		rows = append(rows, rankedApp{name, b.Down, b.Up, b.sum()})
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
	out := map[string]any{"start": start, "end": end, "sampled_dates": dates, "samples": samples, "unattributed_bytes": unknown.sum(), "processes": rows}
	if samples > 0 {
		out["first_sample"] = first
		out["last_sample"] = last
	}
	return out, true
}
