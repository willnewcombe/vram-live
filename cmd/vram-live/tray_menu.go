package main

const (
	dashboardID       = 7
	journalID         = 31
	disablePreviousID = 11
)

type trayItem struct {
	ID                int
	Text              string
	Disabled, Checked bool
}

// Only the hold profile can create or migrate a sign-in entry. Wait for
// positive device identification before enabling any startup commands.
func (c *controller) holdProfile() bool {
	return !c.learning() && c.stats.Model == "RTX 3090 Ti" && !c.stats.ScanOnly &&
		c.status.code != "clear" && c.status.code != "faults"
}

// The menu displayed by Windows can outlive a telemetry update. The command
// handler also checks these capabilities before acting on the selected item.
func (c *controller) menuItems(d displayState, registered bool) []trayItem {
	action, exit := "Pause scan", "Exit VRAM Live"
	if c.holdProfile() || c.learning() {
		action, exit = "Pause and release memory", "Exit and release memory"
	}
	if d.paused() {
		action = "Resume and scan"
	}
	items := []trayItem{
		{ID: dashboardID, Text: "Open dashboard"},
		{Text: d.caption(), Disabled: true},
		{Text: d.tipDetail(), Disabled: true},
	}
	if d.LastStop != "" {
		items = append(items, trayItem{Text: d.LastStop, Disabled: true})
	}
	items = append(items, trayItem{},
		trayItem{ID: 1, Text: action, Disabled: !d.CanPause},
		trayItem{ID: 2, Text: "Rescan when idle", Disabled: !d.CanRescan},
	)
	if d.CanLearn {
		items = append(items, trayItem{ID: learnID, Text: "Learn & hold"})
	}
	if c.learning() {
		items = append(items, trayItem{ID: returnDefaultID, Text: returnLabel(c.learnCard.Model), Disabled: c.asleep})
	}
	if c.holdProfile() {
		items = append(items, trayItem{ID: 6, Text: "Run 60-minute check on this hold", Disabled: !d.CanCheck})
	}
	items = append(items, trayItem{},
		trayItem{ID: 8, Text: "Open latest report", Disabled: !d.Report},
		trayItem{ID: journalID, Text: "Open game journal"},
		trayItem{ID: 3, Text: "Open results folder"},
	)
	if c.holdProfile() {
		items = append(items, trayItem{ID: 4, Text: "Start at Windows sign-in", Checked: d.SignIn})
	}
	if c.holdProfile() || c.learning() {
		items = append(items, trayItem{ID: 10, Text: "Notify when ready", Checked: c.readyRequested, Disabled: !c.canRequestReady()})
	} else if d.scanOnly() && registered {
		items = append(items, trayItem{ID: disablePreviousID, Text: "Turn off previous sign-in"})
	}
	return append(items,
		trayItem{ID: 9, Text: "Test silent notification in 10 seconds", Disabled: !c.previewAt.IsZero()},
		trayItem{ID: 5, Text: "Status guide"},
		trayItem{ID: tabUpdates, Text: d.Updates.trayLabel()}, trayItem{},
		trayItem{ID: 99, Text: exit},
	)
}
