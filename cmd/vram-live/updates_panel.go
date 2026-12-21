package main

import "github.com/willnewcombe/vram-live/internal/updater"

const (
	toggleUpdatesID  = 14
	checkUpdatesID   = 15
	installUpdatesID = 16
	updateReleasesID = 17
)

// Updates have their own status. No update outcome should change the GPU
// verdict, show the dashboard or stop a scan to make room for an install.
type updateView struct {
	Auto, Busy, Available, Ready, Failed, Blocked bool
	Version, Detail                               string
}

func (u updateView) badge() bool {
	return u.Ready || (u.Available && !u.Busy && !u.Failed)
}

func (u updateView) trayLabel() string {
	switch {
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
	p.box(20, 105, 484, 164, 14, background)
	p.dot(39, 128, 8, accent)
	p.text(57, 115, 251, 32, 18, 600, ink, left, u.heading())
	p.text(310, 115, 174, 32, 14, 600, accent, right, u.Version)
	p.text(39, 151, 446, 58, 14, 400, 0xcbd7e7, wrap, u.Detail)

	switch {
	case u.Ready && u.Auto:
		p.text(39, 211, 446, 41, 14, 600, ink, left, "Turn off Automatic updates to cancel this update.")
	case u.Ready:
		p.button(installUpdatesID, 38, 211, 153, "Cancel update", !u.Busy, false)
	default:
		p.button(checkUpdatesID, 38, 211, 153, "Check now", !u.Busy, false)
		if u.Available && !u.Auto && !u.Failed {
			p.button(installUpdatesID, 203, 211, 283, "Download for next launch", !u.Busy && !u.Blocked, false)
		}
	}

	p.box(20, 282, 484, 116, 12, card)
	p.text(38, 296, 355, 32, 16, 600, ink, left, "Automatic updates")
	// Turning Off stays accessible during an automatic network request.
	toggle, fg, bg := "Off", muted, soft
	if u.Auto || (!u.Blocked && !u.Busy) {
		p.target(toggleUpdatesID, 413, 294, 73, 37)
		if u.Auto {
			toggle, fg, bg = "On", canvas, blue
		} else if p.hover == toggleUpdatesID {
			bg = 0x304864
		}
	} else {
		fg, bg = dim, 0x152031
	}
	p.box(413, 294, 73, 37, 10, bg)
	p.text(413, 294, 73, 37, 14, 600, fg, centre, toggle)
	hint := "When on, VRAM Live checks GitHub at launch and every 24 hours. It downloads new betas and installs them when you exit."
	if u.Blocked {
		hint = "This copy cannot install updates. Choose Release notes to download a new beta from GitHub manually."
	}
	p.text(38, 338, 448, 57, 14, 400, muted, wrap, hint)

	p.box(20, 411, 484, 119, 12, card)
	p.text(38, 421, 448, 25, 15, 600, ink, left, "No forced restarts")
	p.text(38, 450, 448, 40, 14, 400, muted, wrap, "When you finish playing, exit from the tray and open VRAM Live again. X only hides the app.")
	p.text(38, 490, 448, 38, 13, 400, muted, wrap, "Betas are unsigned. VRAM Live checks GitHub’s SHA-256 hashes and sends no diagnostic data.")

	p.button(guideBack, 20, 546, 236, "Back to overview", true, false)
	p.button(updateReleasesID, 268, 546, 236, "Release notes", true, false)
}
