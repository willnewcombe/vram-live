// Package desktop checks for foreground activity before GPU scans.
package desktop

// QUERY_USER_NOTIFICATION_STATE is a hint. Even when Windows allows a
// notification, a borderless game may occupy the whole foreground monitor.
func shellBusy(state uint32) bool {
	switch state {
	case 5, 6, 7: // QUNS_ACCEPTS_NOTIFICATIONS, QUNS_QUIET_TIME, QUNS_APP
		return false
	default:
		// Defer for a locked or absent session, full-screen activity,
		// exclusive Direct3D, presentations and unknown states.
		return true
	}
}

type activityRect struct{ Left, Top, Right, Bottom int32 }

// Compare the client area with the whole monitor, including its taskbar.
// A maximised window's invisible resize borders can extend off screen.
func screenBusy(client, monitor activityRect) bool {
	if client.Right <= client.Left || client.Bottom <= client.Top ||
		monitor.Right <= monitor.Left || monitor.Bottom <= monitor.Top {
		return true // transient or invalid measurement
	}
	// Allow one pixel for borderless windows and scaling round-off.
	return client.Left <= monitor.Left+1 && client.Top <= monitor.Top+1 &&
		client.Right >= monitor.Right-1 && client.Bottom >= monitor.Bottom-1
}

// LASTINPUTINFO has a 32-bit millisecond timestamp. Unsigned subtraction
// handles rollover. Reject implausible ages such as a tick in the near future.
func idleForMinute(now uint64, last uint32) bool {
	age := uint32(now) - last
	return age >= 60_000 && age < 1<<31 && uint64(age) <= now
}
