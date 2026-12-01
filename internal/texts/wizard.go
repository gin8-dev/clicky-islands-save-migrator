package texts

// Wizard text. Format strings use fmt verbs; keep their order when translating.

const (
	WindowTitle = "Clicky Islands Save Migrator"
	Footer      = `Unofficial fan-made tool, not affiliated with Karrot Games. <a href="help">Help and source code</a>`

	BtnNext        = "Next"
	BtnBack        = "Back"
	BtnClose       = "Close"
	BtnInstall     = "Install"
	BtnRestore     = "Restore"
	BtnCheck       = "Check after playing"
	BtnCheckAgain  = "Check again"
	BtnOpenFolder  = "Open snapshot folder"
	BtnRollback    = "Undo (restore snapshot)"
	BtnStartOver   = "Start over"
	DetailsShow    = "Show details"
	DetailsHide    = "Hide details"
	WelcomeTitle   = "Bring your demo progress into the full game"
	WelcomeContent = `This tool fixes a problem with demo saves in Clicky Islands: after moving a demo save to the full game, fossils only ever give the demo's 10 artifacts, and the other 35 can never be found.

It can:
•  repair a full-game save that started in the demo,
•  import an untouched demo save into the full game,
•  check the result after playing, and undo any change.

Before changing anything, it stores a complete snapshot of your save folders in your Documents folder. It never awards achievements and never uses the internet.`

	ScanTitle         = "What would you like to do?"
	AccountTitle      = "Choose your Steam account"
	AccountContent    = "Saves from more than one Steam account were found."
	AccountRadio      = "Account …%s (%s)"
	NoSavesTitle      = "No Clicky Islands saves found"
	NoSavesContent    = "No save folders were found in:\n%s\n\nStart the full game (or the demo) once, quit it, and try again."
	LiveLine          = "Full-game save: %s played, %d of %d artifacts owned."
	LiveRepairNeeded  = "It needs the repair: %d artifacts can never be found."
	LiveNoRepair      = "No repair needed."
	LiveBlocked       = "This tool cannot safely change it (details on the next page)."
	LiveUnreadable    = "Full-game save: cannot be read (%s)."
	NoLiveSave        = "Full-game save: none yet."
	DemoLine          = "Demo save: %s played, %d artifacts owned."
	DemoAlreadyUsed   = "Demo save: already changed by the full game; it cannot be imported."
	NoDemoSave        = "Demo save: none."
	SnapshotsLine     = "Snapshots made by this tool: %d."
	NothingToDo       = "There is nothing to do. Your saves are fine."
	RadioRepair       = "Repair my full-game save"
	RadioImport       = "Import my demo save into the full game (experimental)"
	RadioImportOver   = "Import my demo save into the full game (experimental; replaces the current full-game save)"
	RadioVerify       = "Check my save after playing"
	RadioRollback     = "Restore a snapshot (undo a change)"
	StaleWarning      = "Warning: %s has more playtime than your full-game save. Your full-game save may have been rolled back (for example by Steam Cloud)."
	SnapshotListError = "Snapshots could not be listed: %s"

	RepairTitle   = "Your save needs the artifact repair"
	RepairContent = `%d of the full game's %d artifacts can never be found in your save, because your artifact pool only holds demo artifacts.

The repair adds the missing artifacts to the pool (%d → %d entries), with the same chances as in a new full game. Your owned artifacts, perks, islands and all other progress stay exactly as they are.`
	ImportTitle   = "Import your demo save"
	ImportContent = `Your demo save becomes your full-game save, with the missing full-game artifacts added to its artifact pool (%d → %d entries). Your demo save itself is not changed.

Importing directly is new and experimental: it does the same as copying the demo save by hand and then repairing it, but it has not been tested in the game as much as the repair. Check your progress in the game afterwards; you can always restore the snapshot.

The full game removes the demo-only achievements and adds its own as you play.`
	ImportReplace      = "You already have a full-game save. Importing replaces it:\n\nCurrent full-game save:  %s\nDemo save:  %s\n\nThe current full-game save is stored in a snapshot first, so you can switch back."
	ImportReplaceCheck = "Replace my current full-game save with the demo save"
	StatsLine          = "%s played, %d islands, %d artifacts, %d perks"
	DetailsAdded       = "Artifacts added to the pool (copies):"
	DetailsNotes       = "Notes:"
	DetailsFile        = "File: %s\nSHA-256: %s"
	NoChangeTitle      = "No repair needed"
	NoChangeContent    = "Every artifact in this save is either owned or can still be found. Nothing needs to change."
	BlockedTitle       = "This save cannot be changed safely"
	BlockedContent     = "The save contains something this tool does not understand, so it will not change it. This usually means the game was updated. Please check for a newer version of this tool."
	StaleTitle         = "Your full-game save may be older than its backups"
	StaleContent       = "%s has more playtime than your current full-game save. Your save may have been rolled back, for example by Steam Cloud.\n\nTo avoid building on an older save, the repair is not offered. Start the game and check your progress; if it is older than expected, see Help."

	ReadyTitle    = "Before installing"
	ReadyContent  = "1.  Close Clicky Islands.\n      %s\n\n2.  %s\n\nA snapshot of your save folders is stored in:\n%s"
	GameRunning   = "Status: Clicky Islands is still running."
	GameClosed    = "Status: Clicky Islands is closed."
	GameUnknown   = "Status: cannot check whether the game is running (%s)."
	ReadyCheck    = "I have closed the game and turned off Steam Cloud for Clicky Islands"
	SteamCloudOff = `Turn off Steam Cloud for Clicky Islands: in Steam, right-click Clicky Islands, choose Properties > General, and turn off "Keep game saves in the Steam Cloud". Keep it off until you have checked the result.`

	WorkingTitle   = "Working…"
	WorkingInstall = "Taking a snapshot, checking that nothing changed, installing and verifying. This takes a few seconds."
	WorkingRestore = "Taking a snapshot of the current state, then restoring and verifying."

	DoneTitle   = "Installed and verified"
	DoneContent = `Your new save is in place. A snapshot of your previous saves was stored as:
%s

Next:
1.  Start Clicky Islands and check that your playtime, artifacts and perks are as before. Open a few fossils: new artifacts should appear over time.
2.  Quit the game and click "Check after playing".
3.  When the check passes, turn Steam Cloud back on. If Steam reports a conflict, keep the local save.`

	VerifyOKTitle         = "Check passed"
	VerifyOKContent       = "The repair is in place and the game has continued from it (%.0f minutes played since, %d artifacts owned).\n\nYou can now turn Steam Cloud back on. If Steam reports a save conflict, keep the local save (the one on this computer)."
	VerifyNotPlayedTitle  = "Not played yet"
	VerifyNotPlayedBody   = "The game has not saved since the install. Start Clicky Islands, play a minute, quit, then check again."
	VerifyProblemTitle    = "Something is wrong"
	VerifyProblemBody     = "%s\n\nKeep Steam Cloud turned off. You can undo the install by restoring the snapshot."
	NoInstallToCheckTitle = "Nothing to check"

	PickSnapshotTitle   = "Choose a snapshot to restore"
	PickSnapshotContent = "Snapshots are listed newest first. Restoring makes your full-game save folders exactly as they were when the snapshot was taken. Your demo save is never changed."
	SnapshotRadio       = "%s  ·  %s  ·  full-game save %s"
	SnapshotNoLive      = "no full-game save"
	RestoreTitle        = "Restore snapshot?"
	RestoreContent      = "Your full-game saves will be replaced by the snapshot from %s (%s).\nCurrent full-game save: %s\nIn the snapshot: %s\n\nThe current state is stored in a new snapshot first, so you can switch back.\n\n%s"
	RestoreCheck        = "I have closed the game and want to restore this snapshot"
	RestoreDoneTitle    = "Snapshot restored"
	RestoreDoneContent  = "Your full-game save folders are as they were in snapshot %s.\n\nThe state before restoring is stored in snapshot %s, so you can switch back the same way."

	ErrorTitle         = "Something went wrong"
	ErrorGameRunning   = "Clicky Islands is running. Close the game completely and try again. Nothing was changed."
	ErrorSourceChanged = "Your save changed after it was checked (was the game running?). Nothing was changed. Start over to check it again."
	ErrorReverted      = "The new save could not be verified after writing, so your previous save was put back. Nothing was lost."
	ErrorGeneric       = "The operation did not complete. Details are below."

	ReasonManual         = "manual"
	ReasonBeforeRepair   = "before repair"
	ReasonBeforeImport   = "before demo import"
	ReasonBeforeRollback = "before restore"
)
