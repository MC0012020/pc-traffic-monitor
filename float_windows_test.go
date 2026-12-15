package main

import (
 "runtime"
 "syscall"
 "testing"
 "unsafe"
)

// Check native Win32 styles and stable dimensions in a controlled window,
// independently of any installed game or GPU.
func TestFloatNativeTopAndStableGeometry(t *testing.T) {
 runtime.LockOSThread()
 defer runtime.UnlockOSThread()
 cls,_:=syscall.UTF16PtrFromString("STATIC")
 makeWindow:=func(ex uintptr)uintptr{
  h,_,_:=createWindow.Call(ex,uintptr(unsafe.Pointer(cls)),0,0x80000000,20,20,260,48,0,0,0,0)
  runtime.KeepAlive(cls)
  if h==0{t.Fatal("CreateWindowExW failed")}
  return h
 }
 mainWindow=makeWindow(windowTopStyle(0,defaultWindowTop))
 defer func(){user.NewProc("DestroyWindow").Call(mainWindow);mainWindow=0}()
 floatWindow=makeWindow(windowTopStyle(0x08000080,defaultWindowTop))
 defer func(){user.NewProc("DestroyWindow").Call(floatWindow);floatWindow=0;floatPlaced=false;top=defaultWindowTop;floatScale=100;floatWidth=0;floatFont=0;floatDayFont=0}()
 floatFont=makeFontQuality(17,600,4)
 floatDayFont=makeFontQuality(12,700,4)
 defer func(){gdi.NewProc("DeleteObject").Call(floatFont);gdi.NewProc("DeleteObject").Call(floatDayFont)}()
 if floatFont==0||floatDayFont==0{t.Fatal("CreateFontW failed")}
 floatAnchor=point{20,20}
 syncFloatScale(floatMonitor())
 measureFloat()
 style:=func(h uintptr)uintptr{v,_,_:=user.NewProc("GetWindowLongPtrW").Call(h,^uintptr(19));return v}
 if style(mainWindow)&8==0||style(floatWindow)&8==0||style(floatWindow)&0x08000000==0{t.Fatal("unexpected default styles")}
 for _,on:=range []bool{false,true}{
  if !applyWindowTop(mainWindow,on)||!applyWindowTop(floatWindow,on){t.Fatal("topmost transition failed")}
  top=on
  if (style(mainWindow)&8!=0)!=on||(style(floatWindow)&8!=0)!=on{t.Fatal("shared topmost styles mismatch")}
 }
 floatPlace()
 before:=floatWidth
 var bounds rect32
 if ok,_,_:=user.NewProc("GetWindowRect").Call(floatWindow,uintptr(unsafe.Pointer(&bounds)));ok==0{t.Fatal("GetWindowRect failed")}
 oldCache:=cachedText
 defer func(){cachedText=oldCache}()
 cachedText=map[uintptr]string{0:"1023.99 MB/s"}
 refreshFloat()
 cachedText[0]="1 B/s"
 refreshFloat()
 var after rect32
 user.NewProc("GetWindowRect").Call(floatWindow,uintptr(unsafe.Pointer(&after)))
 if before!=floatWidth||bounds!=after||style(floatWindow)&8==0{t.Fatal("refresh changed bounds or layer",bounds,after)}
}

// Check the native menu flag without writing to the developer's registry.
func TestStartupMenuCheck(t *testing.T) {
	if startupMenuFlags(true)!=0x0008 || startupMenuFlags(false)!=0 {
		t.Fatal("startup menu check state")
	}
}

func TestSettingsMenuDismissClick(t *testing.T) {
	r := rect32{L: -50, T: 20, R: -10, B: 49}
	for _, c := range []struct{
		code int32
		msg uint32
		x, y int32
		want bool
	}{
		{2, 0x0201, -30, 30, true},
		{2, 0x0203, -50, 20, true},
		{2, 0x0202, -30, 30, false},
		{2, 0x0201, -10, 30, false},
		{2, 0x0201, -30, 49, false},
		{2, 0x0201, -51, 30, false},
		{0, 0x0201, -30, 30, false},
		{2, 0x0100, -30, 30, false},
	} {
		m := message{Message: c.msg, Pt: point{c.x, c.y}}
		if got := settingsMenuDismissClick(c.code, &m, r); got != c.want {
			t.Fatalf("dismiss case %+v: got %v", c, got)
		}
	}
	if settingsMenuDismissClick(2, nil, r) { t.Fatal("nil message accepted") }
}

func TestDiscardMenuDismissPress(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cls, _ := syscall.UTF16PtrFromString("BUTTON")
	button, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(cls)), 0, 0x80000000, 0, 0, 40, 30, 0, 0, 0, 0)
	runtime.KeepAlive(cls)
	if button == 0 { t.Fatal("test button creation failed") }
	defer user.NewProc("DestroyWindow").Call(button)
	post := user.NewProc("PostMessageW")
	peek := user.NewProc("PeekMessageW")
	post.Call(button, 0x0201, 0, 0)
	post.Call(button, 0x0202, 0, 0)
	discardMenuDismissPress(button)
	var m message
	if ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), button, 0x0201, 0x0201, 1); ok != 0 {
		t.Fatal("dismissing press replay was not removed")
	}
	if ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), button, 0x0202, 0x0202, 1); ok == 0 {
		t.Fatal("release should remain queued")
	}
}
