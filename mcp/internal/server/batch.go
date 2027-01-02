package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// validateBatch checks coordinates and capabilities before anything is sent.
func validateBatch(batch []action, sh *shot, caps hypr.Capabilities, address string) error {
	motion := 0
	for i, a := range batch {
		// The shot that the action's points are pixels of.
		in := a.in(sh)
		for _, pt := range a.points() {
			if !in.contains(pt.X, pt.Y) {
				hint := fmt.Sprintf("Coordinates are pixels of shot %s, from 0,0 to %d,%d.", in.ID, in.Width-1, in.Height-1)
				if a.NextPage {
					hint = pageBoundsHint(a, sh)
				}
				return &toolError{Code: "out_of_bounds",
					Message: fmt.Sprintf("%s: %s%s,%s lies outside shot %s (%d×%d)", describe(i, a), pt.Name, formatNumber(pt.X), formatNumber(pt.Y), in.ID, in.Width, in.Height),
					Hint:    hint}
			}
			if x, y := in.inputPoint(pt.X, pt.Y); !reachable(x, y) {
				return &toolError{Code: "out_of_bounds",
					Message: fmt.Sprintf("%s: %s%s,%s of shot %s lies left of or above the window, where pointer input cannot reach", describe(i, a), pt.Name,
						formatNumber(pt.X), formatNumber(pt.Y), in.ID),
					Hint: hintUnreachable}
			}
		}
		// The points of a spline are known once it is sampled, which a batch of long paths would do at length.
		if a.Kind == "path" {
			if motion += len(pathInput(a, in.inputPoint)); motion > maxPathMotion {
				return invalidf("%s: the paths of the batch move through more than %d points, given or sampled from a spline, which at 10 ms a step take longer than the largest deadline_ms; split them over several calls",
					describe(i, a), maxPathMotion)
			}
		}
	}
	if !(caps.Relative != nil && *caps.Relative) {
		for i, a := range batch {
			if a.Kind == "look" {
				return &toolError{Code: "unsupported", Message: fmt.Sprintf("%s needs relative motion, which the plugin does not deliver to window %s", describe(i, a), address),
					Hint: hintLookPlugin}
			}
		}
	}
	return checkCapabilities(batch, caps, address)
}

// pageBoundsHint says whose pixels the point of a next_page is in, for one that lies outside them: those of the act's
// shot sh, as the actions' are, or of the shot that next_page names itself. An agent that clicks in a zoom tends to give
// the point as it read it from a full shot, which a zoom of a menu or a field does not show, so the hint names the way
// to say so. The server does not take such a point for the full shot's by itself: it may as well be a point of the zoom
// that the agent misread, and would then scroll over another place, where a control can take the wheel.
func pageBoundsHint(a action, sh *shot) string {
	if a.Shot != nil {
		return fmt.Sprintf("next_page.x and y are pixels of shot %s, which next_page.shot names, from 0,0 to %d,%d.", a.Shot.ID, a.Shot.Width-1, a.Shot.Height-1)
	}
	hint := fmt.Sprintf("next_page.x and y are pixels of the act's shot %s, as the actions' are, from 0,0 to %d,%d.", sh.ID, sh.Width-1, sh.Height-1)
	if sh.Parent != "" {
		hint += fmt.Sprintf(" For a point read from another shot of the window, such as %s, which %s zooms into, give that shot's id as next_page.shot.", sh.Parent, sh.ID)
	}
	return hint
}

// checkCapabilities checks the batch against what the window can do now. Without hold, the user is using the window or
// another one of its app, or does not want anything held there: the plugin gives their pointer focus back after every
// input frame, which releases the button of a path, and the keyboard focus once the keys are up and a shortcut among
// them has settled, or at once when the user's own input to the app comes, which gives a click the user's modifiers and
// releases the keys that a chord holds, except for modifiers, whose state the plugin sends again with every frame.
func checkCapabilities(batch []action, caps hypr.Capabilities, address string) error {
	if caps.Hold {
		return nil
	}
	for i, a := range batch {
		what, hint := describe(i, a), hintHoldMissing
		switch {
		case a.Kind == "look" && a.holdsButton():
			what += " with a button held"
			hint = hintLookHold
		case a.holdsButton():
		case (a.Kind == "click" || a.Kind == "path") && len(a.Modifiers) > 0:
			what += " with modifiers"
		case a.Kind == "key" && heldKey(a.Keys) != "":
			what += fmt.Sprintf(" holding %s while it presses %s", heldKey(a.Keys), a.Keys[len(a.Keys)-1])
			hint = hintChordHoldMissing
		case a.Kind == "hold":
			what += fmt.Sprintf(" keeping %s pressed", strings.Join(a.Keys, "+"))
			hint = hintKeyHoldMissing
		default:
			continue
		}
		if caps.UserBusy() {
			hint = hintUserBusy
		}
		return &toolError{Code: "unsupported", Message: fmt.Sprintf("%s needs the hold capability, which window %s lacks", what, address), Hint: hint}
	}
	return nil
}

// untilUserPauses is what the capabilities are once the user pauses. The checks of a call before it waits for its turn
// go by them, and send waits for the pause, see sendable.
func untilUserPauses(caps hypr.Capabilities) hypr.Capabilities {
	caps.Hold = caps.Hold || caps.UserBusy()
	return caps
}

// clickSettleMs is the least time in milliseconds from the end of a click, or of a path that holds a button, to the
// first key or typed text after it in the same batch. Applications move the keyboard focus a moment after a click, and
// keys that come sooner may reach the window's shortcuts instead of the field: Spotify, clicked into its empty search
// field, took a space typed 200 ms after the click as play/pause, and inserted the same space when it came 350 ms after
// the click. Apps on GTK 4 or Qt take both in order, and get the keys once the window has answered the click, see
// keysSooner.
const clickSettleMs = 300

// A click, or a path that holds a button, that more actions of the batch follow gets the window's answer before they
// go: the sender stops at a sync after it, and act waits meanwhile with the plugin's wait for a change since the
// counter before the input, then for quiet (see answerClick). In the benchmark VM at 1920×1080 and 2560×1440, Chromium
// drew its answer to a click, such as a menu of the page or a caret, within 20 ms of the release, before such a wait
// starts, and nothing after it; a click on empty space drew nothing.
const (
	// How long the window gets to start drawing, from the start of the wait, before the batch goes on without a redraw.
	answerExpectMs = 150
	// How long the window has to be quiet after drawing: a CSS transition drew every 16 ms, and so does a menu that
	// opens in steps. A page that a link loads can pause for up to about 100 ms between its first frames and the new
	// page, which this does not wait out. The next click was read from the old page all the same, so it would miss
	// either way, and in a browser keys come clickSettleMs after the click at the earliest.
	answerQuietMs = 60
	// The most that the wait takes: a page that a link loaded was quiet 580 to 690 ms after the click, and a 400 ms
	// transition 530 to 570 ms after it.
	answerMaxMs = 1000
)

// translateBatch turns the batch into hyprmasq-input actions, with the points mapped from the shot's pixels. A click,
// or a path that holds a button, that more actions follow gets a sync after it, which belongs to the next action and
// takes the place of the gap between them: the sender waits there while act waits for the window. The sync lasts at
// least until keys or text after the click come clickSettleMs after its end. That time counts the sender's gap before
// every action and the sleeps, but not how long motion or scrolling take, which can only make the wait longer. A click
// or such a path that comes after keys or text gets a sync before it too, as the keys may have opened or closed a popup
// that the click would land in or close, see closingPopup. A look whose button the sender decides gets a sync right
// before it, whose answer tells whether the pointer is locked by then.
func translateBatch(batch []action, sh *shot) []inputStep {
	var steps []inputStep
	sync := -1      // the index of the sync after the last click or held-button path, while no keys followed it
	sinceClick := 0 // ms from the end of that click or path to the next sender action, without the sync
	keyed := false  // keys or text went out since the last sync
	for i, a := range batch {
		if keyed && (a.Kind == "click" || a.holdsButton()) {
			steps = append(steps, inputStep{Batch: i, Argv: []string{"sync", "0", strconv.Itoa(answerMaxMs)}})
			keyed = false
		}
		if a.Kind == "look" && a.Button == lookAuto && (len(steps) == 0 || steps[len(steps)-1].Argv[0] != "sync") {
			steps = append(steps, inputStep{Batch: i, Argv: []string{"sync", "0", strconv.Itoa(answerMaxMs)}})
		}
		for _, step := range translate(i, a, func(x, y float64) (float64, float64) { return a.in(sh).inputPoint(x, y) }) {
			verb := step.Argv[0]
			if sync >= 0 {
				sinceClick += actionGapMs
				switch verb {
				case "text", "keys", "hold":
					// The sync replaces the gap after the click, so it lasts as long as the gap and what follows it fall
					// short of clickSettleMs.
					steps[sync].Argv[1] = strconv.Itoa(max(0, clickSettleMs-sinceClick+actionGapMs))
					sync = -1
				case "sleep":
					if ms, err := strconv.Atoi(step.Argv[1]); err == nil {
						sinceClick += ms
					}
				}
			}
			steps = append(steps, step)
		}
		keyed = keyed || a.pressesKeys() || a.Kind == "type" || a.Kind == "paste"
		if (a.Kind == "click" || a.holdsButton()) && i < len(batch)-1 {
			steps = append(steps, inputStep{Batch: i + 1, Argv: []string{"sync", "0", strconv.Itoa(answerMaxMs)}})
			sync, sinceClick, keyed = len(steps)-1, 0, false
		}
	}
	return steps
}

// fitsDeadline refuses a batch whose input takes longer than the deadline leaves for it, which would be cut off
// part-way. It counts a key for every character, so hyprmasq-input checks the keys it resolves the text to again. The
// steps are those of the batch at the pace.
func fitsDeadline(steps []inputStep, deadline time.Duration, batch []action, pace keyPace) error {
	if len(steps) == 0 {
		return nil
	}
	return overDeadline(minSendTime(steps), deadline, false, batch, pace)
}

// overDeadline refuses input that takes at least least to send at its pace, or nil when the deadline leaves enough
// time for it. resolved tells that the least time is the sender's, which knows the keys that the keymap needs. The hint
// for input that no deadline fits counts text in characters, at the pace.
func overDeadline(least, deadline time.Duration, resolved bool, batch []action, pace keyPace) error {
	need, left := withRoundTrips(least), inputTime(deadline)
	if need <= left {
		return nil
	}
	typed, keyMs := batchTypes(batch), typeHoldMs+typeGapMs
	if pace.text > 0 {
		keyMs = 2 * pace.text
	}
	how, perKey := "", "a character"
	if resolved {
		how, perKey = " with the active keymap", "a key, and characters typed through Compose take two keys or more"
	}
	te := &toolError{Code: "invalid_arguments",
		Message: fmt.Sprintf("the batch takes at least %d ms to send%s, about %d ms with round trips; deadline_ms %d leaves %d ms for it, since its last %d ms are kept for stopping input in time and for the capture",
			least.Milliseconds(), how, need.Milliseconds(), deadline.Milliseconds(), max(0, left.Milliseconds()), (deadline - left).Milliseconds())}
	if enough := deadlineFor(least); enough <= maxDeadline {
		te.Hint = fmt.Sprintf("Give a deadline_ms of at least %d, or split the batch over several calls.", enough.Milliseconds())
	} else if !typed && need+sendMargin <= inputTime(maxDeadline) {
		// Pauses, holds and keys have no time of their own to resolve, so the longest deadline is enough for them where
		// it leaves the margin. Text keeps to the characters that the description names for it.
		te.Hint = fmt.Sprintf("Give deadline_ms %d, the longest, or split the batch over several calls.", maxDeadline.Milliseconds())
	} else if !typed {
		te.Hint = fmt.Sprintf("Split it over several calls: one call has time for about %d ms of input.", maxPauseMs)
		if pace.keys == 0 {
			te.Hint += " Repeated plain keys have 1 ms gaps, and chords with modifiers 40 ms."
		}
	} else if resolved {
		te.Hint = fmt.Sprintf("Split it over several calls: typing is planned with %d ms %s.", keyMs, perKey)
	} else {
		te.Hint = fmt.Sprintf("Split it over several calls: typing is planned with %d ms %s, so one call types up to about %d characters.", keyMs, perKey, typedWithin(maxDeadline, keyMs))
	}
	te.Hint = joinHints(te.Hint, paceHint(batch, pace))
	return te
}

// batchTypes tells whether the batch types text, whose characters the sender may type through Compose.
func batchTypes(batch []action) bool {
	for _, a := range batch {
		if a.Kind == "type" {
			return true
		}
	}
	return false
}

// batchPastes tells whether the batch pastes, through the agent clipboard that pastes into all windows share.
func batchPastes(batch []action) bool {
	for _, a := range batch {
		if a.Kind == "paste" {
			return true
		}
	}
	return false
}

// batchHasCoordinates tells whether an action of the batch has coordinates, which are pixels of a shot.
func batchHasCoordinates(batch []action) bool {
	for _, a := range batch {
		if a.hasCoordinates() {
			return true
		}
	}
	return false
}

// opensWindows tells whether a batch has input that can open a window, after which act watches for new windows: a
// click, a path that holds a button, a key, or text with a line break, which presses Enter. Text that only types
// characters, scrolling, motion and pauses do not, as the plugin counts emulated input.
func opensWindows(batch []action) bool {
	for _, a := range batch {
		switch {
		case a.Kind == "click" || a.pressesKeys() || a.Kind == "paste" || a.holdsButton():
			return true
		case a.Kind == "type":
			if strings.ContainsAny(a.Text, "\r\n") {
				return true
			}
		}
	}
	return false
}
