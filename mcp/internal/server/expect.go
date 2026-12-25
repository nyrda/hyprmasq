package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// What an agent expects its input to do, with act's expect: any of the outcomes that it lists. act cannot tell what a
// click is meant to do, so without the list it watches for a late redraw and a late window after every one that settled.
// Once an expected outcome has come, the call returns without that watch. When none comes, it waits as long as without
// the list, or longer for a window, see expectedWindowGrace, and the result says so.
const (
	// The input opens a window: the call ends once one from the target has mapped, and its shot waits until it has drawn.
	expectWindow = "window"
	// The target closes: the call ends then.
	expectCloses = "closes"
	// The target redraws: the call ends once it has settled, unless a window or a close may come too, since a button
	// often redraws before its dialog opens or closes.
	expectHere = "here"
	// The input changes nothing that shows: the call waits for no redraw, and only until the window is quiet.
	expectNothing = "nothing"
)

// How long act goes on after its wait for a window that the call expects, when neither a redraw of the target nor
// nothing at all is as good. The portal's file chooser mapped 1.8 to 3.9 s after the start of the act that opened it
// in the benchmark, and a call of windows that waits for it takes the agent another round. A window that does not
// come costs the call this time.
const expectedWindowGrace = 3 * time.Second

var expectOutcomes = []string{expectHere, expectWindow, expectCloses, expectNothing}

// expected is the outcomes that a call lists, or empty.
type expected []string

func (x expected) has(outcome string) bool { return slices.Contains(x, outcome) }

// watches tells whether the call watches for a window or the target's close, also after input that act does not take to
// open one.
func (x expected) watches() bool { return x.has(expectWindow) || x.has(expectCloses) }

// parseExpect reads act's expect: an array of outcomes, or one as a string. An empty array is as good as none: some
// models fill in every optional argument, and input that changes nothing is said with nothing.
func parseExpect(raw json.RawMessage) (expected, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var one string
	var x expected
	if json.Unmarshal(raw, &one) == nil {
		x = expected{one}
	} else if err := json.Unmarshal(raw, (*[]string)(&x)); err != nil {
		return nil, invalidf(`expect must be an array such as ["window","here"]`)
	}
	for _, outcome := range x {
		if !slices.Contains(expectOutcomes, outcome) {
			return nil, invalidf("expect takes %s, not %q", strings.Join(expectOutcomes, ", "), outcome)
		}
	}
	return x, nil
}

// settledAsExpected tells whether the wait's end is all that the call expects, so that it returns without a watch.
// lastDrawn tells that the window drew the answer to the call's last action, see lastInputDrew.
func (x expected) settledAsExpected(w *waitOut, lastDrawn bool) bool {
	return w != nil && w.Ended == "quiet" && !x.watches() && (x.has(expectNothing) || x.has(expectHere) && w.RedrawObserved && lastDrawn)
}

// lastWait is the call for its last wait: one that expects nothing waits for no redraw there. The waits before a scroll
// and between the steps of a page scroll need theirs all the same, since they decide whether and how the scroll goes on.
func (r *actRequest) lastWait() *actRequest {
	if !r.noRedraw {
		return r
	}
	last := *r
	last.expectChange = false
	return &last
}

// lastInput is the index of the call's last action that is no pause, or -1.
func (r *actRequest) lastInput() int {
	for i := len(r.batch) - 1; i >= 0; i-- {
		if r.batch[i].Kind != "pause" {
			return i
		}
	}
	return -1
}

// lastInputDrew tells whether the redraw that the wait saw is the window's answer to the call's last action, for a call
// that expects a redraw and nothing else. The wait counts from before the batch, so in a click and a key, the click's
// redraw ends its change phase, and the key's answer may still come. Unless the last action is all that the call has, the
// window has to have settled right before it, see actionsOut.lastBase, and to have drawn more than animation since. That
// is known where act waits for the answer to a click, or before one. A pause before the action counts too: a window may
// draw in it. Text that ends in Enter or Tab draws its characters before the answer to that key. In every case where the
// redraw may belong to earlier input, the call watches as usual.
func (s *Server) lastInputDrew(ctx context.Context, r *actRequest, sent *actionsOut, w *waitOut) bool {
	last := r.lastInput()
	if !r.expect.has(expectHere) || r.expect.watches() || w == nil || w.Ended != "quiet" || !w.RedrawObserved || last < 0 {
		return false
	}
	if a := r.batch[last]; a.Kind == "type" && strings.ContainsAny(a.Text, "\r\n\t") && strings.Trim(a.Text, "\r\n\t") != "" {
		return false
	}
	if last == 0 {
		return true
	}
	// A scroll or motion at the end opens nothing: the watch is for the actions before it.
	if sent == nil || !sent.lastBase.settled || lastKind(r.batch) == "scroll" || lastKind(r.batch) == "move" {
		return false
	}
	drawn, err := s.hypr.Drawn(ctx, r.window, sent.lastBase.commits)
	return err == nil && deref(drawn.SocketID) == sent.lastBase.socket && drawn.CommitsSince > 0 && !drawn.OnlyAnimation
}

// expectedOut tells which of the outcomes that the call expected came.
type expectedOut struct {
	Outcomes []string `json:"outcomes"`
	// The outcomes that came, and empty when none did.
	Met []string `json:"met"`
	// An expected window came, and had closed again by the end of the call.
	gone bool
}

// result tells which of the expected outcomes came, from the result of input that was delivered, or is nil when the
// call expected none.
func (x expected) result(out *actOut, o *outcomeWatch) *expectedOut {
	if len(x) == 0 {
		return nil
	}
	e := &expectedOut{Outcomes: x, Met: []string{}, gone: o != nil && o.gone}
	opened := slices.ContainsFunc(out.NewWindows, func(w newWindowOut) bool { return w.opened })
	if x.has(expectWindow) && o.opened(out.NewWindows) {
		e.Met = append(e.Met, expectWindow)
	}
	if x.has(expectCloses) && out.WindowClosed {
		e.Met = append(e.Met, expectCloses)
	}
	// The actions before a scroll at the end of the batch, and the steps of a page scroll, have waits of their own.
	redrew := out.Wait != nil && out.Wait.RedrawObserved || out.BeforeScroll != nil && out.BeforeScroll.Wait != nil && out.BeforeScroll.Wait.RedrawObserved ||
		out.Scroll != nil && out.Scroll.redrew
	if x.has(expectHere) && redrew {
		e.Met = append(e.Met, expectHere)
	}
	waited := out.Wait != nil && (out.Wait.Ended == "quiet" || out.Wait.Ended == "no_redraw")
	if x.has(expectNothing) && waited && !redrew && !opened && !e.gone && !out.WindowClosed {
		e.Met = append(e.Met, expectNothing)
	}
	return e
}

// text says that a window or a close that the call expected did not come, when nothing else that it expected did, or is
// "". That nothing was drawn, the wait's part says.
func (e *expectedOut) text() string {
	if e == nil || len(e.Met) > 0 {
		return ""
	}
	x := expected(e.Outcomes)
	switch {
	case x.has(expectWindow) && e.gone:
		return "expected a new window, one came and closed again"
	case x.has(expectWindow) && x.has(expectCloses):
		return "expected a new window or a close, neither came"
	case x.has(expectWindow):
		return "expected a new window, none came"
	case x.has(expectCloses):
		return "expected the window to close, it did not"
	}
	return ""
}

// errOutcome is the cause that ends the context of an outcomeWatch when its outcome has come.
var errOutcome = errors.New("the expected outcome came")

// An outcomeWatch ends its context as soon as a window that the call's input opened has mapped, or the target has
// closed, when the call expects that. It starts right before the input goes out, see startOutcome: until then the call
// waits for locks and for the user, and a window that maps meanwhile is another call's. The parts of a call share it.
type outcomeWatch struct {
	// The call's context, which the watch's own derives from.
	call     context.Context
	stableID string
	// The windows from right before the input.
	before []hypr.Window
	// Set once the watch has started.
	ctx  context.Context
	stop context.CancelCauseFunc
	done chan struct{}
	// What the wait that the outcome ended counted from, for going on with it.
	base  baseline
	drags *int64
	// An expected window had closed again when the call looked.
	gone bool
}

// newOutcomeWatch is the watch for a call that expects a window or a close, not yet started, or nil. before is the
// windows as the call read them, for when they cannot be read right before the input.
func (s *Server) newOutcomeWatch(ctx context.Context, r *actRequest, stableID string, before []hypr.Window) *outcomeWatch {
	if !r.expect.watches() {
		return nil
	}
	return &outcomeWatch{call: ctx, stableID: stableID, before: before}
}

// startOutcome starts the call's watch, unless it has none or an earlier part of the call started it.
func (s *Server) startOutcome(r *actRequest) {
	if o := r.outcome; o != nil && o.ctx == nil {
		s.watchOutcome(r, true)
	}
}

// resumeOutcome starts the watch again after a window that closed again had ended it.
func (s *Server) resumeOutcome(r *actRequest) {
	r.outcome.end()
	s.watchOutcome(r, false)
}

// watchOutcome runs the watch until its outcome has come. first reads the windows that do not count.
func (s *Server) watchOutcome(r *actRequest, first bool) {
	o := r.outcome
	o.done = make(chan struct{})
	o.ctx, o.stop = context.WithCancelCause(o.call)
	// Subscribed before the windows are read, so that no window maps unseen between the two.
	maps := s.watchMaps(o.ctx, false)
	maps.closes = r.expect.has(expectCloses)
	if first {
		if windows, err := s.listWindows(o.ctx); err == nil {
			o.before = windows
		}
	}
	window, pid, launch, closes, opens := r.window, r.pid, r.launch, r.expect.has(expectCloses), r.expect.has(expectWindow)
	watched, stop, done := o.ctx, o.stop, o.done
	deadline, _ := watched.Deadline()
	go func() {
		defer close(done)
		defer maps.close()
		// The windows are listed once at the start, for one that mapped before Hyprland took the subscription, see
		// windowsTool.
		for again := false; !again || maps.next(watched, deadline); again = true {
			windows, err := s.listWindows(watched)
			if err != nil {
				continue
			}
			if closes {
				if w := findWindow(windows, window); w == nil || w.StableID != o.stableID {
					stop(errOutcome)
					return
				}
			}
			if opens && o.opened(s.newWindows(watched, o.before, windows, window, pid, launch)) {
				stop(errOutcome)
				return
			}
		}
	}()
}

// opened tells whether one of the new windows is one that the call's input opened: it came from the target, and was
// not there right before the input.
func (o *outcomeWatch) opened(windows []newWindowOut) bool {
	if o == nil {
		return false
	}
	known := openKeys(o.before)
	return slices.ContainsFunc(windows, func(w newWindowOut) bool { return w.opened && !known[w.Window+"/"+w.StableID] })
}

// lostOutcome tells whether the outcome that ended the watch is no longer there among the windows open now: the window that
// came has closed again, and the target has not closed. It then keeps that a window came.
func (s *Server) lostOutcome(ctx context.Context, r *actRequest, windows []hypr.Window) bool {
	o := r.outcome
	if !o.came() {
		return false
	}
	if w := findWindow(windows, r.window); r.expect.has(expectCloses) && (w == nil || w.StableID != o.stableID) {
		return false
	}
	if o.opened(s.newWindows(ctx, o.before, windows, r.window, r.pid, r.launch)) {
		o.gone = false
		return false
	}
	o.gone = true
	return true
}

// end stops the watch, and returns once it has.
func (o *outcomeWatch) end() {
	if o != nil && o.ctx != nil {
		o.stop(nil)
		<-o.done
	}
}

// context is the context that ends once the outcome has come, or ctx without a watch.
func (o *outcomeWatch) context(ctx context.Context) context.Context {
	if o == nil || o.ctx == nil {
		return ctx
	}
	return o.ctx
}

// came tells whether the outcome ended the watch.
func (o *outcomeWatch) came() bool {
	return o != nil && o.ctx != nil && errors.Is(context.Cause(o.ctx), errOutcome)
}
