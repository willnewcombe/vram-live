package main

import (
	"strings"
	"time"
)

// Only direct selection of the tray icon opens the dashboard.
// NIN_BALLOONUSERCLICK (0x405), timeout and dismissal are deliberately inert.
func openFromTray(v4 bool, code uint16) bool {
	if v4 {
		return code == 0x400 || code == 0x401
	}
	return code == 0x202
}

// A manual preview lets the user switch to another window before delivery.
// It shares the ordinary tray path. A real warning always takes precedence.
const previewDelay = 10 * time.Second
const previewText = "Test notification only. Real alerts use this same silent notification."

func (c *controller) preview(now time.Time) {
	if c.previewAt.IsZero() {
		return
	}
	if c.asleep || c.stopped || c.notice != "" || now.Sub(c.previewAt) > 3*time.Second {
		c.previewAt = time.Time{}
		return
	}
	if !now.Before(c.previewAt) {
		c.previewAt = time.Time{}
		c.notice = previewText
	}
}

// A one-shot request belongs to this scan. Cancellation, sleep or a warning
// must not produce a surprise success notification in a later session.
func (c *controller) canRequestReady() bool {
	if c.stats.ScanOnly || c.stopped || c.asleep || c.paused || c.hot || c.cooling {
		return false
	}
	switch c.status.code {
	case "wait", "queued":
		return true
	case "scan":
		return !expandedHold(c.stats) && c.stats.Round <= 2 && !strings.HasPrefix(c.status.detail, "Extended") && !strings.HasPrefix(c.status.detail, "Preparing the extended")
	}
	return false
}

func (c *controller) finishReadyRequest() {
	if !c.readyRequested || c.canRequestReady() {
		return
	}
	c.readyRequested = false
	if c.stopped || c.asleep || c.paused || c.hot || c.cooling || c.notice != "" || c.flagged || c.stats.Pairs < 1 {
		return
	}
	switch c.display(false, false).visualCode() {
	case "learned":
		c.notice = "Learned hold active. Try gaming cautiously. Stop if you see glitches."
	case "partial":
		c.notice = "Hold active. Partial match. You can try gaming cautiously. Stop if you see glitches."
	case "held":
		c.notice = "Hold active. Both patterns matched. You can try gaming cautiously. Stop if you see glitches."
	}
}
