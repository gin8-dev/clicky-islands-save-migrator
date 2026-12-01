// Package wizard implements the GUI flow as platform-independent pages. A renderer (the Windows
// TaskDialog in internal/gui, or a test driver) shows a Page, reports button clicks, radio and
// checkbox state, and calls Poll and Live on a timer. All decisions and all calls into the
// migration, backup and install packages happen here, so the whole flow is testable without a GUI.
package wizard

// Button and radio IDs. IDClose is IDCANCEL, so the window's close box behaves like Close.
const (
	IDClose      = 2
	IDNext       = 100
	IDBack       = 101
	IDInstall    = 102
	IDCheck      = 103
	IDOpenFolder = 104
	IDRollback   = 105
	IDCheckAgain = 106
	IDStartOver  = 107
	IDRestore    = 108

	radioRepair   = 200
	radioImport   = 201
	radioVerify   = 202
	radioRollback = 203
	radioSnapshot = 300 // + index
	radioAccount  = 600 // + index
)

// Exported radio IDs of the action page (for renderer tests).
const (
	RadioRepair   = radioRepair
	RadioImport   = radioImport
	RadioVerify   = radioVerify
	RadioRollback = radioRollback
)

// Icon is the main icon of a page.
type Icon int

// Icons.
const (
	NoIcon Icon = iota
	InfoIcon
	WarningIcon
	ErrorIcon
	ShieldIcon
)

// Button is a push button or a radio button.
type Button struct {
	ID   int
	Text string
}

// Input is the state of a page's controls when a button is clicked.
type Input struct {
	Radio   int
	Checked bool
}

// Page is one wizard page.
type Page struct {
	Icon         Icon
	Instruction  string // main instruction (headline)
	Content      string
	Details      string // expandable
	Buttons      []Button
	Default      int // default button
	Radios       []Button
	DefaultRadio int
	Check        string // checkbox label; empty for none
	Checked      bool
	Busy         bool // shows a progress animation; Close does nothing

	// OnButton is called for every button except IDClose. It returns the next page, Stay, or nil
	// to close the wizard.
	OnButton func(id int, in Input) *Page
	// Enabled reports whether a button may be clicked. nil: all enabled.
	Enabled func(id int, in Input) bool
	// Poll is called on a timer while the page is shown; a non-nil result is shown next.
	Poll func() *Page
	// Live returns the current content; the renderer refreshes the content when it changes.
	Live func() string
}

// Stay is returned by OnButton to keep the current page.
var Stay = &Page{}

// IsEnabled reports whether button id is enabled for the given input.
func (p *Page) IsEnabled(id int, in Input) bool {
	return p.Enabled == nil || p.Enabled(id, in)
}

// InitialInput is the control state when the page is first shown.
func (p *Page) InitialInput() Input { return Input{Radio: p.DefaultRadio, Checked: p.Checked} }
