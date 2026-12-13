//go:build windows

package tray

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/chauveaul/vibe-rpc/internal/config"
	"github.com/chauveaul/vibe-rpc/internal/install"
	"github.com/chauveaul/vibe-rpc/internal/notch"
	"github.com/chauveaul/vibe-rpc/internal/server"
)

// The tray talks to Win32 directly through golang.org/x/sys/windows, so the
// release build stays CGO_ENABLED=0 and needs no extra dependency. Toasts are
// the tray icon's own balloon notifications, which Windows 10 and 11 show as
// regular toasts in the notification centre under vibe-rpc's name.

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW          = user32.NewProc("RegisterClassExW")
	procCreateWindowExW           = user32.NewProc("CreateWindowExW")
	procDefWindowProcW            = user32.NewProc("DefWindowProcW")
	procDestroyWindow             = user32.NewProc("DestroyWindow")
	procGetMessageW               = user32.NewProc("GetMessageW")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessageW          = user32.NewProc("DispatchMessageW")
	procPostQuitMessage           = user32.NewProc("PostQuitMessage")
	procPostMessageW              = user32.NewProc("PostMessageW")
	procRegisterWindowMessageW    = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu           = user32.NewProc("CreatePopupMenu")
	procAppendMenuW               = user32.NewProc("AppendMenuW")
	procTrackPopupMenu            = user32.NewProc("TrackPopupMenu")
	procDestroyMenu               = user32.NewProc("DestroyMenu")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow       = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId  = user32.NewProc("GetWindowThreadProcessId")
	procGetCursorPos              = user32.NewProc("GetCursorPos")
	procGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
	procCreateIconFromResourceEx  = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon               = user32.NewProc("DestroyIcon")
	procSetProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procShellNotifyIconW          = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmNull        = 0x0000
	wmDestroy     = 0x0002
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmContextMenu = 0x007B
	wmApp         = 0x8000
	wmTrayIcon    = wmApp + 1 // the icon's mouse and balloon events
	wmFeed        = wmApp + 2 // a new feed snapshot is ready

	nimAdd    = 0
	nimModify = 1
	nimDelete = 2

	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
	nifInfo    = 0x10

	niifInfo             = 0x01
	niifWarning          = 0x02
	niifRespectQuietTime = 0x80

	mfString    = 0x0000
	mfGrayed    = 0x0001
	mfSeparator = 0x0800

	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	smCxSmIcon = 49

	createNewProcessGroup = 0x00000200
	createNoWindow        = 0x08000000
)

// dpiAwarePerMonitorV2 is DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, (-4).
const dpiAwarePerMonitorV2 = ^uintptr(3)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

// notifyIconData is NOTIFYICONDATAW as of Windows Vista.
type notifyIconData struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32 // also uTimeout
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     uintptr
}

// app is the running tray. Window messages arrive on the thread that made
// the window, so everything but the feed poller runs there.
type app struct {
	exe            string
	hwnd           uintptr
	taskbarCreated uint32
	iconSize       int
	icons          map[State]uintptr
	planner        *Planner

	mu     sync.Mutex
	latest *server.NotchFeed // newest snapshot from the poller
	kick   chan struct{}     // asks the poller for a snapshot now
	done   chan struct{}

	// UI-thread state.
	feed   server.NotchFeed
	added  bool // the icon is in the notification area
	state  State
	tip    string
	toasts []Toast // waiting to be shown, one per feed tick
}

var theApp *app

// Run shows the tray icon until it's turned off: from its menu, with
// `vibe-rpc notch off`, in Settings, or when the session ends. It returns
// right away when another tray is already running in this session.
func Run() error {
	runtime.LockOSThread() // the window and its messages belong to this thread
	defer runtime.UnlockOSThread()

	// One tray per session. A tray whose window is up is running: leave it.
	// Otherwise the mutex may still belong to one that's closing (`vibe-rpc
	// notch on` restarts it), so wait for that to finish.
	if notch.Running() {
		return nil
	}
	name, _ := windows.UTF16PtrFromString(`Local\` + notch.TrayWindowClass)
	mutex, err := windows.CreateMutex(nil, false, name)
	if mutex == 0 {
		return fmt.Errorf("tray: %w", err)
	}
	defer windows.CloseHandle(mutex)
	if ev, _ := windows.WaitForSingleObject(mutex, 5000); ev != windows.WAIT_OBJECT_0 && ev != windows.WAIT_ABANDONED {
		return nil // another tray is starting up
	}
	defer windows.ReleaseMutex(mutex)

	if !config.Load().Notch.Enabled {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	a := &app{
		exe:     install.StableBinaryPath(exe),
		icons:   map[State]uintptr{},
		planner: NewPlanner(MemoryPath()),
		kick:    make(chan struct{}, 1),
		done:    make(chan struct{}),
		state:   Idle,
	}
	a.planner.IsFront = foregroundIs
	theApp = a

	// Sharp icons on scaled displays (Windows 10 1703+; harmless to skip).
	if procSetProcessDpiAwarenessCtx.Find() == nil {
		_, _, _ = procSetProcessDpiAwarenessCtx.Call(dpiAwarePerMonitorV2)
	}
	a.iconSize = 16
	if n, _, _ := procGetSystemMetrics.Call(smCxSmIcon); n > 0 {
		a.iconSize = int(n)
	}

	if err := a.createWindow(); err != nil {
		return err
	}
	defer a.cleanup()
	a.addIcon()
	go a.poll()
	log.Printf("tray: running (vibe-rpc %s)", exe)

	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 { // WM_QUIT, or an error
			return nil
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (a *app) createWindow() error {
	var inst uintptr
	inst, _, _ = procGetModuleHandleW.Call(0)
	cls, _ := windows.UTF16PtrFromString(notch.TrayWindowClass)
	wc := wndClassEx{
		WndProc:   windows.NewCallback(wndProc),
		Instance:  inst,
		ClassName: cls,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("tray: RegisterClassEx: %w", err)
	}
	title, _ := windows.UTF16PtrFromString("vibe-rpc")
	// A hidden top-level window rather than a message-only one: only
	// top-level windows hear Explorer's TaskbarCreated broadcast.
	h, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("tray: CreateWindowEx: %w", err)
	}
	a.hwnd = h
	tc, _ := windows.UTF16PtrFromString("TaskbarCreated")
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tc)))
	a.taskbarCreated = uint32(r)
	return nil
}

func wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	a := theApp
	if a == nil {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
		return r
	}
	switch uint32(msg) {
	case wmTrayIcon:
		switch uint32(lparam) & 0xffff {
		case wmLButtonUp, wmRButtonUp, wmContextMenu:
			a.showMenu()
		}
		return 0
	case wmFeed:
		a.onFeed()
		return 0
	case wmDestroy:
		a.removeIcon()
		a.hwnd = 0
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	if a.taskbarCreated != 0 && uint32(msg) == a.taskbarCreated {
		// Explorer restarted and forgot every icon: add ours back.
		a.added = false
		a.addIcon()
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

// poll builds a feed snapshot every second (or right after a menu action)
// and hands it to the window thread.
func (a *app) poll() {
	for {
		f, ok := buildFeed()
		if ok {
			a.mu.Lock()
			a.latest = &f
			a.mu.Unlock()
			_, _, _ = procPostMessageW.Call(a.hwnd, wmFeed, 0, 0)
			if !f.Enabled {
				// Turned off in Settings or config: close like VibeNotch does.
				log.Printf("tray: VibeNotch was turned off; quitting")
				_, _, _ = procPostMessageW.Call(a.hwnd, 0x0010 /* WM_CLOSE */, 0, 0)
				return
			}
		}
		select {
		case <-a.done:
			return
		case <-a.kick:
		case <-time.After(time.Second):
		}
	}
}

// buildFeed is server.BuildNotchFeed, kept from taking the tray down if a
// snapshot ever panics.
func buildFeed() (f server.NotchFeed, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("tray: building the feed failed: %v", r)
			ok = false
		}
	}()
	return server.BuildNotchFeed(), true
}

func (a *app) onFeed() {
	a.mu.Lock()
	f := a.latest
	a.mu.Unlock()
	if f == nil {
		return
	}
	a.feed = *f
	now := time.Now()
	a.addIcon() // retries until the taskbar exists (early at login)
	v := Summarize(a.feed, now)
	if v.State != a.state || v.Tooltip != a.tip {
		a.state, a.tip = v.State, v.Tooltip
		a.modify(nifIcon | nifTip)
	}
	a.toasts = append(a.toasts, a.planner.Plan(a.feed, now)...)
	// One toast per tick, so a burst doesn't replace itself before it's seen.
	if len(a.toasts) > 0 && a.added {
		a.showToast(a.toasts[0])
		a.toasts = a.toasts[1:]
	}
}

func (a *app) iconFor(s State) uintptr {
	if h, ok := a.icons[s]; ok {
		return h
	}
	bits := IconDIB(s, a.iconSize)
	h, _, _ := procCreateIconFromResourceEx.Call(uintptr(unsafe.Pointer(&bits[0])), uintptr(len(bits)),
		1, 0x00030000, uintptr(a.iconSize), uintptr(a.iconSize), 0)
	if h != 0 {
		a.icons[s] = h
	}
	return h
}

func (a *app) baseData(flags uint32) notifyIconData {
	d := notifyIconData{Wnd: a.hwnd, ID: 1, Flags: flags, CallbackMessage: wmTrayIcon}
	d.Size = uint32(unsafe.Sizeof(d))
	if flags&nifIcon != 0 {
		d.Icon = a.iconFor(a.state)
	}
	if flags&nifTip != 0 {
		tip := a.tip
		if tip == "" {
			tip = "vibe-rpc"
		}
		putUTF16(d.Tip[:], tip)
	}
	return d
}

func shellNotify(op uintptr, d *notifyIconData) bool {
	r, _, _ := procShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(d)))
	return r != 0
}

func (a *app) addIcon() {
	if a.added {
		return
	}
	d := a.baseData(nifMessage | nifIcon | nifTip)
	a.added = shellNotify(nimAdd, &d)
	if !a.added {
		// It may still be there from before Explorer's restart.
		a.added = shellNotify(nimModify, &d)
	}
}

func (a *app) modify(flags uint32) {
	if !a.added {
		return
	}
	d := a.baseData(flags)
	if !shellNotify(nimModify, &d) {
		a.added = false // try adding it again next tick
	}
}

func (a *app) removeIcon() {
	if !a.added {
		return
	}
	d := a.baseData(0)
	shellNotify(nimDelete, &d)
	a.added = false
}

func (a *app) showToast(t Toast) {
	d := a.baseData(nifInfo)
	putUTF16(d.InfoTitle[:], t.Title)
	putUTF16(d.Info[:], t.Body)
	d.InfoFlags = niifInfo | niifRespectQuietTime
	if t.Warning() {
		d.InfoFlags = niifWarning | niifRespectQuietTime
	}
	shellNotify(nimModify, &d)
}

func (a *app) showMenu() {
	items := Menu(a.feed, time.Now())
	h, _, _ := procCreatePopupMenu.Call()
	if h == 0 {
		return
	}
	defer procDestroyMenu.Call(h)
	for i, it := range items {
		switch {
		case it.Separator:
			_, _, _ = procAppendMenuW.Call(h, mfSeparator, 0, 0)
		default:
			// "&" marks a keyboard shortcut in menus; project names may have one.
			label, _ := windows.UTF16PtrFromString(strings.ReplaceAll(it.Label, "&", "&&"))
			flags, id := uintptr(mfString), uintptr(i+1)
			if it.Action == ActionNone {
				flags |= mfGrayed
			}
			_, _, _ = procAppendMenuW.Call(h, flags, id, uintptr(unsafe.Pointer(label)))
		}
	}
	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Without this the menu doesn't close when you click elsewhere.
	_, _, _ = procSetForegroundWindow.Call(a.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(h, tpmRightButton|tpmNoNotify|tpmReturnCmd,
		uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
	_, _, _ = procPostMessageW.Call(a.hwnd, wmNull, 0, 0)
	if cmd == 0 || int(cmd) > len(items) {
		return
	}
	a.run(items[cmd-1].Action)
}

// run starts the vibe-rpc command behind a menu action without a console
// window, then refreshes the icon once it's done.
func (a *app) run(act Action) {
	args := act.Command()
	if len(args) == 0 {
		return
	}
	cmd := exec.Command(a.exe, args...) //nolint:gosec // G204: our own binary with a menu action's fixed arguments
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | createNoWindow, HideWindow: true}
	if err := cmd.Start(); err != nil {
		log.Printf("tray: vibe-rpc %s: %v", strings.Join(args, " "), err)
		return
	}
	go func() {
		_ = cmd.Wait()
		select {
		case a.kick <- struct{}{}:
		default:
		}
	}()
}

func (a *app) cleanup() {
	close(a.done)
	a.removeIcon()
	for _, h := range a.icons {
		_, _, _ = procDestroyIcon.Call(h)
	}
	if a.hwnd != 0 {
		_, _, _ = procDestroyWindow.Call(a.hwnd)
	}
	theApp = nil
}

// foregroundIs reports whether the foreground window belongs to pid.
func foregroundIs(pid int32) bool {
	h, _, _ := procGetForegroundWindow.Call()
	if h == 0 {
		return false
	}
	var owner uint32
	_, _, _ = procGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&owner)))
	return owner != 0 && owner == uint32(pid)
}

// putUTF16 copies s into a fixed, NUL-terminated UTF-16 field.
func putUTF16(dst []uint16, s string) {
	u := utf16.Encode([]rune(s))
	if len(u) > len(dst)-1 {
		u = u[:len(dst)-1]
	}
	n := copy(dst, u)
	dst[n] = 0
}
