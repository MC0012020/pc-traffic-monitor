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
	hwnd, list, info, font, hours        uintptr
	dates, clocks                        [2]uintptr
	buttons                              [5]uintptr
	mode                                 int
	query                                url.Values
	next                                 time.Time
	scale                                int
	bold, number, small, summary, images uintptr
	totals                               rankedApp
	rows                                 []rankedApp
}

var rankings rankView
var rankClass uintptr
var rankPresets = []string{"今日", "昨日", "近 7 天", "近 30 天", "近 90 天"}

func rankProc(h uintptr, m uint32, w, l uintptr) uintptr {
	v := &rankings
	switch m {
	case 0x138, 0x133: // static labels and text fields
		setTextColor.Call(w, muted)
		gdi.NewProc("SetBkColor").Call(w, 0xffffff)
		return whiteBrush
	case 0x2b:
		if l != 0 && v.drawControl((*drawItem)(unsafe.Pointer(l))) {
			return 1
		}
	case 0x4e:
		if l != 0 {
			d := (*lvCustomDraw)(unsafe.Pointer(l))
			if d.Base.Header.Hwnd == v.list && d.Base.Header.Code == -12 {
				if d.Base.Stage == 1 {
					return 0x20
				}
				if d.Base.Stage == 0x10001 && v.drawRow(d) {
					return 4
				}
			}
		}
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
		for _, f := range []uintptr{v.font, v.bold, v.number, v.small} {
			if f != 0 {
				gdi.NewProc("DeleteObject").Call(f)
			}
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
		wc := wndClass{Proc: syscall.NewCallback(rankProc), Instance: instance, ClassName: cn, Cursor: cursor, Background: whiteBrush, Icon: trayIcon}
		wc.Size = uint32(unsafe.Sizeof(wc))
		rankClass, _, _ = user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
		if rankClass == 0 {
			msg("统计窗口初始化失败")
			return
		}
	}
	work := workArea(mainWindow)
	const style = 0x00C80000
	scale := min(mainScale, int(work.R-work.L)*100/990, int(work.B-work.T)*100/720)
	px := func(x int) int { return floatScaled(x, scale) }
	r := rect32{0, 0, int32(px(960)), int32(px(644))}
	user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	width, height := r.R-r.L, r.B-r.T
	v := &rankings
	v.hwnd, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(cn)), ptr("程序流量统计"), style,
		uintptr((work.L+work.R-width)/2), uintptr((work.T+work.B-height)/2), uintptr(width), uintptr(height), mainWindow, 0, instance, 0)
	runtime.KeepAlive(cn)
	if v.hwnd == 0 {
		msg("统计窗口创建失败")
		return
	}
	v.scale = scale
	v.font = makeFont(px(14), 400)
	v.small = makeFont(px(13), 400)
	v.bold = makeFont(px(14), 600)
	v.number = makeFont(px(26), 700)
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
		v.buttons[i] = child("BUTTON", title, wsTabstop|11, 401+i, 16+i*86, 12, 80, 30)
	}
	v.info = child("STATIC", "", 0x4282, 0, 450, 12, 494, 30)
	send.Call(v.info, wmSetFont, v.small, 1)
	v.summary = child("STATIC", "", 13, 431, 16, 52, 928, 94)
	child("STATIC", "时间范围", 0x200, 0, 16, 157, 70, 28)
	for i := 0; i < 2; i++ {
		x := 90 + 260*i
		v.dates[i] = child("SysDateTimePick32", "", wsTabstop, 410+i, x, 157, 142, 28)
		send.Call(v.dates[i], 0x1032, 0, ptr("yyyy-MM-dd"))
		v.clocks[i] = child("EDIT", []string{"00:00", "24:00"}[i], wsTabstop|wsBorder|1, 420+i, x+148, 157, 70, 28)
		send.Call(v.clocks[i], 0xc5, 5, 0)
	}
	child("STATIC", "至", 0x201, 0, 308, 157, 42, 28)
	child("BUTTON", "查询区间", wsTabstop|11, 408, 582, 156, 102, 30)
	child("STATIC", "按起始日选小时", 0x202, 0, 697, 157, 125, 28)
	v.hours = child("COMBOBOX", "", wsTabstop|wsVscroll|3, 407, 834, 157, 110, 270)
	for i := 0; i < 24; i++ {
		send.Call(v.hours, 0x143, 0, ptr(fmt.Sprintf("%02d 点", i)))
	}
	child("STATIC", "", 13, 432, 16, 200, 928, 34)
	v.list = child("SysListView32", "", wsTabstop|1|4|8|0x4000, 430, 16, 234, 928, 368)
	send.Call(v.list, 0x1036, 0, 0x20|0x10000)
	v.images, _, _ = comctl.NewProc("ImageList_Create").Call(1, uintptr(px(44)), 0x20, 1, 1)
	if v.images != 0 {
		send.Call(v.list, 0x1003, 1, v.images)
	}
	for i, title := range rankTitles {
		p, _ := syscall.UTF16PtrFromString(title)
		col := lvColumn{Mask: 7, Text: p, Width: int32(px(rankWidths[i]))}
		send.Call(v.list, 0x1061, uintptr(i), uintptr(unsafe.Pointer(&col)))
		runtime.KeepAlive(p)
	}
	note := child("STATIC", "前 20 名    ·    占比按各程序总流量计算    ·    未拆分为旧版记录    ·    仅统计采样时段，区间不含结束时刻", 0x200, 0, 16, 605, 928, 34)
	send.Call(note, wmSetFont, v.small, 1)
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
	for _, h := range v.buttons {
		invalidate.Call(h, 0, 0)
	}
	r, valid, err := u.Minutes.report(u.History, u.SampledAt, q)
	var rows []rankedApp
	v.totals = rankedApp{}
	line := "请检查起止日期和时间（最近 90 天，时间格式 HH:MM）"
	if err != nil {
		line = "无法读取分钟记录"
	} else if valid {
		rows = r["processes"].([]rankedApp)
		v.totals = rankedApp{ProxyBytes: r["proxy_bytes"].(uint64), DirectBytes: r["direct_bytes"].(uint64), Unsplit: r["unsplit_bytes"].(uint64)}
		v.totals.Total = v.totals.ProxyBytes + v.totals.DirectBytes + v.totals.Unsplit
		line = fmt.Sprintf("%s %s  —  %s %s", r["start"], q.Get("from"), r["end"], q.Get("to"))
		if r["start"] == r["end"] {
			line = r["start"].(string)
			if q.Has("from") {
				line += "   " + q.Get("from") + " – " + q.Get("to")
			}
		}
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
	v.rows = rows
	invalidate.Call(v.summary, 0, 0)
	send.Call(v.list, 11, 0, 0)
	count, _, _ := send.Call(v.list, 0x1004, 0, 0)
	for i := int(count) - 1; i >= len(rows); i-- {
		send.Call(v.list, 0x1008, uintptr(i), 0)
	}
	for i, b := range rows {
		for j, s := range rankCells(i, b) {
			setListCell(v.list, i, j, s, j == 0 && i >= int(count))
		}
	}
	send.Call(v.list, 11, 1, 0)
	invalidate.Call(v.list, 0, 1)
}
