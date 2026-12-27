// Package desktop checks for foreground activity before GPU scans.
package desktop

// Reason is an allowlisted, non-identifying explanation. No window names,
// handles or process details leave the foreground check.
type Reason string

const (
	Clear        Reason = ""
	Busy         Reason = "Windows reports a busy desktop"
	Unavailable  Reason = "Desktop unavailable"
	FullScreen   Reason = "Full-screen activity"
	Presentation Reason = "Presentation in progress"
	Switch       Reason = "Foreground window changed"
	Unknown      Reason = "Desktop check unavailable"
)

func (r Reason) ValidBlock() bool {
	switch r {
	case Busy, Unavailable, FullScreen, Presentation, Switch, Unknown:
		return true
	}
	return false
}

func GameBusy() bool { return Activity() != Clear }

// QUERY_USER_NOTIFICATION_STATE is a hint. Even when Windows allows a
// notification, a borderless game may occupy the whole foreground monitor.
func shellActivity(state uint32) Reason {
	switch state {
	case 1: // QUNS_NOT_PRESENT
		return Unavailable
	case 2: // QUNS_BUSY
		return Busy
	case 3: // QUNS_RUNNING_D3D_FULL_SCREEN
		return FullScreen
	case 4: // QUNS_PRESENTATION_MODE
		return Presentation
	case 5, 6, 7: // QUNS_ACCEPTS_NOTIFICATIONS, QUNS_QUIET_TIME, QUNS_APP
		return Clear
	default:
		return Unknown
	}
}

type activityRect struct{ Left, Top, Right, Bottom int32 }

// Compare the client area with the whole monitor, including its taskbar.
// A maximised window's invisible resize borders can extend off screen.
func screenActivity(client, monitor activityRect) Reason {
	if client.Right <= client.Left || client.Bottom <= client.Top ||
		monitor.Right <= monitor.Left || monitor.Bottom <= monitor.Top {
		return Unknown // transient or invalid measurement
	}
	// Allow one pixel for borderless windows and scaling round-off.
	if client.Left <= monitor.Left+1 && client.Top <= monitor.Top+1 &&
		client.Right >= monitor.Right-1 && client.Bottom >= monitor.Bottom-1 {
		return FullScreen
	}
	return Clear
}

// LASTINPUTINFO has a 32-bit millisecond timestamp. Unsigned subtraction
// handles rollover. Reject implausible ages such as a tick in the near future.
func idleForMinute(now uint64, last uint32) bool {
	age := uint32(now) - last
	return age >= 60_000 && age < 1<<31 && uint64(age) <= now
}
