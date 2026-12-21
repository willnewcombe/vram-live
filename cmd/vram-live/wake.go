package main

import "time"

// Missing means on. A read error or an unfamiliar value must not override
// an opt-out. Never write anything until the user changes the switch.
type wakePreference struct {
	saved       string
	unavailable bool
}

func loadWake(saved string, err error) wakePreference {
	return wakePreference{saved: saved, unavailable: err != nil || saved != "" && saved != "on" && saved != "off"}
}

func (p wakePreference) enabled() bool {
	return !p.unavailable && p.saved != "off"
}

func (p *wakePreference) toggle(save func(string, string) error) bool {
	next := "on"
	if p.enabled() {
		next = "off"
	}
	if p.unavailable || save(p.saved, next) != nil {
		p.unavailable = true
		return false
	}
	p.saved = next
	return true
}

// The controller already deduplicates power broadcasts and handles a
// missing resume event. Arm only when that controller queues a wake scan.
// Remember a consumed wake even after dismissing the dashboard.
type wakeDashboard struct {
	seen           time.Time
	pending, clear bool
}

func (w *wakeDashboard) cancel() {
	w.pending, w.clear = false, false
}

func (w *wakeDashboard) observe(generation time.Time, d displayState) {
	if !generation.Equal(w.seen) {
		*w = wakeDashboard{seen: generation, pending: !generation.IsZero() &&
			(d.Status.code == "queued" || d.Status.code == "cooling")}
	}
	if !d.ShowOnWake || d.WakeUnavailable || d.scanOnly() || d.Updates.Restarting {
		w.cancel()
		return
	}
	switch d.Status.code {
	case "queued", "cooling", "wait", "scan":
	default:
		w.cancel()
	}
}

// Let the desktop settle across two consecutive timer polls. Never check
// the foreground for this feature on startup or while no wake is pending.
func (w *wakeDashboard) poll(clear func() bool) bool {
	if !w.pending {
		return false
	}
	if !clear() {
		w.clear = false
		return false
	}
	if !w.clear {
		w.clear = true
		return false
	}
	w.cancel()
	return true
}
