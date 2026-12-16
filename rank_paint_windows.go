package main

import (
	"fmt"
	"unsafe"
)

var rankTitles = []string{"排名", "程序名称", "代理 / 占比", "本地 / 占比", "未拆分", "下载", "上传", "合计 ↓"}
var rankWidths = []int{52, 165, 150, 150, 94, 94, 94, 103}

func share(n, total uint64) string {
	if total == 0 {
		return "—"
	}
	if n == 0 {
		return "0%"
	}
	if n == total {
		return "100%"
	}
	p := 100 * float64(n) / float64(total)
	if p < 0.1 {
		return "<0.1%"
	}
	if p > 99.9 {
		return ">99.9%"
	}
	return fmt.Sprintf("%.1f%%", p)
}

func routeValue(n uint64, b rankedApp) string {
	if b.Total == b.Unsplit {
		return "—"
	}
	return human(float64(n)) + "  " + share(n, b.Total)
}

func rankCells(i int, b rankedApp) []string {
	unsplit := "—"
	if b.Unsplit > 0 {
		unsplit = human(float64(b.Unsplit))
	}
	return []string{fmt.Sprint(i + 1), b.Name, routeValue(b.ProxyBytes, b), routeValue(b.DirectBytes, b), unsplit, human(float64(b.Down)), human(float64(b.Up)), human(float64(b.Total))}
}

func (v *rankView) px(n int) int32 { return int32(floatScaled(n, v.scale)) }
func (v *rankView) drawControl(d *drawItem) bool {
	dc, r := d.DC, d.Rect
	switch {
	case (d.ID >= 401 && d.ID <= 405) || d.ID == 408:
		active := int(d.ID) == 401+v.mode || d.ID == 408 && v.mode < 0
		fill(dc, r, whiteBrush)
		bg, c, f := paleBrush, uintptr(dark), v.font
		if active {
			bg, c, f = updateActiveBrush, green, v.bold
		}
		if d.State&1 != 0 {
			bg = lineBrush
		}
		old, _, _ := selectObject.Call(dc, bg)
		pen, _, _ := gdi.NewProc("GetStockObject").Call(8)
		prev, _, _ := selectObject.Call(dc, pen)
		rad := uintptr(v.px(12))
		gdi.NewProc("RoundRect").Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R), uintptr(r.B), rad, rad)
		selectObject.Call(dc, prev)
		selectObject.Call(dc, old)
		drawLabel(dc, read(d.Hwnd), r, f, c, 1)
	case d.ID == 431:
		fill(dc, r, whiteBrush)
		fill(dc, rect32{0, 0, r.R, 1}, lineBrush)
		fill(dc, rect32{0, r.B - 1, r.R, r.B}, lineBrush)
		b := v.totals
		for i, label := range []string{"代理流量", "本地流量", "全部程序合计"} {
			x := v.px(i*310 + 10)
			if i > 0 {
				fill(dc, rect32{x - v.px(18), v.px(16), x - v.px(18) + 1, r.B - v.px(16)}, lineBrush)
			}
			c := []uintptr{orange, green, dark}[i]
			n := []uint64{b.ProxyBytes, b.DirectBytes, b.Total}[i]
			detail := share(n, b.Total)
			if b.Unsplit == b.Total {
				detail = "—"
			}
			if i == 2 {
				detail = "未拆分 " + human(float64(b.Unsplit))
			}
			drawLabel(dc, label, rect32{x, v.px(9), x + v.px(130), v.px(36)}, v.bold, c, 0)
			drawLabel(dc, detail, rect32{x + v.px(130), v.px(9), x + v.px(264), v.px(36)}, v.small, muted, 2)
			amount := human(float64(n))
			if b.Total == 0 || i < 2 && b.Unsplit == b.Total {
				amount = "—"
			}
			drawLabel(dc, amount, rect32{x, v.px(35), x + v.px(267), v.px(76)}, v.number, c, 0)
		}
		v.bar(dc, rect32{0, r.B - v.px(5), r.R, r.B}, b)
	case d.ID == 432:
		fill(dc, r, tableHeadBrush)
		v.cells(dc, r, rankTitles, true)
	default:
		return false
	}
	return true
}

func (v *rankView) bar(dc uintptr, r rect32, b rankedApp) {
	fill(dc, r, grayBrush)
	if b.Total == 0 {
		return
	}
	a := r.L + int32(float64(r.R-r.L)*float64(b.ProxyBytes)/float64(b.Total)+.5)
	z := r.L + int32(float64(r.R-r.L)*float64(b.ProxyBytes+b.DirectBytes)/float64(b.Total)+.5)
	fill(dc, rect32{r.L, r.T, a, r.B}, orangeBrush)
	fill(dc, rect32{a, r.T, z, r.B}, greenBrush)
}

func (v *rankView) cells(dc uintptr, r rect32, values []string, header bool) {
	x := 0
	for i, label := range values {
		box := rect32{v.px(x), r.T, v.px(x + rankWidths[i]), r.B}
		x += rankWidths[i]
		f, c, a := v.font, uintptr(dark), uintptr(2)
		if i == 0 {
			a = 1
			c = muted
		}
		if i == 1 {
			a = 0
		}
		if i >= 4 && i <= 6 {
			c = muted
		}
		if i == 7 {
			f = v.bold
		}
		if header {
			f = v.bold
			c = muted
		}
		if i == 2 && label != "—" {
			c = orange
		}
		if i == 3 && label != "—" {
			c = green
		}
		if label == "—" {
			c = muted
		}
		drawLabel(dc, label, inset(box, v.px(7)), f, c, a)
	}
	fill(dc, rect32{0, r.B - 1, r.R, r.B}, lineBrush)
}

func (v *rankView) drawRow(d *lvCustomDraw) bool {
	i := int(d.Base.Item)
	if i < 0 || i >= len(v.rows) {
		return false
	}
	var r rect32
	if ok, _, _ := send.Call(v.list, 0x100e, uintptr(i), uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	var client rect32
	getClientRect.Call(v.list, uintptr(unsafe.Pointer(&client)))
	r.L = 0
	r.R = client.R
	bg := whiteBrush
	if i%2 != 0 {
		bg = tableAltBrush
	}
	if state, _, _ := send.Call(v.list, 0x102c, uintptr(i), 2); state&2 != 0 {
		bg = tableSelectBrush
	}
	dc := d.Base.DC
	fill(dc, r, bg)
	b := v.rows[i]
	v.cells(dc, r, rankCells(i, b), false)
	v.bar(dc, rect32{v.px(59), r.B - v.px(7), v.px(198), r.B - v.px(4)}, b)
	return true
}
