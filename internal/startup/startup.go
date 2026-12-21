// Package startup manages the per-user Windows sign-in preference and upgrades.
package startup

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// The original four releases registered separate values. Keep the value
// name on upgrade, even when changing the executable, so the old command
// is replaced in a single write and Windows keeps its own startup controls.
const (
	freshSlot    = "VRAMLive"
	choiceField  = "SignIn"
	currentFile  = "VRAM-Live.exe"
	updatesField = "Updates"
	wakeField    = "ShowOnWake"
)

var oldSlots = [...]string{"VRAMLive3", "VRAMLive31", "VRAMLive32", "VRAMLive33"}
var (
	errSignConflict = errors.New("Unknown startup entry. Check Startup apps.")
	errSeveral      = errors.New("Multiple entries. Check Startup apps.")
	errChanged      = errors.New("Startup changed. Reopen VRAM Live.")
	errTemporary    = errors.New("Extract to a permanent local folder.")
	errLong         = errors.New("Move the app to a shorter folder path.")
	errName         = errors.New("Keep the original " + currentFile + " name.")
	errSettings     = errors.New("Could not verify startup. Check Startup apps.")
)

// Values are nonempty, canonical REG_SZ strings. An empty result means
// absent. The driver is restricted to this app's own bounded set of names.
type loginStore interface {
	read(name string) (string, error)
	replace(name, expected, next string) error
}

func preferenceField(name string) bool {
	return name == choiceField || name == updatesField || name == wakeField
}

func knownSlot(name string) bool {
	if name == freshSlot {
		return true
	}
	for _, v := range oldSlots {
		if v == name {
			return true
		}
	}
	return false
}

func validProgram(path string) bool {
	if !utf8.ValidString(path) || len(path) < 4 || path[1:3] != ":\\" || !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", rune(path[0])) {
		return false
	}
	if strings.ContainsAny(path[3:], "/:\"*?<>|") || strings.IndexFunc(path, func(r rune) bool { return r < 32 }) >= 0 {
		return false
	}
	for _, part := range strings.Split(path[3:], "\\") {
		if part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

func programName(path string) string  { return path[strings.LastIndexByte(path, '\\')+1:] }
func loginCommand(path string) string { return `"` + path + `" --login` }

func recognised(slot, command string) bool {
	if !knownSlot(slot) || !strings.HasPrefix(command, `"`) || !strings.HasSuffix(command, `" --login`) {
		return false
	}
	path := strings.TrimSuffix(command[1:], `" --login`)
	if !validProgram(path) || command != loginCommand(path) || len(utf16.Encode([]rune(command))) >= 260 {
		return false
	}
	name := programName(path)
	// A release can occupy any inherited slot. Keep the old versioned
	// names for the one-time move to the stable executable name.
	for _, file := range [...]string{"VRAM-Live34.exe", "VRAM-Live35.exe", "VRAM-Live36.exe", "VRAM-Live37.exe", currentFile} {
		if strings.EqualFold(name, file) {
			return true
		}
	}
	return slot != freshSlot && strings.EqualFold(name, "VRAM-Live"+strings.TrimPrefix(slot, freshSlot)+".exe")
}

func signInPath(path string, fixed bool, temporary ...string) error {
	if !fixed || !validProgram(path) {
		return errTemporary
	}
	for _, dir := range temporary {
		dir = strings.TrimRight(dir, "\\")
		if dir != "" && len(path) > len(dir) && path[len(dir)] == '\\' && strings.EqualFold(path[:len(dir)], dir) {
			return errTemporary
		}
	}
	if !strings.EqualFold(programName(path), currentFile) {
		return errName
	}
	if len(utf16.Encode([]rune(loginCommand(path)))) >= 260 {
		return errLong
	}
	return nil
}

type loginState struct{ slot, command, choice string }

func readLoginState(store loginStore) (loginState, error) {
	var state loginState
	choice, e := store.read(choiceField)
	if e != nil {
		return state, e
	}
	state.choice = choice
	if choice != "" {
		opt, slot, ok := strings.Cut(choice, "|")
		if !ok || (opt != "on" && opt != "off") || !knownSlot(slot) {
			return state, errSignConflict
		}
		state.slot = slot
	}
	check := func(slot string) error {
		v, e := store.read(slot)
		if e != nil || v == "" {
			return e
		}
		if !recognised(slot, v) {
			return errSignConflict
		}
		if state.command != "" {
			return errSeveral
		}
		if state.slot != "" && state.slot != slot || strings.HasPrefix(state.choice, "off|") {
			return errSignConflict
		}
		state.slot, state.command = slot, v
		return nil
	}
	if e = check(freshSlot); e != nil {
		return state, e
	}
	for _, slot := range oldSlots {
		if e = check(slot); e != nil {
			return state, e
		}
	}
	if state.slot == "" {
		state.slot = freshSlot
	}
	return state, nil
}

// If an already managed entry was removed elsewhere, never recreate it
// automatically. Only a deliberate On click may register it again.
func (a loginState) wantsStartup() bool {
	return a.command != "" || a.choice == ""
}

func changeLogin(store loginStore, old loginState, command string, enable bool) (loginState, error) {
	next := loginState{slot: old.slot, choice: "off|" + old.slot}
	if enable {
		if !recognised(old.slot, command) {
			return old, errSignConflict
		}
		next.command, next.choice = command, "on|"+old.slot
	}
	if next == old {
		return old, nil
	}
	// Recheck the whole snapshot, then compare each individual value at write time.
	if cur, e := readLoginState(store); e != nil || cur != old {
		return old, errChanged
	}
	if old.command != next.command {
		if e := store.replace(old.slot, old.command, next.command); e != nil {
			return old, e
		}
	}
	if old.choice != next.choice {
		if e := store.replace(choiceField, old.choice, next.choice); e != nil {
			// Revert only if we still own the command we just wrote.
			if old.command != next.command && store.replace(old.slot, next.command, old.command) != nil {
				return old, errSettings
			}
			return old, e
		}
	}
	cur, e := readLoginState(store)
	if e != nil || cur != next {
		return old, errSettings
	}
	return cur, nil
}

// Controller tracks the sign-in choice for one launch. Use it on the tray thread.
// Only a manual start may take ownership. A queued login for an old or
// moved executable must never update its own registration.
type Controller struct {
	store       loginStore
	state       loginState
	command     string
	blocked     error
	on, pending bool
	hint        string
}

func loadLogin(store loginStore, path string, pathErr error, login bool) (Controller, bool) {
	a := Controller{store: store, command: loginCommand(path)}
	state, e := readLoginState(store)
	if e == nil {
		e = pathErr
	}
	if e != nil {
		a.blocked, a.hint = e, e.Error()
		return a, !login
	}
	a.state = state
	a.on = state.command == a.command
	if login && !a.on {
		return a, false
	}
	a.pending = !login && state.wantsStartup() && (!a.on || state.choice == "")
	if a.pending {
		a.on = true
		a.hint = "On after the first GPU checks."
	} else {
		a.describe()
	}
	return a, true
}
func (a *Controller) describe() {
	if a.on {
		a.hint = "Registered here. Windows can still disable it."
	} else {
		a.hint = "Off until you switch it back on."
	}
}
func (a *Controller) apply(enable bool) error {
	if a.blocked != nil {
		return a.blocked
	}
	a.pending = false
	state, e := changeLogin(a.store, a.state, a.command, enable)
	if e != nil {
		// A write may have succeeded even if the confirmation read failed.
		cur, err := readLoginState(a.store)
		a.on = err == nil && cur.command == a.command
		a.hint = e.Error()
		a.blocked = e
		return e
	}
	a.state, a.on = state, enable
	a.describe()
	return nil
}

// Enabled includes a pending registration until the first device checks pass.
func (a *Controller) Enabled() bool { return a.on }

// Registered reports one already verified command, ignoring a pending default.
// A scan-only GPU may remove this entry but must never register a new one.
func (a *Controller) Registered() bool {
	return a.blocked == nil && a.state.command != ""
}

// DisableRegistered acts in one direction, even if a menu selection is stale.
func (a *Controller) DisableRegistered() error {
	if !a.Registered() {
		return errChanged
	}
	return a.apply(false)
}

// Hint explains the displayed preference or an issue that prevents a change.
func (a *Controller) Hint() string { return a.hint }

// Toggle changes the sign-in choice, deferring registration until the device is ready.
func (a *Controller) Toggle(ready bool) error {
	if a.blocked != nil {
		return a.blocked
	}
	if !a.on && !ready {
		a.on, a.pending, a.hint = true, true, "On after the first GPU checks."
		return nil
	}
	return a.apply(!a.on)
}

// AfterCheck completes a pending sign-in change after successful device checks.
func (a *Controller) AfterCheck(ready bool, status string) error {
	if !a.pending {
		return nil
	}
	if status == "failed" && !ready {
		a.hint = "Startup pending. GPU checks failed."
		return nil
	}
	if !ready || status == "failed" || status == "paused" || status == "sleep" {
		return nil
	}
	return a.apply(true)
}

// Registry strings must round-trip exactly, including one terminating NUL.
// RegQueryValueEx can return unterminated or otherwise malformed REG_SZ data.
func decodeSignString(data []uint16) (string, error) {
	if len(data) < 2 || len(data) > 260 || data[len(data)-1] != 0 {
		return "", errSignConflict
	}
	words := data[:len(data)-1]
	value := string(utf16.Decode(words))
	if strings.IndexByte(value, 0) >= 0 || !slices.Equal(words, utf16.Encode([]rune(value))) {
		return "", errSignConflict
	}
	return value, nil
}
