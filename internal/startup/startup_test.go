//go:build simulation

package startup

import (
	"errors"
	"maps"
	"strings"
	"testing"
	"unicode/utf16"
)

const (
	startupPath = `C:\Apps\Test Build\` + currentFile
	movedPath   = `D:\Applications\Memory\` + currentFile
	priorLogin  = `"D:\Old Folder\VRAM-Live33.exe" --login`
)

// Model both the Run values and the app preference without touching Windows.
// The hook simulates another writer racing the validated snapshot.
type startupStore struct {
	values      map[string]string
	writes      int
	unreadable  string
	beforeWrite func(string) error
}

func (m *startupStore) read(name string) (string, error) {
	if m.unreadable == name {
		return "", errSettings
	}
	return m.values[name], nil
}
func (m *startupStore) replace(name, expected, next string) error {
	m.writes++
	if m.beforeWrite != nil {
		if e := m.beforeWrite(name); e != nil {
			return e
		}
	}
	if m.values[name] != expected {
		return errChanged
	}
	if next == "" {
		delete(m.values, name)
	} else {
		m.values[name] = next
	}
	return nil
}

func TestStartupDefaultAfterChecks(t *testing.T) {
	m := &startupStore{values: map[string]string{}}
	if _, ok := loadLogin(m, startupPath, nil, true); ok {
		t.Fatal("unregistered login accepted")
	}
	c, ok := loadLogin(m, startupPath, nil, false)
	if !ok || !c.pending || !c.on {
		t.Fatal("first manual launch should default to pending On")
	}
	for _, s := range []string{"wait", "failed", "paused", "sleep"} {
		if e := c.AfterCheck(s == "paused" || s == "sleep", s); e != nil || m.writes != 0 {
			t.Fatal("premature registration", s, e)
		}
	}
	if e := c.AfterCheck(true, "wait"); e != nil {
		t.Fatal(e)
	}
	if !c.on || c.pending || m.values[freshSlot] != `"`+startupPath+`" --login` || m.values[choiceField] != "on|"+freshSlot {
		t.Fatal("first registration", m.values)
	}
	n := m.writes
	for _, login := range []bool{true, false} {
		again, ok := loadLogin(m, startupPath, nil, login)
		if !ok || again.pending || !again.on || again.AfterCheck(true, "scan") != nil || m.writes != n {
			t.Fatal("rewrote existing registration", login)
		}
	}
}
func TestStartupUpgradeInPlace(t *testing.T) {
	for _, v := range []string{"3", "31", "32", "33"} {
		slot := "VRAMLive" + v
		t.Run(slot, func(t *testing.T) {
			old := `"C:\Old App\VRAM-Live` + v + `.exe" --login`
			m := &startupStore{values: map[string]string{slot: old, "Unrelated": "preserve"}}
			if _, ok := loadLogin(m, startupPath, nil, true); ok || m.writes != 0 {
				t.Fatal("stale login migrated")
			}
			c, ok := loadLogin(m, startupPath, nil, false)
			if !ok || !c.pending || c.AfterCheck(true, "scan") != nil {
				t.Fatal(c.hint)
			}
			want := map[string]string{slot: loginCommand(startupPath), choiceField: "on|" + slot, "Unrelated": "preserve"}
			if !maps.Equal(m.values, want) {
				t.Fatal("expected replacement in the original slot", m.values)
			}
			c, ok = loadLogin(m, startupPath, nil, true)
			if !ok || !c.on || c.pending {
				t.Fatal("migrated value was rejected at sign-in")
			}
			moved, ok := loadLogin(m, movedPath, nil, false)
			if !ok || !moved.pending || moved.AfterCheck(true, "wait") != nil || m.values[slot] != loginCommand(movedPath) {
				t.Fatal("manual launch did not follow move")
			}
			if _, ok := loadLogin(m, startupPath, nil, true); ok {
				t.Fatal("old queued login accepted")
			}
			if e := moved.Toggle(true); e != nil || moved.on || m.values[choiceField] != "off|"+slot || m.values[slot] != "" {
				t.Fatal("unable to switch off", e)
			}
			c, ok = loadLogin(m, startupPath, nil, false)
			if !ok || c.on || c.pending || c.AfterCheck(true, "wait") != nil || m.values[slot] != "" {
				t.Fatal("forgot manual Off")
			}
			if e := c.Toggle(true); e != nil || !maps.Equal(m.values, want) {
				t.Fatal("lost slot when switching back on", e)
			}
		})
	}
}
func TestStartupCancelAndReenableBeforeReady(t *testing.T) {
	m := &startupStore{values: map[string]string{}}
	c, _ := loadLogin(m, startupPath, nil, false)
	if e := c.Toggle(false); e != nil || c.pending || c.on || c.AfterCheck(true, "wait") != nil || m.values[freshSlot] != "" {
		t.Fatal("Off before preflight ignored", e)
	}
	c, _ = loadLogin(m, startupPath, nil, false)
	if e := c.Toggle(false); e != nil || !c.pending || !c.on || m.values[freshSlot] != "" {
		t.Fatal("On skipped preflight", e)
	}
	if e := c.AfterCheck(true, "wait"); e != nil || m.values[freshSlot] != loginCommand(startupPath) {
		t.Fatal(e)
	}
}
func TestStartupExternalRemoval(t *testing.T) {
	m := &startupStore{values: map[string]string{choiceField: "on|VRAMLive33"}}
	c, ok := loadLogin(m, startupPath, nil, false)
	if !ok || c.on || c.pending || c.AfterCheck(true, "wait") != nil || m.writes != 0 {
		t.Fatal("restored an externally removed registration")
	}
	if e := c.Toggle(true); e != nil || m.values["VRAMLive33"] != loginCommand(startupPath) {
		t.Fatal("manual re-enable failed", e)
	}
}
func TestStartupRejectConflict(t *testing.T) {
	for name, values := range map[string]map[string]string{
		"two registrations":     {"VRAMLive33": priorLogin, freshSlot: loginCommand(startupPath)},
		"wrong version":         {"VRAMLive32": priorLogin},
		"foreign command":       {"VRAMLive33": `"D:\Tools\Other.exe" --login`},
		"arguments":             {"VRAMLive33": priorLogin + " --extra"},
		"nul":                   {"VRAMLive33": priorLogin + "\x00"},
		"unquoted":              {"VRAMLive33": strings.ReplaceAll(priorLogin, `"`, "")},
		"invalid preference":    {choiceField: "off|Unrelated"},
		"malformed preference":  {choiceField: "yes|VRAMLive"},
		"mismatched preference": {choiceField: "on|VRAMLive", "VRAMLive33": priorLogin},
		"off with registration": {choiceField: "off|VRAMLive33", "VRAMLive33": priorLogin},
	} {
		t.Run(name, func(t *testing.T) {
			m := &startupStore{values: values}
			c, ok := loadLogin(m, startupPath, nil, false)
			if !ok || c.blocked == nil || c.Toggle(true) == nil || c.pending {
				t.Fatal("conflict not surfaced")
			}
			if _, ok := loadLogin(m, startupPath, nil, true); ok || m.writes != 0 {
				t.Fatal("conflict was modified or launched")
			}
		})
	}
}
func TestStartupFailureAndRace(t *testing.T) {
	denied := errors.New("write denied")
	for _, field := range []string{"VRAMLive33", choiceField} {
		m := &startupStore{values: map[string]string{"VRAMLive33": priorLogin}}
		m.unreadable = field
		if c, ok := loadLogin(m, startupPath, nil, false); !ok || c.blocked == nil || m.writes != 0 {
			t.Fatal("read failure ignored", field)
		}
		m.unreadable = ""
		m.beforeWrite = func(k string) error {
			if k == field {
				return denied
			}
			return nil
		}
		c, _ := loadLogin(m, startupPath, nil, false)
		if c.AfterCheck(true, "wait") == nil || c.blocked == nil || c.on || m.values["VRAMLive33"] != priorLogin || m.values[choiceField] != "" {
			t.Fatal("write failure lost original value", field)
		}
	}
	for _, stage := range []string{"snapshot", "replace", "rollback", "readback"} {
		t.Run(stage, func(t *testing.T) {
			m := &startupStore{values: map[string]string{"VRAMLive33": priorLogin}}
			c, _ := loadLogin(m, startupPath, nil, false)
			if stage == "snapshot" {
				m.values["VRAMLive33"] = "external"
			}
			m.beforeWrite = func(k string) error {
				if stage == "replace" || k == choiceField && (stage == "rollback" || stage == "readback") {
					m.values["VRAMLive33"] = "external"
				}
				if stage == "rollback" && k == choiceField {
					return denied
				}
				return nil
			}
			if c.AfterCheck(true, "wait") == nil || m.values["VRAMLive33"] != "external" || c.on || c.blocked == nil {
				t.Fatal("external change missed or overwritten", m.values)
			}
		})
	}
}
func TestStartupPaths(t *testing.T) {
	check := func(p string, fixed bool) error { return signInPath(p, fixed, `C:\TEMP\`) }
	for _, p := range []string{startupPath, `C:\Temp files\` + currentFile, `C:\Données\ユニコード\` + currentFile} {
		if e := check(p, true); e != nil {
			t.Error(p, e)
		}
	}
	for _, p := range []string{`c:\Temp\Extracted\` + currentFile, `C:\Apps\renamed.exe`, `\\share\path\` + currentFile, `C:\dir\..\` + currentFile, `C:\dir \fil\` + currentFile, `C:\bad"dir\` + currentFile, "C:\\bad\xff\\" + currentFile, "C:\\bad\n\\" + currentFile, currentFile} {
		if check(p, true) == nil {
			t.Error("accepted invalid registration path", p)
		}
	}
	if check(startupPath, false) == nil {
		t.Fatal("removable location")
	}
	prefix, suffix := `C:\`, `\`+currentFile
	room := 259 - len(loginCommand(prefix+suffix))
	path := prefix + strings.Repeat("𐐷", room/2) + strings.Repeat("a", room%2)
	if check(path+suffix, true) != nil || check(path+"a"+suffix, true) != errLong {
		t.Fatal("wrong UTF-16 command length boundary")
	}
	m := &startupStore{values: map[string]string{"VRAMLive33": priorLogin}}
	c, ok := loadLogin(m, startupPath, errTemporary, false)
	if !ok || c.blocked == nil || c.Toggle(true) == nil || m.writes != 0 {
		t.Fatal("temporary location replaced an older entry")
	}
}
func TestStartupDecodeString(t *testing.T) {
	want := loginCommand(`C:\𐐷\` + currentFile)
	if got, e := decodeSignString(utf16.Encode([]rune(want + "\x00"))); e != nil || got != want {
		t.Fatal(got, e)
	}
	for _, bad := range [][]uint16{nil, {0}, {1}, {'a', 0, 0}, {'a', 0, 'b', 0}, {0xd800, 0}, {0xdcff, 0}, {0xd800, 'x', 0}} {
		if _, e := decodeSignString(bad); e == nil {
			t.Error("malformed UTF-16 accepted", bad)
		}
	}
}

func TestStartupRememberedUpgrade(t *testing.T) {
	for _, version := range []string{"34", "35", "36", "37"} {
		t.Run(version, func(t *testing.T) {
			for _, slot := range append([]string{freshSlot}, oldSlots[:]...) {
				m := &startupStore{values: map[string]string{slot: `"C:\Apps\VRAM-Live` + version + `.exe" --login`, choiceField: "on|" + slot}}
				c, ok := loadLogin(m, startupPath, nil, false)
				if !ok || !c.pending || c.AfterCheck(true, "scan") != nil || m.writes != 1 || m.values[slot] != loginCommand(startupPath) {
					t.Fatal("could not update in place", slot, m.values)
				}
				m = &startupStore{values: map[string]string{choiceField: "off|" + slot}}
				c, ok = loadLogin(m, startupPath, nil, false)
				if !ok || c.on || c.pending || c.AfterCheck(true, "scan") != nil || m.writes != 0 {
					t.Fatal("did not preserve Off", slot, m.values)
				}
			}
		})
	}
}

func TestDisableRegistered(t *testing.T) {
	for _, slot := range append([]string{freshSlot}, oldSlots[:]...) {
		m := &startupStore{values: map[string]string{slot: `"C:\Apps\VRAM-Live35.exe" --login`, choiceField: "on|" + slot, "Unrelated": "unchanged"}}
		c, ok := loadLogin(m, startupPath, nil, false)
		if !ok || !c.Registered() || m.writes != 0 {
			t.Fatal("failed to recognise existing entry", slot)
		}
		if c.DisableRegistered() != nil || c.Enabled() || c.Registered() || c.pending {
			t.Fatal("failed to turn off existing startup", slot)
		}
		if c.DisableRegistered() == nil || !maps.Equal(m.values, map[string]string{choiceField: "off|" + slot, "Unrelated": "unchanged"}) {
			t.Fatal("repeated command changed startup", m.values)
		}
	}
	for _, values := range []map[string]string{{}, {freshSlot: `"C:\Apps\other.exe" --login`}, {choiceField: "off|" + freshSlot}} {
		m := &startupStore{values: values}
		c, _ := loadLogin(m, startupPath, nil, false)
		if c.Registered() || c.DisableRegistered() == nil || m.writes != 0 {
			t.Fatal("wrote to missing or blocked entry", values)
		}
	}
	m := &startupStore{values: map[string]string{"VRAMLive33": priorLogin}}
	c, _ := loadLogin(m, startupPath, nil, false)
	m.values["VRAMLive33"] = "changed elsewhere"
	if c.DisableRegistered() == nil || m.writes != 0 || c.Registered() {
		t.Fatal("removed an entry after a concurrent external change")
	}
}
