//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pSendMessageW        = user32.NewProc("SendMessageW")
	pInvalidateRect      = user32.NewProc("InvalidateRect")
	pBeginPaint          = user32.NewProc("BeginPaint")
	pEndPaint            = user32.NewProc("EndPaint")
	pFillRect            = user32.NewProc("FillRect")
	pDrawTextW           = user32.NewProc("DrawTextW")
	pLoadCursorW         = user32.NewProc("LoadCursorW")
	pLoadImageW          = user32.NewProc("LoadImageW")
	pDrawIconEx          = user32.NewProc("DrawIconEx")
	pMessageBoxW         = user32.NewProc("MessageBoxW")
	pGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	pShowWindow          = user32.NewProc("ShowWindow")
	pUpdateWindow        = user32.NewProc("UpdateWindow")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pGetClientRect       = user32.NewProc("GetClientRect")
	pSetProcessDPIAware  = user32.NewProc("SetProcessDPIAware")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")
	pAdjustWindowRect    = user32.NewProc("AdjustWindowRect")
	pSetTextColor        = gdi32.NewProc("SetTextColor")
	pSetBkMode           = gdi32.NewProc("SetBkMode")
	pCreateSolidBrush    = gdi32.NewProc("CreateSolidBrush")
	pCreateFontW         = gdi32.NewProc("CreateFontW")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pDeleteObject        = gdi32.NewProc("DeleteObject")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBmp = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt              = gdi32.NewProc("BitBlt")
	pDeleteDC            = gdi32.NewProc("DeleteDC")
	pCreateRoundRectRgn  = gdi32.NewProc("CreateRoundRectRgn")
	pFillRgn             = gdi32.NewProc("FillRgn")
	pGetDeviceCaps       = gdi32.NewProc("GetDeviceCaps")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	pGetUserDefaultUILng = kernel32.NewProc("GetUserDefaultUILanguage")
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type rect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

const (
	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmPaint      = 0x000F
	wmEraseBkgnd = 0x0014
	wmSetIcon    = 0x0080
	wmApp        = 0x8000
	wmQuitLater  = wmApp + 1
	dtLeft       = 0x0000
	dtCenter     = 0x0001
	dtRight      = 0x0002
	dtVCenter    = 0x0004
	dtSingle     = 0x0020
	dtEllipsis   = 0x8000
	srcCopy      = 0x00CC0020
)

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

var (
	cBg     = rgb(20, 22, 30)
	cPanel  = rgb(30, 33, 44)
	cTrack  = rgb(44, 48, 62)
	cAccent = rgb(232, 116, 59)
	cText   = rgb(236, 238, 244)
	cMuted  = rgb(150, 156, 172)
)

type state struct {
	mu     sync.Mutex
	status string
	frac   float64
	detail string
	tick   int
}

var (
	st        state
	hwndMain  uintptr
	dpi       int32 = 96
	hIconBig  uintptr
	fTitle    uintptr
	fSub      uintptr
	fBody     uintptr
	fSmall    uintptr
	brushes   = map[uintptr]uintptr{}
	clientW   int32
	clientH   int32
)

func sc(v int32) int32 { return v * dpi / 96 }

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func brush(c uintptr) uintptr {
	if b, ok := brushes[c]; ok {
		return b
	}
	b, _, _ := pCreateSolidBrush.Call(c)
	brushes[c] = b
	return b
}

func font(size int32, weight int32) uintptr {
	f, _, _ := pCreateFontW.Call(uintptr(-sc(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Segoe UI"))))
	return f
}

func fill(hdc uintptr, r rect, c uintptr) {
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&r)), brush(c))
}

func round(hdc uintptr, r rect, rad int32, c uintptr) {
	if r.right <= r.left {
		return
	}
	rg, _, _ := pCreateRoundRectRgn.Call(uintptr(r.left), uintptr(r.top), uintptr(r.right+1), uintptr(r.bottom+1), uintptr(rad), uintptr(rad))
	pFillRgn.Call(hdc, rg, brush(c))
	pDeleteObject.Call(rg)
}

func text(hdc uintptr, s string, r rect, f uintptr, c uintptr, flags uintptr) {
	pSelectObject.Call(hdc, f)
	pSetTextColor.Call(hdc, c)
	p, _ := syscall.UTF16FromString(s)
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)-1), uintptr(unsafe.Pointer(&r)), flags)
}

func paint(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	w, h := clientW, clientH
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatibleBmp.Call(hdc, uintptr(w), uintptr(h))
	old, _, _ := pSelectObject.Call(mem, bmp)
	pSetBkMode.Call(mem, 1)

	st.mu.Lock()
	status, frac, detail, tick := st.status, st.frac, st.detail, st.tick
	st.mu.Unlock()

	fill(mem, rect{0, 0, w, h}, cBg)
	// accent strip on top
	fill(mem, rect{0, 0, w, sc(4)}, cAccent)

	pad := sc(28)
	icon := sc(64)
	if hIconBig != 0 {
		pDrawIconEx.Call(mem, uintptr(pad), uintptr(sc(30)), hIconBig, uintptr(icon), uintptr(icon), 0, 0, 3)
	}
	tx := pad + icon + sc(18)
	text(mem, "Claude Boss Battle", rect{tx, sc(30), w - pad, sc(68)}, fTitle, cText, dtLeft|dtSingle|dtVCenter)
	text(mem, T.sub, rect{tx, sc(68), w - pad, sc(94)}, fSub, cAccent, dtLeft|dtSingle|dtVCenter)

	// panel
	panel := rect{pad, sc(122), w - pad, h - pad}
	round(mem, panel, sc(16), cPanel)
	ip := sc(20)
	text(mem, status, rect{panel.left + ip, panel.top + sc(16), panel.right - ip, panel.top + sc(42)}, fBody, cText, dtLeft|dtSingle|dtVCenter|dtEllipsis)

	bar := rect{panel.left + ip, panel.top + sc(54), panel.right - ip, panel.top + sc(66)}
	round(mem, bar, sc(12), cTrack)
	bw := bar.right - bar.left
	if frac < 0 {
		seg := bw / 4
		x := (int32(tick) * sc(6)) % (bw + seg)
		l, r := bar.left+x-seg, bar.left+x
		if l < bar.left {
			l = bar.left
		}
		if r > bar.right {
			r = bar.right
		}
		round(mem, rect{l, bar.top, r, bar.bottom}, sc(12), cAccent)
	} else {
		if frac > 1 {
			frac = 1
		}
		fw := int32(float64(bw) * frac)
		if fw > 0 && fw < sc(12) {
			fw = sc(12)
		}
		round(mem, rect{bar.left, bar.top, bar.left + fw, bar.bottom}, sc(12), cAccent)
	}
	foot := rect{panel.left + ip, panel.top + sc(74), panel.right - ip, panel.top + sc(98)}
	if detail != "" {
		text(mem, detail, foot, fSmall, cMuted, dtLeft|dtSingle|dtVCenter)
	}
	if frac >= 0 {
		text(mem, itoa(int(frac*100+0.5))+"%", foot, fSmall, cMuted, dtRight|dtSingle|dtVCenter)
	}

	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, srcCopy)
	pSelectObject.Call(mem, old)
	pDeleteObject.Call(bmp)
	pDeleteDC.Call(mem)
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func itoa(n int) string {
	if n <= 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case wmPaint:
		paint(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmApp:
		pInvalidateRect.Call(hwnd, 0, 0)
		return 0
	case wmQuitLater:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmClose:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		os.Exit(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

type gui struct{}

func refresh() {
	if hwndMain != 0 {
		pPostMessageW.Call(hwndMain, wmApp, 0, 0)
	}
}

func (gui) Status(s string) {
	st.mu.Lock()
	st.status, st.detail, st.frac = s, "", -1
	st.mu.Unlock()
	refresh()
}

func (gui) Progress(f float64, d string) {
	st.mu.Lock()
	st.frac, st.detail = f, d
	st.mu.Unlock()
	refresh()
}

func (gui) Done() {
	st.mu.Lock()
	st.frac = 1
	st.mu.Unlock()
	refresh()
	time.Sleep(1800 * time.Millisecond)
	pPostMessageW.Call(hwndMain, wmQuitLater, 0, 0)
}

func (gui) Fail(err error) {
	pMessageBoxW.Call(hwndMain, uintptr(unsafe.Pointer(u16(err.Error()))), uintptr(unsafe.Pointer(u16(T.err))), 0x10)
	pPostMessageW.Call(hwndMain, wmQuitLater, 0, 0)
}

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func loadIcon(size int32) uintptr {
	b, err := payload.ReadFile("payload/icon.ico")
	if err != nil {
		return 0
	}
	p := filepath.Join(os.TempDir(), "cbb-setup-icon.ico")
	if os.WriteFile(p, b, 0644) != nil {
		return 0
	}
	h, _, _ := pLoadImageW.Call(0, uintptr(unsafe.Pointer(u16(p))), 1, uintptr(size), uintptr(size), 0x10)
	return h
}

func main() {
	runtime.LockOSThread()
	lang, _, _ := pGetUserDefaultUILng.Call()
	setLang(uint16(lang) & 0x3ff)

	pSetProcessDPIAware.Call()
	sdc, _, _ := pGetDC.Call(0)
	if d, _, _ := pGetDeviceCaps.Call(sdc, 88); d > 0 {
		dpi = int32(d)
	}
	pReleaseDC.Call(0, sdc)

	fTitle = font(26, 700)
	fSub = font(15, 600)
	fBody = font(15, 400)
	fSmall = font(13, 400)
	hIconBig = loadIcon(sc(64))
	hIconSmall := loadIcon(sc(16))
	st.frac = -1
	st.status = T.prep

	inst, _, _ := pGetModuleHandleW.Call(0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	cls := u16("CBBSetupWindow")
	wc := wndClassEx{
		style:         3,
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     inst,
		hIcon:         hIconBig,
		hCursor:       cur,
		hbrBackground: brush(cBg),
		lpszClassName: cls,
		hIconSm:       hIconSmall,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	clientW, clientH = sc(560), sc(270)
	style := uintptr(0x00C00000 | 0x00080000 | 0x00020000) // caption | sysmenu | minimizebox
	wr := rect{0, 0, clientW, clientH}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&wr)), style, 0)
	ww, wh := wr.right-wr.left, wr.bottom-wr.top
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	x, y := (int32(sw)-ww)/2, (int32(sh)-wh)/2

	hwndMain, _, _ = pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(u16("Claude Boss Battle — Setup"))),
		style, uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if hIconBig != 0 {
		pSendMessageW.Call(hwndMain, wmSetIcon, 1, hIconBig)
	}
	if hIconSmall != 0 {
		pSendMessageW.Call(hwndMain, wmSetIcon, 0, hIconSmall)
	}
	pShowWindow.Call(hwndMain, 5)
	pUpdateWindow.Call(hwndMain)

	// animation ticker for the indeterminate bar
	go func() {
		for {
			time.Sleep(33 * time.Millisecond)
			st.mu.Lock()
			st.tick++
			ind := st.frac < 0
			st.mu.Unlock()
			if ind {
				refresh()
			}
		}
	}()
	go install(gui{})

	var m msgT
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
