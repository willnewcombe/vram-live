package main

import "github.com/willnewcombe/vram-live/internal/updater"

const (
	toggleUpdatesID  = 14
	checkUpdatesID   = 15
	installUpdatesID = 16
	updateReleasesID = 17
	restartUpdatesID = 18
)

// Update checks and downloads leave the GPU verdict and worker alone.
// Only the explicit restart action can end a scan or hold from this panel.
type updateView struct {
	Auto, Busy, Available, Ready, Failed, Blocked bool
	RestartBlocked, Restarting                    bool
	Version, Detail                               string
}

func (u updateView) canRestart() bool {
	return u.Ready && u.Version != "" && !u.Busy && !u.Failed && !u.Blocked && !u.RestartBlocked && !u.Restarting
}

func (u updateView) badge() bool {
	return !u.Restarting && (u.Ready || (u.Available && !u.Busy && !u.Failed))
}

func (u updateView) trayLabel() string {
	switch {
	case u.Restarting:
		return "Updates · Restarting VRAM Live"
	case u.Ready:
		return "Updates · Ready for next launch"
	case u.badge():
		return "Updates · New version available"
	default:
		return "Updates"
	}
}

func (u updateView) heading() string {
	switch {
	case u.Restarting:
		return "Restarting VRAM Live"
	case u.Ready:
		return "Ready for next launch"
	case u.Busy && u.Version != "":
		return "Downloading update"
	case u.Busy:
		return "Checking for updates"
	case u.Failed:
		return "Update problem"
	case u.Available:
		return "New version available"
	default:
		return "Update status"
	}
}

func (p *panel) updates(u updateView) {
	p.text(21, 66, 198, 32, 19, 600, ink, left, "App updates")
	p.text(222, 66, 280, 32, 13, 500, muted, right, "Installed    "+updater.CurrentTag)

	accent, background := blue, 0x132941
	if u.Failed {
		accent, background = amber, 0x2a2526
	}
	// A verified download gets a separate action row below the old
	// Download button. A double-click must never restart the app.
	extra := 0
	if u.Ready {
		extra = 41
	}
	p.box(20, 105, 484, 164+extra, 14, background)
	p.dot(39, 128, 8, accent)
	p.text(57, 115, 251, 32, 18, 600, ink, left, u.heading())
	p.text(310, 115, 174, 32, 14, 600, accent, right, u.Version)
	p.text(39, 151, 446, 58, 14, 400, 0xcbd7e7, wrap, u.Detail)

	if u.Ready {
		p.text(39, 209, 446, 40, 14, 400, 0xcbd7e7, wrap, "Only VRAM Live restarts. A fresh scan starts when the GPU is idle.")
		p.button(restartUpdatesID, 38, 252, 218, "Update and restart", u.canRestart(), true)
		if !u.Auto {
			p.button(installUpdatesID, 268, 252, 218, "Cancel update", !u.Busy && !u.Restarting, false)
		} else if !u.Restarting {
			p.text(268, 252, 218, 41, 14, 600, ink, wrap, "Turn off Automatic updates to cancel this update.")
		}
	} else {
		p.button(checkUpdatesID, 38, 211, 153, "Check now", !u.Busy, false)
		if u.Available && !u.Auto && !u.Failed {
			p.button(installUpdatesID, 203, 211, 283, "Download for next launch", !u.Busy && !u.Blocked, false)
		}
	}

	p.automaticUpdates(u, 282+extra)
	p.box(20, 411+extra, 484, 119-extra, 12, card)
	switch {
	case !u.Ready:
		p.text(38, 421, 448, 25, 15, 600, ink, left, "No forced restarts")
		p.text(38, 450, 448, 40, 14, 400, muted, wrap, "After a download, choose Update and restart or exit from the tray to install for next time. X only hides the app.")
	case u.Restarting:
		p.text(38, 458, 448, 26, 14, 600, ink, left, "Keep games closed until the new scan finishes.")
	case u.RestartBlocked:
		p.text(38, 458, 448, 26, 14, 600, amber, left, "Close games and full-screen apps to enable restart.")
	case !u.Blocked:
		p.text(38, 458, 448, 26, 14, 600, ink, left, "Or exit from the tray to install without reopening the app.")
	}
	p.text(38, 490, 448, 38, 13, 400, muted, wrap, "This build is unsigned. VRAM Live checks GitHub’s SHA-256 hashes and sends no diagnostic data.")

	p.button(guideBack, 20, 546, 236, "Back to overview", true, false)
	p.button(updateReleasesID, 268, 546, 236, "Release notes", true, false)
}

func (p *panel) automaticUpdates(u updateView, y int) {
	p.box(20, y, 484, 116, 12, card)
	p.text(38, y+14, 355, 32, 16, 600, ink, left, "Automatic updates")
	// Turning Off stays accessible during an automatic network request.
	toggle, fg, bg := "Off", muted, soft
	if u.Auto {
		toggle = "On"
	}
	if !u.Restarting && (u.Auto || (!u.Blocked && !u.Busy)) {
		p.target(toggleUpdatesID, 413, y+12, 73, 37)
		if u.Auto {
			fg, bg = canvas, blue
		} else if p.hover == toggleUpdatesID {
			bg = 0x304864
		}
	} else {
		fg, bg = dim, 0x152031
	}
	p.box(413, y+12, 73, 37, 10, bg)
	p.text(413, y+12, 73, 37, 14, 600, fg, centre, toggle)
	hint := "When on, VRAM Live checks GitHub at launch and every 24 hours. It downloads new versions and installs them when you exit."
	if u.Blocked {
		hint = "This copy cannot install updates. Choose Release notes to download a new version from GitHub manually."
	}
	p.text(38, y+56, 448, 57, 14, 400, muted, wrap, hint)
}
