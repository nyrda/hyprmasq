package server

import (
	"fmt"
	"math"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// A look turns a 3D view the way a hand on the mouse does: by relative motion, which apps read while they hold a
// pointer lock, as a game does for its camera. Some hold the lock all the time while they are played, and some only
// while a mouse button is down. So a look that names no button holds the left one from the window's centre, unless the
// app has the pointer locked already, and one that names a button holds that. While the pointer is not locked, the
// plugin moves it by as much as the look turns, as a mouse would, so an app that turns its view by a drag turns too.

// resolveLooks gives each look of the batch the window's centre, where its button goes down, and decides the button of
// a look that names none while the window's state before the batch tells it: the look has no input before it that can
// make the app lock the pointer or let it go. The sender decides the others, see lookAuto.
func resolveLooks(batch []action, st hypr.State) {
	changes := false
	for i := range batch {
		a := &batch[i]
		if a.Kind == "look" {
			a.CX, a.CY = st.Size.Width/2, st.Size.Height/2
			if a.Button == lookAuto && !changes {
				a.Button = "left"
				if st.PointerLocked() {
					a.Button = "none"
				}
			}
		}
		changes = changes || a.Kind == "click" || a.holdsButton() || a.pressesKeys() || a.Kind == "type" || a.Kind == "paste"
	}
}

// batchLooks tells whether the batch has a look.
func batchLooks(batch []action) bool {
	for _, a := range batch {
		if a.Kind == "look" {
			return true
		}
	}
	return false
}

// lookMoves is how many steps hyprmasq-input takes for a look of dx,dy, as its lookSteps: of lookStepPx
// units each, as many as dragMinSteps to dragMaxSteps.
func lookMoves(dx, dy float64) int {
	length := math.Hypot(dx, dy)
	return segmentMoves(length, stepLength(length, lookStepPx))
}

// lookAfter tells whether the action after the sync at step is a look that holds a button, which the motion to the
// window's centre comes before, and whether its button is auto.
func lookAfter(steps []inputStep, step int) (look, auto bool) {
	if step+2 >= len(steps) || steps[step+1].Argv[0] != "move" || steps[step+2].Argv[0] != "look" || steps[step+2].Batch != steps[step+1].Batch {
		return false, false
	}
	return true, steps[step+2].Argv[3] == lookAuto
}

// lookOut tells what became of the pointer during the looks of a batch.
type lookOut struct {
	// locked: the window's app has the pointer locked after the batch, so the looks turned its view as a mouse does.
	// held: it locked the pointer during the batch and let it go, as an app that turns its view while a button is
	// down. free: it never locked the pointer, so the looks moved the pointer, as a drag where they held a button.
	Pointer string `json:"pointer"`
	// The button that the last look held, or none.
	Button string `json:"button"`
}

// pointerSeen is what a window's app had asked of the pointer at a moment: locked, confined or "", and the pointer
// locks that the window's socket had seen by then, see hypr.Pointer.
type pointerSeen struct {
	lock  string
	locks int64
}

func pointerOf(st hypr.State) pointerSeen {
	return pointerSeen{st.PointerLock(), st.PointerLocks()}
}

// lookButton is the button that the sender holds for a look whose button is auto: none while the pointer is locked.
func lookButton(locked bool) string {
	if locked {
		return "none"
	}
	return "left"
}

// looked reports the looks of the actions that were delivered: buttons holds the button that the sender held for a look
// whose button it decided, by the look's index, before is the pointer right before the input and after the one after
// the wait.
func looked(batch []action, buttons map[int]string, before, after pointerSeen) *lookOut {
	button, last := "", -1
	for i, a := range batch {
		if a.Kind == "look" {
			button, last = a.Button, i
		}
	}
	if last < 0 {
		return nil
	}
	// A lock that the window had before the batch held during the look, unless the sender found the pointer free by
	// then, as after an esc before the look.
	freed := false
	if button == lookAuto {
		var known bool
		if button, known = buttons[last]; !known {
			// Without the sender's answer: it held the left button unless the pointer was locked by then, which a lock
			// that lasted tells.
			button = lookButton(after.lock == "locked")
		}
		freed = known && button != "none"
	}
	out := &lookOut{Pointer: "free", Button: button}
	switch {
	case after.lock == "locked":
		out.Pointer = "locked"
	case after.locks > before.locks || before.lock == "locked" && !freed:
		out.Pointer = "held"
	}
	return out
}

// lookText is the summary's part about the looks of the batch, or "".
func lookText(l *lookOut) string {
	if l == nil {
		return ""
	}
	switch l.Pointer {
	case "held":
		return "pointer locked during the look"
	case "free":
		return "look without a pointer lock"
	}
	return ""
}

const (
	// What follows the lock's hint when the macro tool is offered: an action of act cannot hold a key while a look turns.
	hintLockedMacro   = `The macro tool holds a key down while a look turns, as to walk and turn at once.`
	hintPointerLocked = `The app has locked the pointer, as a game does to turn its view by the mouse: ["look",dx,dy] turns it, by mouse counts whose effect depends on the app, so try a small turn first. A click presses where the pointer is locked, whatever its point. The app frees the pointer by itself, often on esc or when it opens a menu.`
	hintLookDrag      = `The app did not lock the pointer, so the look was a drag from the window's centre with the %s button held, which turns a view that turns by dragging. If nothing turned, the app may turn on another button, "right" or "middle", or lock the pointer only after a click into its view.`
	hintLookFree      = `The app has not locked the pointer, so the look only moved the pointer. Leave out the button to hold the left one from the window's centre, or click into the view first if the app locks the pointer on a click.`
	hintLookHold      = `This window has the user's keyboard or pointer focus, or shares its Wayland connection with the window that has it, so a button cannot stay pressed between input frames. Give the look the button "none", which turns the view once its app has the pointer locked.`
	hintLookPlugin    = "The loaded hyprmasq plugin is older than this server and delivers no relative motion. Tell the user to update the plugin."
)

// lookHint explains the looks of a batch whose app never locked the pointer, and a pointer lock that the agent is told
// of for the first time.
func lookHint(l *lookOut, locked bool) string {
	switch {
	case l != nil && l.Pointer == "free" && l.Button == "none":
		return hintLookFree
	case l != nil && l.Pointer == "free":
		return fmt.Sprintf(hintLookDrag, l.Button)
	case locked:
		return hintPointerLocked
	}
	return ""
}

// tellsLock tells whether no result of this session has explained the window's pointer lock yet, and records that this
// one does. The summary of every result names the lock, and the explanation comes once for a window.
func (s *Server) tellsLock(window, stableID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := window + "/" + stableID
	if s.lockTold == nil {
		s.lockTold = map[string]bool{}
	}
	if s.lockTold[key] {
		return false
	}
	s.lockTold[key] = true
	return true
}
