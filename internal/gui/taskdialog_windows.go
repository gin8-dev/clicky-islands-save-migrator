//go:build windows

package gui

import (
	"encoding/binary"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/wizard"
)

var (
	procLoadImage          = user32.NewProc("LoadImageW")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
	comctl32               = syscall.NewLazyDLL("comctl32.dll")
	procTaskDialogIndirect = comctl32.NewProc("TaskDialogIndirect")
	procSendMessage        = user32.NewProc("SendMessageW")
)

// TASKDIALOGCONFIG is declared with 1-byte packing in commctrl.h: 160 bytes on amd64.
const (
	cfgSize            = 160
	offSize            = 0
	offFlags           = 20
	offCommonButtons   = 24
	offWindowTitle     = 28
	offMainIcon        = 36
	offMainInstruction = 44
	offContent         = 52
	offButtonCount     = 60
	offButtons         = 64
	offDefaultButton   = 72
	offRadioCount      = 76
	offRadios          = 80
	offDefaultRadio    = 88
	offVerification    = 92
	offExpanded        = 100
	offExpandedCtl     = 108
	offCollapsedCtl    = 116
	offFooter          = 132
	offCallback        = 140
	offWidth           = 156
	buttonSize         = 12 // TASKDIALOG_BUTTON, also packed: int + pointer
)

// TaskDialog flags, notifications and messages (commctrl.h).
const (
	tdfEnableHyperlinks       = 0x0001
	tdfAllowCancellation      = 0x0008
	tdfVerificationChecked    = 0x0100
	tdfShowMarquee            = 0x0400
	tdfCallbackTimer          = 0x0800
	tdfPositionRelative       = 0x1000
	tdfNoDefaultRadio         = 0x4000
	tdnCreated                = 0
	tdnNavigated              = 1
	tdnButtonClicked          = 2
	tdnHyperlinkClicked       = 3
	tdnTimer                  = 4
	tdnRadioButtonClicked     = 6
	tdnVerificationClicked    = 8
	wmUser                    = 0x400
	tdmNavigatePage           = wmUser + 101
	tdmClickButton            = wmUser + 102
	tdmClickRadioButton       = wmUser + 110
	tdmSetProgressBarMarquee  = wmUser + 107
	tdmSetElementText         = wmUser + 108
	tdmEnableButton           = wmUser + 111
	tdeContent                = 0
	sOK                       = 0
	sFalse                    = 1 // keep the dialog open
	dialogWidthDLU            = 290
	liveRefreshInterval       = time.Second
	iconWarning, iconError    = 0xFFFF, 0xFFFE // MAKEINTRESOURCE(-1), (-2)
	iconInformation, iconShld = 0xFFFD, 0xFFFC // MAKEINTRESOURCE(-3), (-4)
)

// u16 converts s to a NUL-terminated UTF-16 string (NUL characters are dropped).
func u16(s string) []uint16 {
	return append(utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", ""))), 0)
}

// config is one TASKDIALOGCONFIG plus the memory it points to, kept alive while in use.
type config struct {
	buf  []byte
	keep [][]uint16
	btns []byte
	rads []byte
}

func (c *config) ptr(off int, p uintptr) { binary.LittleEndian.PutUint64(c.buf[off:], uint64(p)) }
func (c *config) u32(off int, v uint32)  { binary.LittleEndian.PutUint32(c.buf[off:], v) }

func (c *config) str(off int, s string) {
	if s == "" {
		return
	}
	u := u16(s)
	c.keep = append(c.keep, u)
	c.ptr(off, uintptr(unsafe.Pointer(&u[0])))
}

func (c *config) buttonArray(bs []wizard.Button) []byte {
	arr := make([]byte, buttonSize*len(bs))
	for i, b := range bs {
		u := u16(b.Text)
		c.keep = append(c.keep, u)
		binary.LittleEndian.PutUint32(arr[buttonSize*i:], uint32(int32(b.ID)))
		binary.LittleEndian.PutUint64(arr[buttonSize*i+4:], uint64(uintptr(unsafe.Pointer(&u[0]))))
	}
	return arr
}

func iconOf(i wizard.Icon) uintptr {
	switch i {
	case wizard.InfoIcon:
		return iconInformation
	case wizard.WarningIcon:
		return iconWarning
	case wizard.ErrorIcon:
		return iconError
	case wizard.ShieldIcon:
		return iconShld
	}
	return 0
}

// setWindowIcon gives the dialog the application icon (resource group 1) in the title bar and
// taskbar; TaskDialog otherwise shows a generic one.
func setWindowIcon(hwnd uintptr) {
	const imageIcon, wmSetIcon, iconSmall, iconBig, smCxIcon, smCxSmIcon = 1, 0x80, 0, 1, 11, 49
	module, _, _ := procGetModuleHandle.Call(0)
	for _, which := range [][2]uintptr{{iconSmall, smCxSmIcon}, {iconBig, smCxIcon}} {
		size, _, _ := procGetSystemMetrics.Call(which[1])
		if icon, _, _ := procLoadImage.Call(module, 1, imageIcon, size, size, 0); icon != 0 {
			procSendMessage.Call(hwnd, wmSetIcon, which[0], icon)
		}
	}
}

// renderer shows wizard pages in a single TaskDialog, navigating between pages.
type renderer struct {
	app      *wizard.App
	page     *wizard.Page
	in       wizard.Input
	hwnd     uintptr
	callback uintptr
	configs  []*config // every config stays alive until the dialog has closed
	live     []uint16
	lastLive string
	lastTick time.Time
	failure  error // a panic inside a callback; the dialog is closed and the error shown
	closing  bool
	// autopilot is called on every timer tick (tests only; nil in production).
	autopilot func(r *renderer)
	// trace observes every notification (tests only; nil in production).
	trace func(msg, wparam uintptr)
}

func newRenderer(app *wizard.App) *renderer {
	r := &renderer{app: app}
	r.callback = syscall.NewCallback(r.notify)
	return r
}

func (r *renderer) build(p *wizard.Page) *config {
	c := &config{buf: make([]byte, cfgSize)}
	c.u32(offSize, cfgSize)
	flags := uint32(tdfAllowCancellation | tdfCallbackTimer | tdfEnableHyperlinks | tdfPositionRelative)
	if p.Busy {
		flags |= tdfShowMarquee
	}
	if p.Checked {
		flags |= tdfVerificationChecked
	}
	if len(p.Radios) > 0 && p.DefaultRadio == 0 {
		flags |= tdfNoDefaultRadio
	}
	c.u32(offFlags, flags)
	c.u32(offCommonButtons, 0)
	c.str(offWindowTitle, texts.WindowTitle)
	c.ptr(offMainIcon, iconOf(p.Icon))
	c.str(offMainInstruction, p.Instruction)
	c.str(offContent, p.Content)
	if len(p.Buttons) > 0 {
		c.btns = c.buttonArray(p.Buttons)
		c.u32(offButtonCount, uint32(len(p.Buttons)))
		c.ptr(offButtons, uintptr(unsafe.Pointer(&c.btns[0])))
		c.u32(offDefaultButton, uint32(int32(p.Default)))
	}
	if len(p.Radios) > 0 {
		c.rads = c.buttonArray(p.Radios)
		c.u32(offRadioCount, uint32(len(p.Radios)))
		c.ptr(offRadios, uintptr(unsafe.Pointer(&c.rads[0])))
		c.u32(offDefaultRadio, uint32(int32(p.DefaultRadio)))
	}
	c.str(offVerification, p.Check)
	if p.Details != "" {
		c.str(offExpanded, p.Details)
		c.str(offExpandedCtl, texts.DetailsHide)
		c.str(offCollapsedCtl, texts.DetailsShow)
	}
	c.str(offFooter, texts.Footer)
	c.ptr(offCallback, r.callback)
	c.u32(offWidth, dialogWidthDLU)
	r.configs = append(r.configs, c)
	return c
}

// run shows the dialog with the first page and returns when it closes.
func (r *renderer) run(first *wizard.Page) error {
	if err := procTaskDialogIndirect.Find(); err != nil {
		return fmt.Errorf("this version of Windows does not provide the dialog this tool needs: %w", err)
	}
	r.page = first
	c := r.build(first)
	hr, _, _ := procTaskDialogIndirect.Call(uintptr(unsafe.Pointer(&c.buf[0])), 0, 0, 0)
	if r.failure != nil {
		return r.failure
	}
	if hr != sOK {
		return fmt.Errorf("the dialog could not be shown (HRESULT %#x)", uint32(hr))
	}
	return nil
}

func (r *renderer) send(msg uint32, wparam, lparam uintptr) uintptr {
	ret, _, _ := procSendMessage.Call(r.hwnd, uintptr(msg), wparam, lparam)
	return ret
}

func (r *renderer) navigate(p *wizard.Page) {
	r.page = p
	r.live, r.lastLive = nil, ""
	c := r.build(p)
	r.send(tdmNavigatePage, 0, uintptr(unsafe.Pointer(&c.buf[0])))
}

// refreshButtons applies the page's enabled state to its buttons.
func (r *renderer) refreshButtons() {
	for _, b := range r.page.Buttons {
		enable := uintptr(0)
		if b.ID == wizard.IDClose && !r.page.Busy || b.ID != wizard.IDClose && r.page.IsEnabled(b.ID, r.in) {
			enable = 1
		}
		r.send(tdmEnableButton, uintptr(b.ID), enable)
	}
}

func (r *renderer) refreshLive() {
	if r.page.Live == nil {
		return
	}
	s := r.page.Live()
	if s == r.lastLive {
		return
	}
	r.lastLive = s
	r.live = u16(s)
	r.send(tdmSetElementText, tdeContent, uintptr(unsafe.Pointer(&r.live[0])))
}

// notify is the TaskDialog callback. It never lets a panic escape into Windows.
func (r *renderer) notify(hwnd, msg, wparam, lparam, _ uintptr) (ret uintptr) {
	defer func() {
		if p := recover(); p != nil {
			r.failure = fmt.Errorf("internal error: %v", p)
			r.closing = true
			r.send(tdmClickButton, wizard.IDClose, 0)
			ret = sOK
		}
	}()
	r.hwnd = hwnd
	if r.trace != nil {
		r.trace(msg, wparam)
	}
	switch msg {
	case tdnCreated, tdnNavigated:
		if msg == tdnCreated {
			setWindowIcon(hwnd)
		}
		r.in = r.page.InitialInput()
		r.refreshButtons()
		if r.page.Busy {
			r.send(tdmSetProgressBarMarquee, 1, 0)
		}
		r.lastTick = time.Now()
	case tdnButtonClicked:
		return r.click(int(int32(wparam)))
	case tdnRadioButtonClicked:
		r.in.Radio = int(int32(wparam))
		r.refreshButtons()
	case tdnVerificationClicked:
		r.in.Checked = wparam != 0
		r.refreshButtons()
	case tdnTimer:
		if r.autopilot != nil {
			r.autopilot(r)
		}
		if selftestClose {
			r.closing = true
			r.send(tdmClickButton, wizard.IDClose, 0)
			return sOK
		}
		if r.page.Poll != nil {
			if next := r.page.Poll(); next != nil {
				r.navigate(next)
				return sOK
			}
		}
		if time.Since(r.lastTick) >= liveRefreshInterval {
			r.lastTick = time.Now()
			r.refreshLive()
			r.refreshButtons()
		}
	case tdnHyperlinkClicked:
		r.app.OnLink(syscall.UTF16ToString(unsafe.Slice(*(**uint16)(unsafe.Pointer(&lparam)), 64)))
	}
	return sOK
}

func (r *renderer) click(id int) uintptr {
	if id == wizard.IDClose {
		if r.page.Busy && !r.closing {
			return sFalse
		}
		return sOK
	}
	if !r.page.IsEnabled(id, r.in) {
		return sFalse
	}
	next := r.page.OnButton(id, r.in)
	switch next {
	case nil:
		return sOK
	case wizard.Stay:
		return sFalse
	}
	r.navigate(next)
	return sFalse
}
