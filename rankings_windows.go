package main

import (
	"fmt"
	"net/url"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type rankView struct {
	hwnd, list, info, font, hours uintptr
	dates, clocks                 [2]uintptr
	buttons                       [5]uintptr
	mode                          int
	query                         url.Values
	next                          time.Time
}

var rankings rankView
var rankClass uintptr
var rankPresets = []string{"今日", "昨日", "近 7 天", "近 30 天", "近 90 天"}

func rankProc(h uintptr, m uint32, w, l uintptr) uintptr {
	v := &rankings
	switch m {
	case wmCommand:
		id := int(w & 65535)
		switch {
		case id >= 401 && id <= 405:
			v.mode = id - 401
			v.next = time.Time{}
			v.refresh(last)
		case id == 407 && w>>16 == 1:
			hour, _, _ := send.Call(v.hours, 0x147, 0, 0)
			if hour < 24 {
				for i, b := range v.clocks {
					setText.Call(b, ptr(fmt.Sprintf("%02d:00", int(hour)+i)))
				}
				v.rangeQuery(true)
			}
		case id == 408:
			v.rangeQuery(false)
		}
		return 0
	case wmDestroy:
		delete(cachedText, v.info)
		if v.font != 0 {
			gdi.NewProc("DeleteObject").Call(v.font)
		}
		rankings = rankView{}
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

func showRankings() {
	if rankings.hwnd != 0 {
		user.NewProc("SetForegroundWindow").Call(rankings.hwnd)
		return
	}
	cn, _ := syscall.UTF16PtrFromString("PcTrafficProgramRankings")
	if rankClass == 0 {
		cc := commonControls{8, 0x101}
		comctl.NewProc("InitCommonControlsEx").Call(uintptr(unsafe.Pointer(&cc)))
		cursor, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
		wc := wndClass{Proc: syscall.NewCallback(rankProc), Instance: instance, ClassName: cn, Cursor: cursor, Background: 16, Icon: trayIcon}
		wc.Size = uint32(unsafe.Sizeof(wc))
		rankClass, _, _ = user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
		if rankClass == 0 {
			msg("统计窗口初始化失败")
			return
		}
	}
	work := workArea(mainWindow)
	const style = 0x00C80000
	scale := min(mainScale, int(work.R-work.L)*100/740, int(work.B-work.T)*100/590)
	px := func(x int) int { return floatScaled(x, scale) }
	r := rect32{0, 0, int32(px(710)), int32(px(514))}
	user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	width, height := r.R-r.L, r.B-r.T
	v := &rankings
	v.hwnd, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(cn)), ptr("程序流量统计    ·    按上传与下载合计排名"), style,
		uintptr((work.L+work.R-width)/2), uintptr((work.T+work.B-height)/2), uintptr(width), uintptr(height), mainWindow, 0, instance, 0)
	runtime.KeepAlive(cn)
	if v.hwnd == 0 {
		msg("统计窗口创建失败")
		return
	}
	v.font = makeFont(px(15), 400)
	child := func(class, title string, style, id, x, y, w, h int) uintptr {
		c, _ := syscall.UTF16PtrFromString(class)
		t, _ := syscall.UTF16PtrFromString(title)
		handle, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)), uintptr(style|wsChild|wsVisible),
			uintptr(px(x)), uintptr(px(y)), uintptr(px(w)), uintptr(px(h)), v.hwnd, uintptr(id), instance, 0)
		runtime.KeepAlive(c)
		runtime.KeepAlive(t)
		send.Call(handle, wmSetFont, v.font, 1)
		return handle
	}
	for i, title := range rankPresets {
		v.buttons[i] = child("BUTTON", title, wsTabstop|0x1002, 401+i, 16+i*93, 14, 86, 32)
	}
	child("STATIC", "按起始日选小时", 0, 0, 489, 21, 116, 24)
	v.hours = child("COMBOBOX", "", wsTabstop|wsVscroll|3, 407, 607, 14, 87, 270)
	for i := 0; i < 24; i++ {
		send.Call(v.hours, 0x143, 0, ptr(fmt.Sprintf("%02d 点", i)))
	}
	for i := 0; i < 2; i++ {
		x := 16 + 280*i
		v.dates[i] = child("SysDateTimePick32", "", wsTabstop, 410+i, x, 58, 150, 28)
		send.Call(v.dates[i], 0x1032, 0, ptr("yyyy-MM-dd"))
		v.clocks[i] = child("EDIT", []string{"00:00", "24:00"}[i], wsTabstop|wsBorder|1, 420+i, x+156, 58, 83, 28)
		send.Call(v.clocks[i], 0xc5, 5, 0)
	}
	child("STATIC", "至", 0, 0, 268, 62, 24, 24)
	child("BUTTON", "查询区间", wsTabstop, 408, 550, 56, 144, 32)
	v.info = child("STATIC", "", 0x80, 0, 16, 100, 680, 24)
	v.list = child("SysListView32", "", wsTabstop|wsBorder|1|4|8, 430, 16, 129, 678, 342)
	send.Call(v.list, 0x1036, 0, 0x20|0x10000)
	for i, title := range []string{"排名", "程序名称", "下载", "上传", "合计 ↓"} {
		p, _ := syscall.UTF16PtrFromString(title)
		col := lvColumn{Mask: 7, Text: p, Width: int32(px([]int{57, 220, 121, 121, 126}[i]))}
		if i >= 2 {
			col.Fmt = 1
		}
		send.Call(v.list, 0x1061, uintptr(i), uintptr(unsafe.Pointer(&col)))
		runtime.KeepAlive(p)
	}
	child("STATIC", "前 20 名   ·   仅统计采样时段   ·   区间不含结束时刻，24:00 表示当天结束", 0, 0, 16, 482, 680, 24)
	v.refresh(last)
	showWindow.Call(v.hwnd, 5)
}

func (v *rankView) rangeQuery(hour bool) {
	if hour {
		var t syscall.Systemtime
		send.Call(v.dates[0], 0x1001, 0, uintptr(unsafe.Pointer(&t)))
		send.Call(v.dates[1], 0x1002, 0, uintptr(unsafe.Pointer(&t)))
	} else {
		send.Call(v.hours, 0x14e, ^uintptr(0), 0)
	}
	v.query = url.Values{}
	for i, b := range v.dates {
		var t syscall.Systemtime
		send.Call(b, 0x1001, 0, uintptr(unsafe.Pointer(&t)))
		v.query.Set([]string{"start", "end"}[i], fmt.Sprintf("%04d-%02d-%02d", t.Year, t.Month, t.Day))
		v.query.Set([]string{"from", "to"}[i], read(v.clocks[i]))
	}
	v.mode = -1
	v.next = time.Time{}
	v.refresh(last)
}

func (v *rankView) refresh(u Update) {
	if u.SampledAt.Before(v.next) {
		return
	}
	if u.SampledAt.IsZero() {
		text(v.info, "正在等待首次采样…")
		return
	}
	q := v.query
	if v.mode >= 0 {
		send.Call(v.hours, 0x14e, ^uintptr(0), 0)
		start, end := u.SampledAt.AddDate(0, 0, []int{0, -1, -6, -29, -89}[v.mode]), u.SampledAt
		if v.mode == 1 {
			end = start
		}
		q = url.Values{"start": {start.Format(dayLayout)}, "end": {end.Format(dayLayout)}}
		if v.next.IsZero() || v.next.Format(dayLayout) != u.SampledAt.Format(dayLayout) {
			for i, d := range []time.Time{start, end} {
				t := syscall.Systemtime{Year: uint16(d.Year()), Month: uint16(d.Month()), Day: uint16(d.Day())}
				send.Call(v.dates[i], 0x1002, 0, uintptr(unsafe.Pointer(&t)))
				setText.Call(v.clocks[i], ptr([]string{"00:00", "24:00"}[i]))
			}
		}
		v.next = u.SampledAt
	} else {
		v.next = u.SampledAt.Add(5 * time.Second)
		if q.Get("end")+" "+q.Get("to") <= u.SampledAt.Format("2006-01-02 15:04") {
			v.next = u.SampledAt.AddDate(0, 0, 1)
		}
	}
	for i, h := range v.buttons {
		var on uintptr
		if i == v.mode {
			on = 1
		}
		send.Call(h, 0xf1, on, 0)
	}
	r, valid, err := u.Minutes.report(u.History, u.SampledAt, q)
	var rows []rankedApp
	line := "请检查起止日期和时间（最近 90 天，时间格式 HH:MM）"
	if err != nil {
		line = "无法读取分钟记录"
	} else if valid {
		rows = r["processes"].([]rankedApp)
		line = fmt.Sprintf("%s %s  —  %s %s", r["start"], q.Get("from"), r["end"], q.Get("to"))
		if r["samples"].(int) == 0 {
			line += "    ·    暂无采样，无法还原升级前的明细"
		} else {
			line += fmt.Sprintf("    ·    有采样 %d 天    ·    未归属 %s", len(r["sampled_dates"].([]string)), human(float64(r["unattributed_bytes"].(uint64))))
			if len(rows) == 0 {
				line += "    ·    无程序流量"
			}
		}
	}
	text(v.info, line)
	send.Call(v.list, 11, 0, 0)
	count, _, _ := send.Call(v.list, 0x1004, 0, 0)
	for i := int(count) - 1; i >= len(rows); i-- {
		send.Call(v.list, 0x1008, uintptr(i), 0)
	}
	for i, b := range rows {
		for j, s := range []string{fmt.Sprint(i + 1), b.Name, human(float64(b.Down)), human(float64(b.Up)), human(float64(b.Total))} {
			setListCell(v.list, i, j, s, j == 0 && i >= int(count))
		}
	}
	send.Call(v.list, 11, 1, 0)
	invalidate.Call(v.list, 0, 1)
}
