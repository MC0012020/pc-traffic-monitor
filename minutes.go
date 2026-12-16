package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const hourLayout = "2006-01-02-15"

type minuteStore struct {
	dir, key string
	buckets  map[int]processDay
}

func (s minuteStore) read(key string) (map[int]processDay, error) {
	if key == s.key {
		return s.buckets, nil
	}
	b, err := os.ReadFile(filepath.Join(s.dir, key+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return map[int]processDay{}, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[int]processDay
	if err = json.Unmarshal(b, &m); err != nil || m == nil {
		return nil, errors.New("invalid minute history")
	}
	for i, d := range m {
		if d.filterRoutes() && len(d.Apps) == 0 {
			delete(m, i)
		}
	}
	return m, nil
}

// Rebuild mixed days from valid minutes once, before publishing any snapshots.
func (s minuteStore) rebuildMixedDays(h processHistory) {
	for date, day := range h {
		if _, err := time.Parse(dayLayout, date); err != nil {
			delete(h, date)
			continue
		}
		if !day.filterRoutes() {
			continue
		}
		var clean processDay
		for hour := 0; hour < 24; hour++ {
			buckets, err := s.read(fmt.Sprintf("%s-%02d", date, hour))
			if err != nil {
				continue
			}
			for _, m := range buckets {
				clean.merge(m)
			}
		}
		if clean.Samples > 0 {
			h[date] = clean
		} else if len(day.Apps) == 0 {
			delete(h, date)
		}
	}
}

func (s minuteStore) save() error {
	if s.key == "" {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	p := filepath.Join(s.dir, s.key+".json")
	b, err := json.Marshal(s.buckets)
	if err != nil {
		return err
	}
	if err = os.WriteFile(p+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

func (s *minuteStore) add(t time.Time, sample processDay) error {
	key := t.Format(hourLayout)
	if key != s.key {
		if err := s.save(); err != nil {
			return err
		}
		buckets, err := s.read(key)
		if err != nil {
			return err
		}
		s.key, s.buckets = key, buckets
		files, _ := os.ReadDir(s.dir)
		cutoff := t.AddDate(0, 0, 1-historyDays).Format(dayLayout)
		for _, f := range files {
			if stamp, e := time.Parse(hourLayout+".json", f.Name()); e == nil && stamp.Format(dayLayout) < cutoff {
				_ = os.Remove(filepath.Join(s.dir, f.Name()))
			}
		}
	}
	// The UI and HTTP server can still be reading the previous snapshot.
	s.buckets = maps.Clone(s.buckets)
	d := s.buckets[t.Minute()]
	d.Apps = maps.Clone(d.Apps)
	d.Routes = maps.Clone(d.Routes)
	d.merge(sample)
	s.buckets[t.Minute()] = d
	return nil
}

func clockMinute(v string) (int, error) {
	if v == "24:00" {
		return 1440, nil
	}
	t, e := time.Parse("15:04", v)
	if e != nil || len(v) != 5 {
		return 0, errors.New("invalid clock")
	}
	return t.Hour()*60 + t.Minute(), nil
}

// A custom interval uses minutes on boundary dates and daily totals in between.
func (s minuteStore) report(h processHistory, now time.Time, q url.Values) (map[string]any, bool, error) {
	if !q.Has("from") && !q.Has("to") {
		r, ok := h.report(now, q)
		return r, ok, nil
	}
	if len(q["from"]) != 1 || len(q["to"]) != 1 {
		return nil, false, nil
	}
	begin, e1 := clockMinute(q.Get("from"))
	finish, e2 := clockMinute(q.Get("to"))
	dates := url.Values{}
	for k, v := range q {
		if k != "from" && k != "to" {
			dates[k] = v
		}
	}
	span, ok := processHistory(nil).report(now, dates)
	if !ok || e1 != nil || e2 != nil || begin >= 1440 {
		return nil, false, nil
	}
	first, lastDay := span["start"].(string), span["end"].(string)
	if first == lastDay && finish <= begin {
		return nil, false, nil
	}
	selected := maps.Clone(h)
	if selected == nil {
		selected = processHistory{}
	}
	for _, date := range []string{first, lastDay} {
		lo, hi := 0, 1440
		if date == first {
			lo = begin
		}
		if date == lastDay {
			hi = finish
		}
		if lo != 0 || hi != 1440 {
			delete(selected, date)
			var sum processDay
			for hour := lo / 60; hour*60 < hi; hour++ {
				m, err := s.read(fmt.Sprintf("%s-%02d", date, hour))
				if err != nil {
					return nil, false, err
				}
				for minute, d := range m {
					n := hour*60 + minute
					if n >= lo && n < hi {
						sum.merge(d)
					}
				}
			}
			if sum.Samples > 0 {
				selected[date] = sum
			}
		}
		if first == lastDay {
			break
		}
	}
	r, ok := selected.report(now, dates)
	r["from"], r["to"] = q.Get("from"), q.Get("to")
	return r, ok, nil
}
