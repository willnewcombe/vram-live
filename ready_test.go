//go:build simulation

package main

import (
	"strings"
	"testing"
	"time"
)

func TestReadyNotice(t *testing.T) {
	for _, k := range []string{"held", "partial", "unverified", "weak", "failed", "hot", "sleep", "pause", "stop", "cancel", "silent"} {
		t.Run(k, func(t *testing.T) {
			now := time.Now()
			c, _ := fixture()
			c.dispatch("start", now)
			if k != "silent" {
				c.dispatch("notify-ready", now)
			}
			if k == "cancel" {
				c.dispatch("notify-ready", now)
			}
			c.task.news <- update{"device-ready", ""}
			c.task.news <- update{"scan", "Round 1"}
			c.dispatch("tick", now)
			if !c.deviceReady {
				t.Fatal("no preflight")
			}
			// The scan can post a completed pair before reporting the final status.
			c.task.news <- update{"stats", `{"Round":2,"Pairs":1,"HeldMiB":2048,"Sweep":68,"CoreC":68}`}
			c.dispatch("tick", now)
			if c.notice != "" {
				t.Fatal("premature notification")
			}
			switch k {
			case "sleep", "pause", "stop":
				c.dispatch(k, now)
			case "cancel", "silent":
				c.task.news <- update{"held", "verified"}
			case "hot":
				c.task.news <- update{"stats", `{"Round":2,"Pairs":1,"HeldMiB":2048,"CoreC":79}`}
				c.task.news <- update{"held", "verified"}
			default:
				c.task.news <- update{k, "result"}
			}
			c.dispatch("tick", now)
			expect := k == "held" || k == "partial"
			if strings.Contains(c.notice, "try gaming") != expect || c.readyRequested {
				t.Fatalf("state %s, notice %q, pending %v", k, c.notice, c.readyRequested)
			}
			c.notice = ""
			c.dispatch("tick", now)
			if c.notice != "" {
				t.Fatal("duplicate")
			}
		})
	}
}
func TestStartupRejectsUnreadyWorker(t *testing.T) {
	now := time.Now()
	c, _ := fixture()
	c.dispatch("start", now)
	old := c.task
	old.news <- update{"device-ready", "not ready"}
	old.news <- update{"failed", "Unsupported GPU"}
	old.news <- update{"device-ready", ""}
	c.dispatch("tick", now)
	if c.deviceReady || c.status.code != "failed" {
		t.Fatal("failed GPU could enable sign-in")
	}
}
