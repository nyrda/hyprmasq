package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// A macro is a timeline of input on one window that runs on a clock of its own, beside the calls of the session: a
// hyprmasq-input --stream that stays connected, whose scheduled events are the macro's. What the events hold stays
// down from call to call, until an event, a release, the session's end or the macro's expiry lets it go.
const (
	// The events of one macro call, and by default how far ahead they may be scheduled, which is as long as a lease
	// can be.
	maxMacroEvents    = 2000
	defaultMacroMaxMs = 600000
	// How long a stream gets to connect and to end.
	macroStart = 6 * time.Second
	macroEnd   = 3 * time.Second
	// The time that the sender takes to turn a line into events and that a pong takes to come back, which a joined
	// macro gets on top of its last event.
	macroSlack = 500 * time.Millisecond
	// How long after its last event a stream may take to tell that the event went out, before the macro counts as
	// stalled and ends: a stream that stays silent would hold its keys and its locks for good.
	macroOverdue = 10 * time.Second
)

type macroArgs struct {
	Window     string            `json:"window" args:"required"`
	Shot       string            `json:"shot"`
	Events     []json.RawMessage `json:"events"`
	Detach     bool              `json:"detach"`
	DeadlineMs *int              `json:"deadline_ms"`
}

// macroEvent is one event of a macro call, as hyprmasq-input schedules it with `at`.
type macroEvent struct {
	at int // milliseconds after the call's events start
	// The sender's word for it: keydown, keyup, down, up, move, look or wheel.
	word   string
	keys   []string
	button string
	// The point of a move in shot pixels, the distance of a look, or the notches of a wheel.
	x, y float64
	// How long a move or a look takes, or -1.
	ms int
}

// span is how long the event takes from its time on, in milliseconds, as hyprmasq-input paces it: the time of a move
// or a look that names one, the steps of a look that names none, and the notches of a scroll with the gap after the
// last of them, which an X11 window needs before the macro may end, see wheel in tools/hyprmasq-input.c.
func (e macroEvent) span() int {
	switch {
	case e.word == "wheel":
		notches := int(max(e.x, -e.x) + max(e.y, -e.y))
		return notches * wheelGapMs
	case e.word == "look" && e.ms < 0:
		return (lookMoves(e.x, e.y) - 1) * dragStepMs
	}
	return max(0, e.ms)
}

// macroRequest is the macro part of a checked macro call.
type macroRequest struct {
	events []macroEvent
	detach bool
}

// macroKinds are the kinds of events by the names that agents give them, with those of Anthropic's computer use tool.
var macroKinds = map[string]string{
	"key_down": "keydown", "key_up": "keyup", "mouse_down": "down", "mouse_up": "up", "move": "move", "look": "look", "scroll": "wheel",
	"left_mouse_down": "down", "left_mouse_up": "up",
}

const macroEventForms = `[t_ms,"key_down",keys], [t_ms,"key_up",keys], [t_ms,"mouse_down",button?], [t_ms,"mouse_up",button?], [t_ms,"move",x,y,ms?], [t_ms,"look",dx,dy,ms?] or [t_ms,"scroll",dy,dx?]`

func parseMacroEvents(raw []json.RawMessage, maxMs int) ([]macroEvent, error) {
	if len(raw) > maxMacroEvents {
		return nil, invalidf("events has %d events, more than %d", len(raw), maxMacroEvents)
	}
	events := make([]macroEvent, 0, len(raw))
	for i, item := range raw {
		path := fmt.Sprintf("events[%d]", i)
		var parts []json.RawMessage
		if err := json.Unmarshal(item, &parts); err != nil || len(parts) < 2 {
			return nil, invalidf("%s must be an array %s", path, macroEventForms)
		}
		number := func(n int, name string, into *float64) error {
			if n >= len(parts) || json.Unmarshal(parts[n], into) != nil || string(bytes.TrimSpace(parts[n])) == "null" {
				return invalidf("%s needs a number as %s: %s", path, name, macroEventForms)
			}
			return nil
		}
		whole := func(n int, name string, lo, hi int, into *int) error {
			var v float64
			if err := number(n, name, &v); err != nil {
				return err
			}
			if v != float64(int(v)) || int(v) < lo || int(v) > hi {
				return invalidf("%s.%s must be a whole number from %d to %d", path, name, lo, hi)
			}
			*into = int(v)
			return nil
		}
		e := macroEvent{ms: -1}
		if err := whole(0, "t_ms", 0, maxMs, &e.at); err != nil {
			return nil, err
		}
		var kind string
		if json.Unmarshal(parts[1], &kind) != nil || macroKinds[kind] == "" {
			return nil, invalidf("%s has no kind of event after t_ms: it is %s", path, macroEventForms)
		}
		e.word = macroKinds[kind]
		most := 3
		switch e.word {
		case "keydown", "keyup":
			var keys []string
			var one string
			switch {
			case len(parts) < 3:
				return nil, invalidf("%s needs its keys: %s", path, macroEventForms)
			case json.Unmarshal(parts[2], &one) == nil:
				keys = []string{one}
			case json.Unmarshal(parts[2], &keys) != nil || len(keys) == 0:
				return nil, invalidf("%s.keys must be a key name or an array of them, such as \"w\" or [\"ctrl\",\"shift\"]", path)
			}
			chord, err := canonicalChord(keys, path+".keys")
			if err != nil {
				return nil, err
			}
			e.keys = chord
		case "down", "up":
			e.button = "left"
			if strings.HasPrefix(kind, "left_") {
				most = 2
			} else if len(parts) > 2 {
				if json.Unmarshal(parts[2], &e.button) != nil || !slices.Contains([]string{"left", "right", "middle"}, e.button) {
					return nil, invalidf("%s.button must be left, right or middle", path)
				}
			}
		case "move", "look":
			if err := number(2, map[string]string{"move": "x", "look": "dx"}[e.word], &e.x); err != nil {
				return nil, err
			}
			if err := number(3, map[string]string{"move": "y", "look": "dy"}[e.word], &e.y); err != nil {
				return nil, err
			}
			if e.word == "look" && (e.x == 0 && e.y == 0 || max(e.x, -e.x) > maxLook || max(e.y, -e.y) > maxLook) {
				return nil, invalidf("%s: a look turns by up to %d on an axis, and not by nothing", path, maxLook)
			}
			most = 5
			if len(parts) > 4 {
				if err := whole(4, "ms", 0, maxMs, &e.ms); err != nil {
					return nil, err
				}
			}
		case "wheel":
			var dy, dx int
			if err := whole(2, "dy", -maxNotches, maxNotches, &dy); err != nil {
				return nil, err
			}
			most = 4
			if len(parts) > 3 {
				if err := whole(3, "dx", -maxNotches, maxNotches, &dx); err != nil {
					return nil, err
				}
			}
			if dx == 0 && dy == 0 {
				return nil, invalidf("%s: a scroll of no notches does nothing", path)
			}
			e.x, e.y = float64(dx), float64(dy)
		}
		if len(parts) > most {
			return nil, invalidf("%s has more elements than its kind takes: %s", path, macroEventForms)
		}
		if e.at+e.span() > maxMs {
			return nil, invalidf("%s ends %d ms after the call's events start, and events may be scheduled up to %d ms ahead", path, e.at+e.span(), maxMs)
		}
		events = append(events, e)
	}
	return events, nil
}

// hasCoordinates tells whether an event names a point of a shot.
func (r *macroRequest) hasCoordinates() bool {
	return r != nil && slices.ContainsFunc(r.events, func(e macroEvent) bool { return e.word == "move" })
}

// holds tells whether an event presses a key or a button, which then stays down for a time.
func (r *macroRequest) holds() bool {
	return slices.ContainsFunc(r.events, func(e macroEvent) bool { return e.word == "keydown" || e.word == "down" })
}

// end is when the last event ends: when it starts, and for a move, a look or a scroll, the time it takes.
func (r *macroRequest) end() time.Duration {
	last := 0
	for _, e := range r.events {
		last = max(last, e.at+e.span())
	}
	return time.Duration(last) * time.Millisecond
}

// holdChange is a press or a release that a macro has scheduled: of a key by its name, or of a button as "left button".
type holdChange struct {
	at   time.Time
	name string
	down bool
}

// reconcile corrects the names that the server predicted by what the stream holds, once every event has gone out: a
// press that the stream skipped after a resize holds nothing. The stream counts keys and buttons, so names of a kind
// that it holds none of go. The correction stays for the calls after. Call with mu held.
func (m *macroRun) reconcile() {
	if m.sending > 0 || m.timeline.Pending > 0 || m.timeline.Done != m.timeline.Total || time.Now().Before(m.until) {
		return
	}
	held := slices.DeleteFunc(slices.Clone(m.holds), func(name string) bool {
		if strings.HasSuffix(name, " button") {
			return m.timeline.HeldButtons == 0
		}
		return m.timeline.HeldKeys == 0
	})
	m.holds, m.down, m.changes = held, slices.Clone(held), nil
}

// changes are the presses and releases of the events, whose times count from start, in the order of the call.
func (r *macroRequest) changes(start time.Time) []holdChange {
	var changes []holdChange
	for _, e := range r.events {
		at := start.Add(time.Duration(e.at) * time.Millisecond)
		switch e.word {
		case "keydown", "keyup":
			for _, key := range e.keys {
				changes = append(changes, holdChange{at: at, name: key, down: e.word == "keydown"})
			}
		case "down", "up":
			changes = append(changes, holdChange{at: at, name: e.button + " button", down: e.word == "down"})
		}
	}
	return changes
}

// applyChanges is what is down after the changes, which start with held down.
func applyChanges(held []string, changes []holdChange) []string {
	held = slices.Clone(held)
	for _, c := range changes {
		i := slices.Index(held, c.name)
		switch {
		case c.down && i < 0:
			held = append(held, c.name)
		case !c.down && i >= 0:
			held = slices.Delete(held, i, i+1)
		}
	}
	return held
}

// schedule adds the changes of a call to those that the macro still has to send, and tells what is down once the last
// of them has gone out. The stream sends the events of every call in the order of their times, and those of one time
// in the order they came in, so a release of an earlier call can come after a press of a later one. Call with mu held.
func (m *macroRun) schedule(now time.Time, changes []holdChange) {
	m.reconcile()
	due := 0
	for due < len(m.changes) && !m.changes[due].at.After(now) {
		due++
	}
	m.down = applyChanges(m.down, m.changes[:due])
	m.changes = append(slices.Clone(m.changes[due:]), changes...)
	sort.SliceStable(m.changes, func(a, b int) bool { return m.changes[a].at.Before(m.changes[b].at) })
	m.holds = applyChanges(m.down, m.changes)
}

// words are the arguments of hyprmasq-input for the events, with the points of sh as the sender takes them.
func (r *macroRequest) words(sh *shot) []string {
	var words []string
	decimal := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	for _, e := range r.events {
		words = append(words, "at", strconv.Itoa(e.at), e.word)
		switch e.word {
		case "keydown", "keyup":
			words = append(words, strings.Join(e.keys, "+"))
		case "down", "up":
			words = append(words, e.button)
		case "move":
			x, y := sh.inputPoint(e.x, e.y)
			words = append(words, decimal(x), decimal(y))
		case "look":
			words = append(words, decimal(e.x), decimal(e.y))
		case "wheel":
			words = append(words, strconv.Itoa(int(e.x)), strconv.Itoa(int(e.y)))
		}
		if e.ms >= 0 && (e.word == "move" || e.word == "look") {
			words = append(words, strconv.Itoa(e.ms))
		}
		// A point is a place in the window as the shot showed it, so the move goes out only while the window has the
		// shot's size, in the whole pixels that the sender reads from the plugin.
		if e.word == "move" {
			words = append(words, "in", strconv.Itoa(max(1, int(sh.Size.Width))), strconv.Itoa(max(1, int(sh.Size.Height))))
		}
	}
	return words
}

// checkMacro checks the events against the shot and what the window can do.
func checkMacro(r *macroRequest, sh *shot, caps hypr.Capabilities, address string) error {
	for i, e := range r.events {
		if e.word != "move" {
			continue
		}
		if !sh.contains(e.x, e.y) {
			return &toolError{Code: "out_of_bounds", Message: fmt.Sprintf("events[%d] (move): %s,%s lies outside shot %s (%d×%d)", i, formatNumber(e.x), formatNumber(e.y), sh.ID, sh.Width, sh.Height),
				Hint: fmt.Sprintf("Coordinates are pixels of shot %s, from 0,0 to %d,%d. Nothing was sent.", sh.ID, sh.Width-1, sh.Height-1)}
		}
		if x, y := sh.inputPoint(e.x, e.y); !reachable(x, y) {
			return &toolError{Code: "out_of_bounds", Message: fmt.Sprintf("events[%d] (move): %s,%s is above or left of the window, where pointer input cannot reach", i, formatNumber(e.x), formatNumber(e.y)),
				Hint: hintUnreachable}
		}
	}
	if r.holds() && !caps.Hold {
		hint := hintHoldMissing
		if caps.UserBusy() {
			hint = hintUserBusy
		}
		return &toolError{Code: "unsupported", Message: fmt.Sprintf("a macro that holds a key or a button needs the hold capability, which window %s lacks", address), Hint: hint}
	}
	return nil
}

// streamTimeline is the timeline member of a stream's lines: the scheduled events of every batch so far.
type streamTimeline struct {
	Total       int  `json:"total"`
	Done        int  `json:"done"`
	FailedIndex *int `json:"failedIndex"`
	Swallowed   int  `json:"swallowed"`
	Skipped     int  `json:"skipped"`
	Pending     int  `json:"pending"`
	HeldKeys    int  `json:"heldKeys"`
	HeldButtons int  `json:"heldButtons"`
	Error       *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// streamLine is a line that hyprmasq-input --stream prints.
type streamLine struct {
	senderReply
	ID       *int            `json:"id"`
	Sync     *int            `json:"sync"`
	Ready    bool            `json:"ready"`
	Ended    string          `json:"ended"`
	Stopped  bool            `json:"stopped"`
	Refused  *string         `json:"refused"`
	Timeline *streamTimeline `json:"timeline"`
}

// macroRun is the macro of this session on a window: the stream sender, what it told last, and the locks it keeps.
type macroRun struct {
	window, stableID string
	// The process of the window's app, whose send lock the macro keeps, see sendLockPath.
	pid      int
	xwayland bool
	// The window can hold a focus lease, which the macro then renews.
	leases bool
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr bytes.Buffer
	// One call of the session on the window at a time, in place of the window's lock, which the macro keeps: the call
	// that has its one token, see enter. The call that starts the macro has it from the start.
	calls chan struct{}
	// One batch of the stream at a time.
	batch sync.Mutex
	// The window's lock and its app's send lock, which no call of another session gets while the macro lives.
	locks []*fileLock

	mu      sync.Mutex
	nextID  int
	replies map[int]chan streamLine
	syncs   chan int
	// What the stream told of the timeline last, and a channel that closes with the next line that tells of it.
	timeline streamTimeline
	told     chan struct{}
	// Why the stream ended, once it has, and a channel that closes then.
	ended  string
	exited chan struct{}
	// When the last event that is scheduled goes out, what the events leave down, and when the session last called the
	// window, from which a macro that only holds something counts its time.
	until   time.Time
	holds   []string
	touched time.Time
	// The presses and releases that are still to go out, by their times, and what was down before them.
	changes []holdChange
	down    []string
	expiry  *time.Timer
	// Stopped by the session: a release, the macro's expiry or the session's end, with the word for it.
	stopped string
	// The events that the stream had skipped when a result last told of them.
	skippedTold int
	// The calls that are sending through the stream: a macro call whose events the stream has not told of yet, and an
	// act whose batch runs. The macro does not end under them.
	sending int
	// A result has told that the macro ended, so no later one does.
	endTold bool
	// An event could not be sent, which the stream tells once: the lines after it do not repeat it.
	failed bool
	// The call that ended the macro goes on with the window, so it gets the window's lock back in place of its release.
	handBack bool
	handed   *fileLock
	// Closes once the macro has ended and given its locks back.
	closed chan struct{}
}

// macroOut is what a result tells of the window's macro.
type macroOut struct {
	// running while events are still to go out, holding once only what they hold is left, and ended.
	State string `json:"state"`
	// For a running macro, the milliseconds until its last event.
	RemainingMs int `json:"remaining_ms,omitempty"`
	// What the events leave down once the last of them has gone out, which the macro then holds.
	Holds []string `json:"holds,omitempty"`
	// For a macro that only holds something, in a result that names it: the seconds it goes on holding without a
	// further call on the window. Every such result starts them again.
	HoldS int `json:"hold_s,omitempty"`
	// For an ended macro: done, released, expired, session_end, or what ended its input, such as input_paused,
	// device_replaced or disconnected.
	Ended string `json:"ended,omitempty"`
	// The presses of the call's actions that were not sent because the macro held the key or the button.
	Swallowed int `json:"swallowed,omitempty"`
	// The events that the macro skipped since the window's last result: its moves to a point after the window was
	// resized, and the presses and scrolls that followed them.
	Skipped int `json:"skipped,omitempty"`
}

func (m *macroOut) text() string {
	if m == nil {
		return ""
	}
	holds := ""
	if len(m.Holds) > 0 {
		holds = " " + strings.Join(m.Holds, ", ")
	}
	text := ""
	switch m.State {
	case "running":
		text = fmt.Sprintf("macro running, %s left", formatSeconds(m.RemainingMs))
		if holds != "" {
			text += ", then holds" + holds
		}
	case "holding":
		text = "macro holds" + holds
		// The time tells that the hold ends by itself, and that it is counted from the call and not from the press.
		if m.HoldS > 0 {
			text += fmt.Sprintf(" for %d s after this call", m.HoldS)
		}
	default:
		text = "macro ended: " + map[string]string{"done": "all events sent", "released": "released", "expired": "its hold ran out and was released", "session_end": "the session ended",
			"input_paused": "the plugin paused input to the window", "device_replaced": "the window was resized, and a button that the macro held or was pressing did not outlast it",
			"disconnected": "the window closed or another sender took its socket", "stalled": "the plugin or the macro's sender stopped answering", "failed": "an event could not be sent"}[m.Ended]
		if strings.HasSuffix(text, ": ") {
			text += m.Ended
		}
	}
	if m.Skipped > 0 {
		text += fmt.Sprintf(", %d %s skipped as the window was resized", m.Skipped, map[bool]string{true: "event", false: "events"}[m.Skipped == 1])
	}
	if m.Swallowed > 0 {
		text += fmt.Sprintf(", %d %s of this call not sent as the macro held it", m.Swallowed, map[bool]string{true: "press", false: "presses"}[m.Swallowed == 1])
	}
	return text
}

func formatSeconds(ms int) string {
	if ms < 10000 {
		return strconv.FormatFloat(float64(ms/100)/10, 'f', 1, 64) + " s"
	}
	return strconv.Itoa(ms/1000) + " s"
}

// macroOn is this session's macro on the window, or nil.
func (s *Server) macroOn(window, stableID string) *macroRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.macros[window]; m != nil && m.stableID == stableID {
		return m
	}
	return nil
}

// macroOfApp is a macro of this session on another window of the app, whose send lock it keeps, or nil.
func (s *Server) macroOfApp(window string, pid int, xwayland bool) *macroRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.macros {
		if m.window != window && s.sendLockPath(m.pid, m.xwayland).String() == s.sendLockPath(pid, xwayland).String() {
			return m
		}
	}
	return nil
}

// macroHolds is the error of input that a macro's locks keep out.
func macroHolds(window string, m *macroRun) *toolError {
	state := "is ending"
	if status := m.status(); status != nil {
		state = strings.TrimPrefix(status.text(), "macro ")
	}
	return &toolError{Code: "busy", Message: fmt.Sprintf("a macro on window %s of the same app %s, and an app takes input to one of its windows at a time", m.window, state),
		Hint: fmt.Sprintf("Nothing was sent to %s. Wait for the macro, with a macro call without events on %s, or end it with release on %s. A separate instance of the app takes input at the same time.", window, m.window, m.window)}
}

// enter waits for the turn of a call of the session on the macro's window, until ctx ends or the macro has ended.
func (m *macroRun) enter(ctx context.Context) error {
	select {
	case <-m.calls:
		// The turn of a macro that has ended is none: the caller goes on without it.
		select {
		case <-m.closed:
			m.leave()
			return errMacroGone
		default:
			return nil
		}
	case <-m.closed:
		return errMacroGone
	case <-ctx.Done():
		return ctx.Err()
	}
}

// leave ends the turn that enter gave.
func (m *macroRun) leave() {
	m.calls <- struct{}{}
	// The watcher ends a macro that is done only between the session's calls, see watchMacro.
	m.mu.Lock()
	close(m.told)
	m.told = make(chan struct{})
	m.mu.Unlock()
}

// begin notes a call that sends through the stream, under which the macro does not end, and done its end, which
// counts as a call on the window and lets the macro be followed to its end again.
func (m *macroRun) begin() {
	m.mu.Lock()
	m.sending++
	m.mu.Unlock()
}

func (m *macroRun) done() {
	m.mu.Lock()
	m.sending--
	m.touched = time.Now()
	close(m.told)
	m.told = make(chan struct{})
	m.mu.Unlock()
}

// escapeWord writes a word of a stream's line.
func escapeWord(word string) string {
	if word == "" {
		return `\0`
	}
	return strings.NewReplacer(`\`, `\\`, " ", `\s`, "\n", `\n`, "\t", `\t`, "\r", `\r`).Replace(word)
}

// startMacro starts the stream of a macro on the window, which takes over the locks, and waits until it has connected.
func (s *Server) startMacro(ctx context.Context, r *actRequest, st hypr.State, locale string, locks []*fileLock) (*macroRun, error) {
	args := []string{"--socket", *st.Socket, "--stream"}
	if locale != "" {
		args = append(args, "--locale", locale)
	}
	// The call that starts the macro has its turn, and is sending.
	m := &macroRun{window: r.window, stableID: st.StableID, pid: r.pid, xwayland: st.XWayland, leases: st.Capabilities.Lease, locks: locks, replies: map[int]chan streamLine{}, syncs: make(chan int, 4),
		calls: make(chan struct{}, 1), told: make(chan struct{}), exited: make(chan struct{}), closed: make(chan struct{}), touched: time.Now(), sending: 1}
	m.cmd = exec.Command(s.cfg.Input, args...)
	m.cmd.Stderr = &m.stderr
	stdin, err := m.cmd.StdinPipe()
	if err != nil {
		return nil, &startError{err: err}
	}
	stdout, err := m.cmd.StdoutPipe()
	if err != nil {
		return nil, &startError{err: err}
	}
	if err := m.cmd.Start(); err != nil {
		return nil, &startError{err: err}
	}
	m.stdin = stdin
	ready := make(chan streamLine, 1)
	go m.read(stdout, ready)
	startCtx, cancel := context.WithTimeout(ctx, macroStart)
	defer cancel()
	select {
	case line := <-ready:
		if !line.Ready {
			// A stream that cannot connect reports as a batch that sent nothing does.
			m.end("failed")
			reply := line.senderReply
			if reply.Error == nil {
				return nil, &toolError{Code: "internal", Message: "hyprmasq-input --stream did not start: " + strings.TrimSpace(m.stderr.String()), Hint: "Retry once; if it fails again, tell the user."}
			}
			return nil, &toolError{Code: reply.Error.Code, Message: "the macro's sender could not start: " + reply.Error.Message, Hint: "Nothing was sent. Retry once; if it fails again, tell the user."}
		}
	case <-m.exited:
		m.end("failed")
		return nil, &toolError{Code: "internal", Message: "hyprmasq-input --stream ended before it connected: " + strings.TrimSpace(m.stderr.String()),
			Hint: "Tell the user that hyprmasq-input cannot be started with --stream; see the --input option of hyprmasq-mcp."}
	case <-startCtx.Done():
		m.end("failed")
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return nil, deadlineWhileSending("none", r.deadline)
		case ctx.Err() != nil:
			return nil, errCancelled
		}
		return nil, &toolError{Code: "internal", Message: "hyprmasq-input --stream did not connect in time", Hint: "Retry once; if it fails again, tell the user."}
	}
	s.mu.Lock()
	s.macros[m.window] = m
	s.mu.Unlock()
	go s.watchMacro(m)
	return m, nil
}

// read takes the lines of the stream until it ends: the first goes to ready, a batch's outcome to its caller, a sync to
// the batch that runs, and what a line tells of the timeline to whoever waits for it.
func (m *macroRun) read(stdout io.Reader, ready chan<- streamLine) {
	lines := bufio.NewScanner(stdout)
	lines.Buffer(nil, 1<<20)
	first := true
	for lines.Scan() {
		var line streamLine
		if json.Unmarshal(lines.Bytes(), &line) != nil {
			continue
		}
		if first {
			first = false
			ready <- line
			if !line.Ready {
				continue
			}
		}
		m.mu.Lock()
		if line.Timeline != nil {
			m.timeline = *line.Timeline
			m.failed = m.failed || line.Timeline.Error != nil
			close(m.told)
			m.told = make(chan struct{})
		}
		if line.Ended != "" {
			m.ended = line.Ended
		}
		var reply chan streamLine
		if line.ID != nil {
			reply = m.replies[*line.ID]
			delete(m.replies, *line.ID)
		}
		m.mu.Unlock()
		switch {
		case reply != nil:
			reply <- line
		case line.Sync != nil:
			select {
			case m.syncs <- *line.Sync:
			default:
			}
		}
	}
	io.Copy(io.Discard, stdout)
	m.cmd.Wait()
	m.mu.Lock()
	if m.ended == "" {
		m.ended = "disconnected"
		if m.stopped != "" {
			m.ended = m.stopped
		}
	}
	// A batch that waits for its outcome gets none.
	for id, reply := range m.replies {
		close(reply)
		delete(m.replies, id)
	}
	close(m.told)
	m.told = make(chan struct{})
	m.mu.Unlock()
	close(m.exited)
}

// run sends a batch to the stream and returns its outcome, as runSender does for a sender of its own. When ctx ends,
// or answer returns false at a sync, the batch is cancelled, and the macro goes on.
func (m *macroRun) run(ctx context.Context, words []string, budget time.Duration, answer func(step int) (string, bool)) (streamLine, error) {
	m.batch.Lock()
	defer m.batch.Unlock()
	m.mu.Lock()
	if m.ended != "" {
		m.mu.Unlock()
		return streamLine{}, errMacroGone
	}
	m.nextID++
	id := m.nextID
	reply := make(chan streamLine, 1)
	m.replies[id] = reply
	m.mu.Unlock()
	// The syncs of an earlier batch that nobody took.
	for len(m.syncs) > 0 {
		<-m.syncs
	}
	line := []string{"run", strconv.Itoa(id), "-"}
	if budget > 0 {
		line[2] = strconv.FormatInt(budget.Milliseconds(), 10)
	}
	for _, word := range words {
		line = append(line, escapeWord(word))
	}
	if _, err := io.WriteString(m.stdin, strings.Join(line, " ")+"\n"); err != nil {
		// It ended, or is ending, as a macro does whose last event has gone out.
		m.mu.Lock()
		delete(m.replies, id)
		m.mu.Unlock()
		return streamLine{}, errMacroGone
	}
	done, cancelled := ctx.Done(), false
	cancel := func() {
		if !cancelled {
			cancelled = true
			io.WriteString(m.stdin, "cancel\n")
		}
	}
	var kill <-chan time.Time
	for {
		select {
		case line, ok := <-reply:
			if !ok {
				return streamLine{}, errors.New("the macro's sender ended before the batch's outcome")
			}
			return line, nil
		case step := <-m.syncs:
			if cancelled {
				continue
			}
			word, goOn := "", true
			if answer != nil {
				word, goOn = answer(step)
			}
			if !goOn {
				cancel()
				continue
			}
			if word != "" {
				word = " " + word
			}
			fmt.Fprintf(m.stdin, "%d%s\n", step, word)
		case <-done:
			done = nil
			cancel()
			// The batch reports within the sender's CANCEL_MS. One that does not hangs, and ends the macro with it.
			kill = time.After(senderKillDelay)
		case <-kill:
			m.cmd.Process.Kill()
		}
	}
}

// errMacroGone means that the macro's sender had ended before it took a batch, so nothing was sent.
var errMacroGone = errors.New("the macro's sender has ended")

// runBeside runs a batch of act through the sender of the window's macro, and notes the presses that were not sent
// because the macro held their key or button.
func (s *Server) runBeside(ctx context.Context, r *actRequest, steps []inputStep, budget time.Duration, answer func(step int) (string, bool)) (senderReply, error) {
	var words []string
	for _, step := range steps {
		words = append(words, step.Argv...)
	}
	m := r.running
	m.mu.Lock()
	before := m.timeline.Swallowed
	m.mu.Unlock()
	// The macro lives for as long as the batch runs: its last event or the end of its hold would end the batch too.
	m.begin()
	defer m.done()
	line, err := m.run(ctx, words, budget, answer)
	if err != nil {
		return senderReply{}, err
	}
	if line.Timeline != nil {
		r.swallowed += line.Timeline.Swallowed - before
	}
	reply := line.senderReply
	if reply.Error == nil && !reply.OK {
		reply.Error = &struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}{Code: "internal", Message: "the macro's sender gave no reason"}
	}
	return reply, nil
}

// status is what a result tells of the macro now.
func (m *macroRun) status() *macroOut {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *macroRun) statusLocked() *macroOut {
	m.reconcile()
	out := &macroOut{State: "holding", Holds: slices.Clone(m.holds)}
	switch {
	case m.ended != "":
		// It let go of everything.
		out.State, out.Ended, out.Holds = "ended", m.ended, nil
	case time.Now().Before(m.until) || m.timeline.Pending > 0:
		out.State, out.RemainingMs = "running", int(max(0, time.Until(m.until)).Milliseconds())
	case len(out.Holds) == 0:
		// Its last event has gone out and it holds nothing: it is ending, which needs no word.
		return nil
	}
	return out
}

// waitClosed waits until the macro has ended and given its locks back, for as long as its end may take: a renewal of
// the lease that its watcher waits for, and the end of its stream.
func (m *macroRun) waitClosed() {
	select {
	case <-m.closed:
	case <-time.After(requestTimeout + 2*macroEnd):
	}
}

// touch notes a call of the session on the window, from which a macro that only holds something counts its time.
func (m *macroRun) touch() {
	m.mu.Lock()
	m.touched = time.Now()
	m.mu.Unlock()
}

// waitIdle waits until the stream has told that every scheduled event went out and the time of the last of them has
// come, the stream has ended, or ctx ends. The time is the server's own count, which runs a moment behind the stream's,
// and finished goes by both.
func (m *macroRun) waitIdle(ctx context.Context) {
	for {
		m.mu.Lock()
		ended, told := m.ended != "", m.told
		idle, early := m.timeline.Pending == 0 && m.timeline.Done == m.timeline.Total, time.Until(m.until)
		m.mu.Unlock()
		if ended || (idle && early <= 0) {
			return
		}
		var due <-chan time.Time
		if idle {
			due = time.After(early)
		}
		select {
		case <-told:
		case <-due:
		case <-m.exited:
		case <-ctx.Done():
			return
		}
	}
}

// end ends the macro: its stream lets go of everything when its input ends. why is the word for it, unless the stream
// ended by itself before.
func (m *macroRun) end(why string) {
	m.mu.Lock()
	if m.stopped == "" {
		m.stopped = why
	}
	if m.expiry != nil {
		m.expiry.Stop()
	}
	m.mu.Unlock()
	if m.stdin != nil {
		m.stdin.Close()
	}
	select {
	case <-m.exited:
	case <-time.After(macroEnd):
		m.cmd.Process.Kill()
		<-m.exited
	}
}

// watchMacro follows a macro to its end. Once its events have gone out and it holds nothing, it ends. While it only
// holds something, it ends lease-ms after the session's last call on the window, as the focus lease does. When its
// stream has ended, the locks go back and the next result of the window tells why.
func (s *Server) watchMacro(m *macroRun) {
	hold := time.Duration(s.cfg.LeaseMs) * time.Millisecond
	// The lease keeps the window's emulated focus between the events, as it does between the calls of act, so it is
	// renewed for as long as the macro lives.
	renew := time.Now().Add(hold / 2)
	// The watcher has the session's turn on the window: a macro that is done or whose hold ran out ends only between
	// the session's calls, so that none of them finds its sender gone or its locks free in the middle.
	token := false
	defer func() {
		if token {
			m.leave()
		}
	}()
	for {
		if m.leases && !time.Now().Before(renew) && !m.ending() && !s.stopping() {
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			lease, err := s.hypr.Lease(ctx, m.window, s.cfg.LeaseMs, s.owner)
			cancel()
			s.leaseAnswered(m.window, lease.Held, err)
			renew = time.Now().Add(hold / 2)
		}
		m.mu.Lock()
		ended, told := m.ended != "", m.told
		sent := m.sending == 0 && m.timeline.Pending == 0 && m.timeline.Done == m.timeline.Total
		// The server's own count of the last event's time runs a moment behind the stream's.
		early := time.Until(m.until)
		idle := sent && early <= 0
		holding := m.timeline.HeldKeys+m.timeline.HeldButtons > 0
		left := time.Until(m.touched.Add(hold))
		failed := m.failed
		// The stream has not told that the last event went out, long after it was due.
		overdue := m.sending == 0 && !idle && time.Since(m.until) > macroOverdue
		m.mu.Unlock()
		if ended {
			break
		}
		// The stream tells of its timeline when the last event has gone out, and until then nothing changes.
		sleep, why := time.Second, ""
		switch {
		case failed:
			why = "failed"
		case overdue:
			why = "stalled"
		case idle && !holding:
			why = "done"
		case idle && left <= 0:
			why = "expired"
		case idle:
			sleep = left
		case sent:
			sleep = early
		}
		if why == "done" || why == "expired" {
			select {
			case <-m.calls:
				token = true
			default:
				// A call of the session runs, and its end wakes the watcher, see leave.
				why = ""
			}
		}
		if token && why != "" {
			// The call before may have changed what the macro has to do.
			m.mu.Lock()
			still := m.sending == 0 && m.timeline.Pending == 0 && m.timeline.Done == m.timeline.Total && !time.Now().Before(m.until)
			m.mu.Unlock()
			if !still {
				token = false
				m.leave()
				continue
			}
		}
		if why != "" {
			// It returns once the stream has ended.
			m.end(why)
			continue
		}
		// The lease is renewed in time, whatever its length, also while the session's calls put the end of a hold off.
		if m.leases {
			sleep = max(10*time.Millisecond, min(sleep, time.Until(renew)))
		}
		wake := time.After(sleep)
		select {
		case <-told:
		case <-wake:
		case <-m.exited:
		}
	}
	// The stream's process is gone before another sender may connect to the window.
	select {
	case <-m.exited:
	case <-time.After(macroEnd):
		m.cmd.Process.Kill()
		<-m.exited
	}
	// The notes go first, the macro is then no longer the window's, and its locks are free last: a call that waits
	// for a lock reads no note of a macro that is gone, and whoever takes the lock finds no macro.
	for _, lock := range m.locks {
		lock.note("")
	}
	s.mu.Lock()
	if s.macros[m.window] == m {
		delete(s.macros, m.window)
	}
	m.mu.Lock()
	ended, skipped, told, handBack := m.statusLocked(), m.timeline.Skipped-m.skippedTold, m.endTold, m.handBack
	m.mu.Unlock()
	// A macro that the session ended itself, by a release, a cancelled call or with its last event, needs no word in
	// a later result, and neither does one whose end a result has told already. The events that it skipped do.
	own := ended == nil || ended.Ended == "done" || ended.Ended == "released" || ended.Ended == "cancelled" || ended.Ended == "session_end"
	if ended != nil && (skipped > 0 || !own && !told) {
		ended.Skipped = skipped
		s.macroEnded[m.window+" "+m.stableID] = ended
	}
	s.mu.Unlock()
	for i, lock := range m.locks {
		// The window's lock is the first.
		if i == 0 && handBack {
			m.handed = lock
			continue
		}
		lock.release()
	}
	close(m.closed)
}

// ending tells whether the macro is ending or has ended, so that it takes no more input.
func (m *macroRun) ending() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ended != "" || m.stopped != ""
}

// finished ends a macro whose events have all gone out and that holds nothing, and waits until it has given its locks
// back, so that the session's next call on the window finds none. Otherwise the macro lives on. With keep, the call
// goes on with the window, as to wait for it and to capture it: it gets the window's lock back in place of its
// release, which finished then returns.
func (m *macroRun) finished(keep bool) *fileLock {
	m.mu.Lock()
	idle := m.ended != "" || (m.timeline.Pending == 0 && m.timeline.Done == m.timeline.Total && !time.Now().Before(m.until) && m.timeline.HeldKeys+m.timeline.HeldButtons == 0)
	m.handBack = m.handBack || (idle && keep)
	m.mu.Unlock()
	if !idle {
		return nil
	}
	m.end("done")
	// The end of the stream is bounded, and the lock that it hands back must not be left behind.
	<-m.closed
	if !keep {
		return nil
	}
	return m.handed
}

// macroStatus is what a result of the window tells of its macro: the one that runs, or once, one that has ended since
// the last result and not by the session's own doing.
func (s *Server) macroStatus(window, stableID string) *macroOut {
	if m := s.macroOn(window, stableID); m != nil {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.touched = time.Now()
		out, skipped := m.statusLocked(), m.timeline.Skipped-m.skippedTold
		m.skippedTold = m.timeline.Skipped
		// Also for a macro that is ending without a word otherwise.
		if out == nil && skipped > 0 {
			out = &macroOut{State: "ended", Ended: "done"}
		}
		if out != nil {
			out.Skipped = skipped
			if out.State == "holding" {
				out.HoldS = s.cfg.LeaseMs / 1000
			}
			m.endTold = m.endTold || out.State == "ended"
		}
		return out
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := window + " " + stableID
	out := s.macroEnded[key]
	delete(s.macroEnded, key)
	return out
}

// endMacros ends every macro of the session, when it ends.
func (s *Server) endMacros() {
	s.mu.Lock()
	macros := make([]*macroRun, 0, len(s.macros))
	for _, m := range s.macros {
		macros = append(macros, m)
	}
	s.mu.Unlock()
	var wait sync.WaitGroup
	for _, m := range macros {
		wait.Add(1)
		go func() {
			defer wait.Done()
			m.end("session_end")
			// Its locks and their notes are gone before the server is.
			m.waitClosed()
		}()
	}
	wait.Wait()
}

// sendMacro sends the events of a macro call to the window's macro, which it starts if there is none, and for a call
// that does not detach waits until the last of them has gone out. windowLock is the lock that act took for a window
// without a macro, which a new macro keeps: kept tells that it did.
func (s *Server) sendMacro(clientCtx, sendCtx context.Context, r *actRequest, sh *shot, st hypr.State, m *macroRun, windowLock *fileLock, windows []hypr.Window, start time.Time,
	p *progress) (cur hypr.State, kept bool, err error) {
	cur = st
	if m == nil {
		if other := s.macroOfApp(r.window, r.pid, st.XWayland); other != nil {
			return cur, false, macroHolds(r.window, other)
		}
		p.set("waiting for input to other windows of the same app")
		sendLock, err := acquireLock(sendCtx, s.sendLockPath(r.pid, st.XWayland))
		if err != nil {
			return cur, false, lockError(clientCtx, err, start, "the send lock, held by a call on another window of the same app")
		}
		if cur, err = s.sendable(clientCtx, sendCtx, r, sh, st); err != nil {
			sendLock.release()
			return cur, false, err
		}
		// The sender types what act sends beside the macro, through the Compose table of the window's locale.
		locale := s.windowLocale(windows, r.window, st.StableID)
		if m, err = s.startMacro(sendCtx, r, cur, locale.name, []*fileLock{windowLock, sendLock}); err != nil {
			sendLock.release()
			return cur, false, err
		}
		kept, r.started = true, m
	} else {
		if cur, err = s.sendable(clientCtx, sendCtx, r, sh, st); err != nil {
			return cur, false, err
		}
		m.begin()
	}
	// What the call checked before it waited for its turn, checked on the window as it is now.
	m.mu.Lock()
	pending := max(0, time.Until(m.until))
	m.mu.Unlock()
	if err := s.macroSendable(r, sh, cur, sendCtx, pending); err != nil {
		m.done()
		// A macro that the call started has nothing to do, and ends.
		m.finished(false)
		return cur, kept, err
	}
	// Once the events are scheduled, or were refused, the macro is followed to its end again: one that this call
	// started and that got nothing to do ends at once.
	sent := false
	defer func() {
		if !sent {
			m.done()
		}
	}()
	p.set("sending the macro's events")
	// The lease keeps the emulated focus that the events give, also between them.
	before, read := cur.Lease, time.Now()
	s.renewLease(sendCtx, r.window, cur.Capabilities)
	line, err := m.run(sendCtx, r.macro.words(sh), 0, nil)
	switch {
	case clientCtx.Err() != nil:
		// The call's events may be scheduled or not, and a cancelled call leaves nothing running.
		sent = true
		m.done()
		s.cancelMacro(m)
		return cur, kept, errCancelled
	case err != nil:
		return cur, kept, &toolError{Code: "internal", Message: err.Error(), Hint: "The macro ended. Look at the window, and start the macro again if it is still needed."}
	case line.Error != nil:
		// Events that fail their checks are not scheduled, and a macro that has nothing else to do ends.
		// As after a batch of act that sent nothing: a lease that the call took for its events goes back, while the
		// macro that the call started, and has nothing to do, still keeps the window from other calls.
		if kept && cur.Capabilities.Lease {
			s.restoreLease(clientCtx, r.window, before, read)
		}
		sent = true
		m.done()
		m.finished(false)
		code, message := line.Error.Code, line.Error.Message
		if line.Timeline != nil && line.Timeline.FailedIndex != nil {
			message = fmt.Sprintf("events[%d]: %s", *line.Timeline.FailedIndex, message)
		}
		if code == "cannot_type" {
			code = "invalid_arguments"
		}
		return cur, kept, &toolError{Code: code, Message: message, Hint: "None of the call's events was scheduled. Fix the event and send them again."}
	}
	m.mu.Lock()
	now := time.Now()
	m.schedule(now, r.macro.changes(now))
	if until := now.Add(r.macro.end()); until.After(m.until) {
		m.until = until
	}
	note := fmt.Sprintf("macro %s %d", m.window, m.until.UnixMilli())
	if len(m.holds) > 0 {
		// It holds something for as long as the session keeps calling the window.
		note = fmt.Sprintf("macro %s 0", m.window)
	}
	m.mu.Unlock()
	for _, lock := range m.locks {
		lock.note(note)
	}
	sent = true
	m.done()
	if !r.macro.detach {
		p.set("waiting for the macro's last event")
		m.waitIdle(sendCtx)
		if clientCtx.Err() != nil {
			s.cancelMacro(m)
			return cur, kept, errCancelled
		}
		// The deadline came first, and the macro goes on.
		if status := m.status(); status != nil && status.State == "running" {
			r.cutShort = true
		} else if lock := m.finished(true); lock != nil {
			r.handed = lock
		}
	}
	return cur, kept, nil
}

// macroSendable checks a macro call's events against the window right before they are sent: the size that its points
// were read at, the capability to hold, and for a call that waits for its events, the time that is left for them.
func (s *Server) macroSendable(r *actRequest, sh *shot, cur hypr.State, sendCtx context.Context, pending time.Duration) error {
	if sh != nil && r.macro.hasCoordinates() && cur.Size != sh.Size {
		return &toolError{Code: "stale_shot", Message: fmt.Sprintf("the window was resized from %s to %s since shot %s", formatSize(sh.Size), formatSize(cur.Size), sh.ID),
			Hint: hintScreenshot, ShotHint: hintScreenshotShot}
	}
	if err := checkMacro(r.macro, sh, cur.Capabilities, r.window); err != nil {
		return err
	}
	// The call waits for the macro's last event, which may be one of an earlier call.
	if by, ok := sendCtx.Deadline(); ok && !r.macro.detach && len(r.macro.events) > 0 {
		last := max(r.macro.end(), pending)
		if need, left := last+macroSlack, time.Until(by); need > left {
			return &toolError{Code: "deadline",
				Message: fmt.Sprintf("the call waits for the macro's last event, %s from now, and %d ms were left after waiting for other calls", formatSeconds(int(last.Milliseconds())), max(0, left.Milliseconds())),
				Hint:    "Nothing was sent. Send the events with detach true, or first wait for the macro with a call without events."}
		}
	}
	return nil
}

// cancelMacro ends the macro of a macro call that was cancelled, which lets go of everything: a call that the user
// stops leaves nothing running and nothing held.
func (s *Server) cancelMacro(m *macroRun) {
	m.end("cancelled")
	select {
	case <-m.closed:
	case <-time.After(macroEnd):
	}
}

// macroTool runs the macro tool: a macro call is an act whose input is the events, and whose wait and shot come after
// the last of them, or for a call that detaches or only asks after a running macro, right away.
func (s *Server) macroTool(ctx context.Context, c *call) *mcp.CallToolResult {
	start := time.Now()
	var args macroArgs
	fail := func(err error) *mcp.CallToolResult {
		return errorResult(asToolError(err), &actOut{Actions: &actionsOut{Delivery: "none"}, NewWindows: []newWindowOut{}}, nil, nil)
	}
	if err := c.decode(&args); err != nil {
		return fail(err)
	}
	window := args.Window
	var err error
	if window != "" || args.Shot == "" {
		if window, err = canonicalWindow(window); err != nil {
			return fail(err)
		}
	}
	deadlineMs, err := intArg(args.DeadlineMs, int(defaultDeadline/time.Millisecond), int(captureReserve/time.Millisecond), int(maxDeadline/time.Millisecond), "deadline_ms")
	if err != nil {
		return fail(err)
	}
	maxMs := s.cfg.MacroMaxMs
	if maxMs <= 0 {
		maxMs = defaultMacroMaxMs
	}
	events, err := parseMacroEvents(args.Events, maxMs)
	if err != nil {
		return fail(err)
	}
	r := &actRequest{window: window, shotID: args.Shot, expectChange: len(events) > 0, expectMs: 1000, quietMs: 200, deadline: time.Duration(deadlineMs) * time.Millisecond,
		captureMode: "changes", macro: &macroRequest{events: events, detach: args.Detach}}
	if r.macro.hasCoordinates() && r.shotID == "" {
		return fail(invalidf("a move names a point of a shot, so the call needs shot"))
	}
	if !args.Detach && len(events) > 0 && r.macro.end()+macroSlack > inputTime(r.deadline) {
		return fail(&toolError{Code: "invalid_arguments", Message: fmt.Sprintf("the events take %s, more than a call with deadline_ms %d waits for", formatSeconds(int(r.macro.end().Milliseconds())), deadlineMs),
			Hint: "Send them with detach true, which returns at once. A macro call without events waits for the macro later, and screenshot shows the window meanwhile. Nothing was sent."})
	}
	p := c.startProgress(ctx, r.deadline)
	defer p.stop()
	res := s.act(ctx, r, start, p)
	// A macro call that is cancelled leaves nothing running and nothing held, also when it was cancelled in its wait
	// for the window or its capture, after its events had been scheduled.
	if ctx.Err() != nil {
		if m := r.running; m != nil {
			s.cancelMacro(m)
		} else if m := r.started; m != nil {
			s.cancelMacro(m)
		}
	}
	return res
}

// lockHeld is the error of a lock that a macro of another session keeps for longer than the call can wait.
type lockHeld struct {
	window string
	until  time.Time
}

func (e *lockHeld) Error() string {
	if e.until.IsZero() {
		return fmt.Sprintf("a macro of another session holds something down on window %s", e.window)
	}
	return fmt.Sprintf("a macro of another session runs on window %s for another %s", e.window, formatSeconds(int(time.Until(e.until).Milliseconds())))
}

// note writes what a waiting call reads of the lock's holder into the lock file, or clears it.
func (l *fileLock) note(text string) {
	if l == nil {
		return
	}
	l.file.Truncate(0)
	if text != "" {
		l.file.WriteAt([]byte(text+"\n"), 0)
	}
}

// readNote reads the note of a lock that another holds: a macro that keeps it until a time, or while it holds
// something, which a call that cannot wait that long does not wait for.
func readNote(f interface {
	ReadAt([]byte, int64) (int, error)
}, by time.Time) error {
	buffer := make([]byte, 256)
	n, _ := f.ReadAt(buffer, 0)
	fields := strings.Fields(string(buffer[:n]))
	if len(fields) != 3 || fields[0] != "macro" {
		return nil
	}
	ms, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return nil
	}
	if ms == 0 {
		return &lockHeld{window: fields[1]}
	}
	if until := time.UnixMilli(ms); by.IsZero() || until.After(by) {
		return &lockHeld{window: fields[1], until: until}
	}
	return nil
}
