package wizard

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/backup"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/discover"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/inspect"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/install"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/migrate"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/reference"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/save"
	"github.com/gin8-dev/clicky-islands-save-migrator/internal/texts"
)

// HelpURL is opened by the footer link.
const HelpURL = "https://github.com/gin8-dev/clicky-islands-save-migrator#readme"

// App holds the wizard's environment and state.
type App struct {
	Root string      // %APPDATA%\Karrot Games
	Env  install.Env // Env.BackupDir is the snapshot folder
	// Open opens a folder or URL in Explorer or the browser (only on explicit clicks).
	Open func(target string) error

	gameMu    sync.Mutex
	gameAt    time.Time
	gameErr   error
	gameKnown bool
}

// Start returns the welcome page.
func (a *App) Start() *Page {
	return &Page{
		Instruction: texts.WelcomeTitle,
		Content:     texts.WelcomeContent,
		Buttons:     []Button{{IDNext, texts.BtnNext}, {IDClose, texts.BtnClose}},
		Default:     IDNext,
		OnButton: func(id int, _ Input) *Page {
			return a.home("")
		},
	}
}

// OnLink handles footer links.
func (a *App) OnLink(href string) {
	if href == "help" && a.Open != nil {
		a.Open(HelpURL)
	}
}

// gameState reports whether the game is closed, cached for half a second because it is polled.
func (a *App) gameState() error {
	a.gameMu.Lock()
	defer a.gameMu.Unlock()
	if !a.gameKnown || time.Since(a.gameAt) > 500*time.Millisecond {
		a.gameErr = a.Env.CheckGameClosed()
		a.gameAt, a.gameKnown = time.Now(), true
	}
	return a.gameErr
}

func (a *App) gameStatusLine() string {
	err := a.gameState()
	switch {
	case err == nil:
		return texts.GameClosed
	case errors.Is(err, install.ErrGameRunning):
		return texts.GameRunning
	default:
		return fmt.Sprintf(texts.GameUnknown, err)
	}
}

func hours(secs float64) string { return fmt.Sprintf("%.1f h", secs/3600) }

func statsLine(st save.Stats) string {
	return fmt.Sprintf(texts.StatsLine, hours(st.TimePlayedSecs), st.IslandsPlayed, len(st.UnlockedArtifacts), st.UnlockedSkills)
}

func (a *App) errorPage(err error, back func() *Page) *Page {
	msg := texts.ErrorGeneric
	switch {
	case errors.Is(err, install.ErrGameRunning):
		msg = texts.ErrorGameRunning
	case errors.Is(err, install.ErrSourceChanged), errors.Is(err, install.ErrTargetChanged):
		msg = texts.ErrorSourceChanged
	case errors.Is(err, install.ErrInstallReverted):
		msg = texts.ErrorReverted
	}
	p := &Page{Icon: ErrorIcon, Instruction: texts.ErrorTitle, Content: msg, Details: err.Error(),
		Buttons: []Button{{IDStartOver, texts.BtnStartOver}, {IDClose, texts.BtnClose}}, Default: IDStartOver}
	p.OnButton = func(id int, _ Input) *Page { return a.home("") }
	if back != nil {
		p.Buttons = append([]Button{{IDBack, texts.BtnBack}}, p.Buttons...)
		p.Default = IDBack
		p.OnButton = func(id int, _ Input) *Page {
			if id == IDBack {
				return back()
			}
			return a.home("")
		}
	}
	return p
}

// working runs op in the background and shows its result page when done.
func (a *App) working(content string, op func() *Page) *Page {
	done := make(chan *Page, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- a.errorPage(fmt.Errorf("internal error: %v", r), nil)
			}
		}()
		done <- op()
	}()
	return &Page{
		Busy: true, Instruction: texts.WorkingTitle, Content: content,
		Buttons: []Button{{IDClose, texts.BtnClose}},
		Enabled: func(int, Input) bool { return false },
		Poll: func() *Page {
			select {
			case p := <-done:
				return p
			default:
				return nil
			}
		},
	}
}

// home rescans the saves and shows the action page for account (or the only/first account).
func (a *App) home(account string) *Page {
	rep, err := inspect.Scan(a.Root)
	if errors.Is(err, discover.ErrNoSaveFolders) {
		return &Page{Icon: WarningIcon, Instruction: texts.NoSavesTitle, Content: fmt.Sprintf(texts.NoSavesContent, a.Root),
			Buttons: []Button{{IDCheckAgain, texts.BtnCheckAgain}, {IDClose, texts.BtnClose}}, Default: IDCheckAgain,
			OnButton: func(int, Input) *Page { return a.home(account) }}
	}
	if err != nil {
		return a.errorPage(err, nil)
	}
	var accounts []inspect.AccountReport
	for _, acc := range rep.Accounts {
		if live(acc) != nil || demo(acc) != nil {
			accounts = append(accounts, acc)
		}
	}
	switch {
	case len(accounts) == 0:
		return &Page{Icon: WarningIcon, Instruction: texts.NoSavesTitle, Content: fmt.Sprintf(texts.NoSavesContent, a.Root),
			Buttons: []Button{{IDCheckAgain, texts.BtnCheckAgain}, {IDClose, texts.BtnClose}}, Default: IDCheckAgain,
			OnButton: func(int, Input) *Page { return a.home(account) }}
	case len(accounts) == 1:
		return a.actionPage(accounts[0])
	}
	for _, acc := range accounts {
		if acc.Account == account {
			return a.actionPage(acc)
		}
	}
	return a.accountPage(accounts)
}

func live(acc inspect.AccountReport) *inspect.EntryReport {
	for i, f := range acc.Files {
		if f.Kind == discover.FullSave && !f.Misplaced {
			return &acc.Files[i]
		}
	}
	return nil
}

func demo(acc inspect.AccountReport) *inspect.EntryReport {
	for i, f := range acc.Files {
		if f.Kind == discover.DemoSave && !f.Misplaced {
			return &acc.Files[i]
		}
	}
	return nil
}

func (a *App) accountPage(accounts []inspect.AccountReport) *Page {
	p := &Page{Instruction: texts.AccountTitle, Content: texts.AccountContent,
		Buttons: []Button{{IDNext, texts.BtnNext}, {IDClose, texts.BtnClose}}, Default: IDNext,
		DefaultRadio: radioAccount}
	for i, acc := range accounts {
		var parts []string
		if l := live(acc); l != nil && l.Report != nil {
			parts = append(parts, "full game "+hours(l.Report.Stats.TimePlayedSecs))
		}
		if d := demo(acc); d != nil && d.Report != nil {
			parts = append(parts, "demo "+hours(d.Report.Stats.TimePlayedSecs))
		}
		short := acc.Account
		if len(short) > 4 {
			short = short[len(short)-4:]
		}
		p.Radios = append(p.Radios, Button{radioAccount + i, fmt.Sprintf(texts.AccountRadio, short, strings.Join(parts, ", "))})
	}
	p.OnButton = func(_ int, in Input) *Page {
		i := in.Radio - radioAccount
		if i < 0 || i >= len(accounts) {
			return Stay
		}
		return a.home(accounts[i].Account)
	}
	return p
}

// snapshots returns this root's snapshots (newest first) and those followed by an install.
func (a *App) snapshots() (all, installs []backup.Snapshot, err error) {
	snaps, _, err := backup.List(a.Env.BackupDir)
	if err != nil {
		return nil, nil, err
	}
	for _, s := range snaps {
		if !strings.EqualFold(filepath.Clean(s.Manifest.Root), filepath.Clean(a.Root)) {
			continue
		}
		all = append(all, s)
		if rec, err := s.InstallRecord(); err == nil && rec != nil {
			installs = append(installs, s)
		}
	}
	return all, installs, nil
}

func (a *App) actionPage(acc inspect.AccountReport) *Page {
	ref, err := reference.Embedded()
	if err != nil {
		return a.errorPage(err, nil)
	}
	var lines []string
	p := &Page{Instruction: texts.ScanTitle}
	l, d := live(acc), demo(acc)

	switch {
	case l == nil:
		lines = append(lines, texts.NoLiveSave)
	case l.Report == nil:
		lines = append(lines, fmt.Sprintf(texts.LiveUnreadable, l.Error))
	default:
		st, plan := l.Report.Stats, l.Report.Migration
		line := fmt.Sprintf(texts.LiveLine, hours(st.TimePlayedSecs), len(st.UnlockedArtifacts), ref.ArtifactCount())
		switch {
		case !plan.Allowed():
			line += " " + texts.LiveBlocked
			p.Radios = append(p.Radios, Button{radioRepair, texts.RadioRepair})
		case plan.NeedsChange():
			line += " " + fmt.Sprintf(texts.LiveRepairNeeded, len(plan.AddedArtifacts))
			p.Radios = append(p.Radios, Button{radioRepair, texts.RadioRepair})
		default:
			line += " " + texts.LiveNoRepair
		}
		lines = append(lines, line)
	}
	switch {
	case d == nil:
		lines = append(lines, texts.NoDemoSave)
	case d.Report == nil || d.Report.Layout != save.LayoutDemo:
		lines = append(lines, texts.DemoAlreadyUsed)
	default:
		lines = append(lines, fmt.Sprintf(texts.DemoLine, hours(d.Report.Stats.TimePlayedSecs), len(d.Report.Stats.UnlockedArtifacts)))
		label := texts.RadioImport
		if l != nil {
			label = texts.RadioImportOver
		}
		p.Radios = append(p.Radios, Button{radioImport, label})
	}
	all, installs, serr := a.snapshots()
	if serr != nil {
		lines = append(lines, fmt.Sprintf(texts.SnapshotListError, serr))
	} else {
		lines = append(lines, fmt.Sprintf(texts.SnapshotsLine, len(all)))
	}
	if len(installs) > 0 {
		p.Radios = append(p.Radios, Button{radioVerify, texts.RadioVerify})
	}
	if len(all) > 0 {
		p.Radios = append(p.Radios, Button{radioRollback, texts.RadioRollback})
	}
	for _, f := range acc.Files {
		if l != nil && l.Report != nil && f.Report != nil && f.Kind != discover.DemoSave && f.Path != l.Path &&
			f.Report.Stats.TimePlayedSecs > l.Report.Stats.TimePlayedSecs {
			lines = append(lines, fmt.Sprintf(texts.StaleWarning, filepath.Base(f.Path)))
			break
		}
	}
	p.Content = strings.Join(lines, "\n\n")
	p.Details = scanDetails(acc)

	if len(p.Radios) == 0 {
		p.Icon = InfoIcon
		p.Content += "\n\n" + texts.NothingToDo
		p.Buttons = []Button{{IDClose, texts.BtnClose}}
		p.Default = IDClose
		return p
	}
	p.DefaultRadio = p.Radios[0].ID
	p.Buttons = []Button{{IDNext, texts.BtnNext}, {IDClose, texts.BtnClose}}
	p.Default = IDNext
	p.OnButton = func(_ int, in Input) *Page {
		switch in.Radio {
		case radioRepair:
			return a.reportPage(l.Path, acc.Account)
		case radioImport:
			return a.reportPage(d.Path, acc.Account)
		case radioVerify:
			return a.verifyPage(installs[0].Name, acc.Account)
		case radioRollback:
			return a.pickSnapshotPage(all, acc.Account)
		}
		return Stay
	}
	return p
}

func scanDetails(acc inspect.AccountReport) string {
	var b strings.Builder
	for _, f := range acc.Files {
		name := f.Kind.String()
		if f.Kind == discover.RotatingBackup {
			name = fmt.Sprintf("backup %d", f.Slot)
		}
		if f.Report == nil {
			fmt.Fprintf(&b, "%s: %s\n", name, f.Error)
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", name, statsLine(f.Report.Stats))
	}
	return strings.TrimSpace(b.String())
}

// reportPage prepares an install from source and explains it.
func (a *App) reportPage(source, account string) *Page {
	back := func() *Page { return a.home(account) }
	job, err := install.Prepare(source, install.Options{})
	nav := []Button{{IDBack, texts.BtnBack}, {IDClose, texts.BtnClose}}
	backOnly := func(int, Input) *Page { return back() }
	switch {
	case errors.Is(err, migrate.ErrNothingToDo):
		return &Page{Icon: InfoIcon, Instruction: texts.NoChangeTitle, Content: texts.NoChangeContent,
			Buttons: nav, Default: IDBack, OnButton: backOnly}
	case errors.Is(err, migrate.ErrNotAllowed):
		var notes []string
		if rep, ierr := inspect.File(source); ierr == nil {
			for _, i := range rep.Migration.Issues {
				if i.Severity == save.Blocker {
					notes = append(notes, "•  "+strings.TrimSpace(i.Field+": "+i.Message))
				}
			}
		}
		return &Page{Icon: ErrorIcon, Instruction: texts.BlockedTitle, Content: texts.BlockedContent,
			Details: strings.Join(notes, "\n"), Buttons: nav, Default: IDBack, OnButton: backOnly}
	case errors.Is(err, install.ErrStale):
		name := strings.TrimSpace(strings.TrimPrefix(err.Error(), install.ErrStale.Error()+":"))
		return &Page{Icon: WarningIcon, Instruction: texts.StaleTitle, Content: fmt.Sprintf(texts.StaleContent, name),
			Buttons: nav, Default: IDBack, OnButton: backOnly}
	case err != nil:
		return a.errorPage(err, back)
	}

	plan := job.SourceReport.Migration
	p := &Page{Buttons: []Button{{IDNext, texts.BtnNext}, {IDBack, texts.BtnBack}, {IDClose, texts.BtnClose}}, Default: IDNext}
	if job.Kind == install.Repair {
		p.Instruction = texts.RepairTitle
		p.Content = fmt.Sprintf(texts.RepairContent, plan.MissingBefore, plan.Ref.ArtifactCount(), plan.PoolBefore, plan.PoolAfter)
	} else {
		p.Instruction = texts.ImportTitle
		p.Content = fmt.Sprintf(texts.ImportContent, plan.PoolBefore, plan.PoolAfter)
	}
	p.Content += "\n\n" + statsLine(job.SourceReport.Stats)
	if job.NeedsReplaceConfirmation {
		existing := "(cannot be read)"
		if job.Existing != nil {
			existing = statsLine(job.Existing.Stats)
		}
		p.Icon = WarningIcon
		p.Content += "\n\n" + fmt.Sprintf(texts.ImportReplace, existing, statsLine(job.SourceReport.Stats))
		p.Check = texts.ImportReplaceCheck
		p.Enabled = func(id int, in Input) bool { return id != IDNext || in.Checked }
	}
	var details strings.Builder
	details.WriteString(texts.DetailsAdded + "\n")
	for _, aa := range plan.AddedArtifacts {
		fmt.Fprintf(&details, "  %s ×%d\n", strings.TrimSuffix(aa.ID, "_artifact"), aa.Copies)
	}
	var notes []string
	for _, i := range plan.Issues {
		notes = append(notes, "  "+i.Message)
	}
	if len(notes) > 0 {
		details.WriteString("\n" + texts.DetailsNotes + "\n" + strings.Join(notes, "\n") + "\n")
	}
	fmt.Fprintf(&details, "\n"+texts.DetailsFile, job.Source, job.SourceSHA)
	p.Details = details.String()
	p.OnButton = func(id int, in Input) *Page {
		if id == IDBack {
			return back()
		}
		if job.NeedsReplaceConfirmation && !in.Checked {
			return Stay
		}
		return a.readyPage(job, in.Checked, account, func() *Page { return p })
	}
	return p
}

func (a *App) readyPage(job *install.Job, confirmReplace bool, account string, back func() *Page) *Page {
	content := func() string {
		return fmt.Sprintf(texts.ReadyContent, a.gameStatusLine(), texts.SteamCloudOff, a.Env.BackupDir)
	}
	return &Page{
		Icon: ShieldIcon, Instruction: texts.ReadyTitle, Content: content(), Live: content,
		Check:   texts.ReadyCheck,
		Buttons: []Button{{IDInstall, texts.BtnInstall}, {IDBack, texts.BtnBack}, {IDClose, texts.BtnClose}},
		Default: IDInstall,
		Enabled: func(id int, in Input) bool {
			return id != IDInstall || (in.Checked && a.gameState() == nil)
		},
		OnButton: func(id int, in Input) *Page {
			if id == IDBack {
				return back()
			}
			if !in.Checked {
				return Stay
			}
			return a.working(texts.WorkingInstall, func() *Page {
				res, err := install.Install(job, a.Env, confirmReplace)
				if err != nil {
					return a.errorPage(err, func() *Page { return a.home(account) })
				}
				return a.donePage(res.Snapshot, account)
			})
		},
	}
}

func (a *App) openButton(dir string) func() *Page {
	return func() *Page {
		if a.Open != nil {
			a.Open(dir)
		}
		return Stay
	}
}

func (a *App) donePage(snap *backup.Snapshot, account string) *Page {
	return &Page{
		Icon: InfoIcon, Instruction: texts.DoneTitle, Content: fmt.Sprintf(texts.DoneContent, snap.Name),
		Buttons: []Button{{IDCheck, texts.BtnCheck}, {IDOpenFolder, texts.BtnOpenFolder}, {IDClose, texts.BtnClose}},
		Default: IDCheck,
		OnButton: func(id int, _ Input) *Page {
			if id == IDOpenFolder {
				return a.openButton(snap.Dir)()
			}
			return a.verifyPage(snap.Name, account)
		},
	}
}

func (a *App) verifyPage(snapshot, account string) *Page {
	v, err := install.VerifyAfterPlaying(a.Env, snapshot)
	if err != nil {
		return a.errorPage(err, func() *Page { return a.home(account) })
	}
	p := &Page{Buttons: []Button{{IDCheckAgain, texts.BtnCheckAgain}, {IDStartOver, texts.BtnStartOver}, {IDClose, texts.BtnClose}}}
	switch v.Status {
	case install.StatusOK:
		p.Icon, p.Instruction = InfoIcon, texts.VerifyOKTitle
		p.Content = fmt.Sprintf(texts.VerifyOKContent, v.PlaytimeGainSecs/60, v.Owned)
		p.Default = IDClose
	case install.StatusNotPlayed:
		p.Icon, p.Instruction, p.Content = InfoIcon, texts.VerifyNotPlayedTitle, texts.VerifyNotPlayedBody
		p.Default = IDCheckAgain
	default:
		p.Icon, p.Instruction = ErrorIcon, texts.VerifyProblemTitle
		p.Content = fmt.Sprintf(texts.VerifyProblemBody, strings.Join(v.Messages, "\n"))
		p.Buttons = append([]Button{{IDRollback, texts.BtnRollback}}, p.Buttons...)
		p.Default = IDRollback
	}
	p.OnButton = func(id int, _ Input) *Page {
		switch id {
		case IDCheckAgain:
			return a.verifyPage(snapshot, account)
		case IDRollback:
			s, err := backup.Open(a.Env.BackupDir, snapshot)
			if err != nil {
				return a.errorPage(err, nil)
			}
			return a.restorePage(*s, account, func() *Page { return a.verifyPage(snapshot, account) })
		}
		return a.home(account)
	}
	return p
}

func reasonText(r string) string {
	switch r {
	case backup.ReasonBeforeRepair:
		return texts.ReasonBeforeRepair
	case backup.ReasonBeforeImport:
		return texts.ReasonBeforeImport
	case backup.ReasonBeforeRollback:
		return texts.ReasonBeforeRollback
	}
	return texts.ReasonManual
}

func snapshotLive(s backup.Snapshot) string {
	for _, f := range s.Manifest.Files {
		if f.Kind == discover.FullSave.String() && f.TimePlayedSecs != nil {
			return hours(*f.TimePlayedSecs)
		}
	}
	return texts.SnapshotNoLive
}

func (a *App) pickSnapshotPage(snaps []backup.Snapshot, account string) *Page {
	const max = 20
	if len(snaps) > max {
		snaps = snaps[:max]
	}
	p := &Page{Instruction: texts.PickSnapshotTitle, Content: texts.PickSnapshotContent,
		Buttons: []Button{{IDNext, texts.BtnNext}, {IDBack, texts.BtnBack}, {IDClose, texts.BtnClose}},
		Default: IDNext, DefaultRadio: radioSnapshot}
	for i, s := range snaps {
		label := fmt.Sprintf(texts.SnapshotRadio, s.Manifest.Created.Local().Format("2 Jan 2006, 15:04"), reasonText(s.Manifest.Reason), snapshotLive(s))
		p.Radios = append(p.Radios, Button{radioSnapshot + i, label})
	}
	p.OnButton = func(id int, in Input) *Page {
		if id == IDBack {
			return a.home(account)
		}
		i := in.Radio - radioSnapshot
		if i < 0 || i >= len(snaps) {
			return Stay
		}
		return a.restorePage(snaps[i], account, func() *Page { return p })
	}
	return p
}

func (a *App) restorePage(s backup.Snapshot, account string, back func() *Page) *Page {
	current := texts.SnapshotNoLive
	if rep, err := inspect.Scan(a.Root); err == nil {
		for _, acc := range rep.Accounts {
			if l := live(acc); acc.Account == account && l != nil && l.Report != nil {
				current = hours(l.Report.Stats.TimePlayedSecs)
			}
		}
	}
	content := func() string {
		return fmt.Sprintf(texts.RestoreContent, s.Manifest.Created.Local().Format("2 Jan 2006, 15:04"),
			reasonText(s.Manifest.Reason), current, snapshotLive(s), a.gameStatusLine())
	}
	return &Page{
		Icon: WarningIcon, Instruction: texts.RestoreTitle, Content: content(), Live: content,
		Check:   texts.RestoreCheck,
		Buttons: []Button{{IDRestore, texts.BtnRestore}, {IDBack, texts.BtnBack}, {IDClose, texts.BtnClose}},
		Default: IDBack,
		Enabled: func(id int, in Input) bool {
			return id != IDRestore || (in.Checked && a.gameState() == nil)
		},
		OnButton: func(id int, in Input) *Page {
			if id == IDBack {
				return back()
			}
			if !in.Checked {
				return Stay
			}
			return a.working(texts.WorkingRestore, func() *Page {
				safety, err := install.Rollback(a.Env, s.Name, "")
				if err != nil {
					return a.errorPage(err, func() *Page { return a.home(account) })
				}
				safetyName := "-"
				if safety != nil {
					safetyName = safety.Name
				}
				return &Page{Icon: InfoIcon, Instruction: texts.RestoreDoneTitle,
					Content: fmt.Sprintf(texts.RestoreDoneContent, s.Name, safetyName),
					Buttons: []Button{{IDOpenFolder, texts.BtnOpenFolder}, {IDStartOver, texts.BtnStartOver}, {IDClose, texts.BtnClose}},
					Default: IDClose,
					OnButton: func(id int, _ Input) *Page {
						if id == IDOpenFolder {
							return a.openButton(a.Env.BackupDir)()
						}
						return a.home(account)
					}}
			})
		},
	}
}
