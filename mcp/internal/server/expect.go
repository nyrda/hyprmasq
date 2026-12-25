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
func (x expected) settledAsExpected(w *waitOut) bool {
	return w != nil && w.Ended == "quiet" && !x.watches() && (x.has(expectNothing) || x.has(expectHere) && w.RedrawObserved)
}

// expectedOut tells which of the outcomes that the call expected came.
type expectedOut struct {
	Outcomes []string `json:"outcomes"`
	// The outcomes that came, and empty when none did.
	Met []string `json:"met"`
}

// outcome tells which of the expected outcomes came, from the result of input that was delivered, or is nil when the
// call expected none.
func (x expected) outcome(out *actOut) *expectedOut {
	if len(x) == 0 {
		return nil
	}
	e := &expectedOut{Outcomes: x, Met: []string{}}
	if x.has(expectWindow) && slices.ContainsFunc(out.NewWindows, func(w newWindowOut) bool { return w.fromTarget }) {
		e.Met = append(e.Met, expectWindow)
	}
	if x.has(expectCloses) && out.WindowClosed {
		e.Met = append(e.Met, expectCloses)
	}
	redrew := out.Wait != nil && out.Wait.RedrawObserved
	if x.has(expectHere) && redrew {
		e.Met = append(e.Met, expectHere)
	}
	if x.has(expectNothing) && !redrew && !out.WindowClosed {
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
// closed, when the call expects that.
type outcomeWatch struct {
	ctx  context.Context
	stop context.CancelCauseFunc
	done chan struct{}
}

// watchOutcome starts the watch for a call that expects a window or a close, or returns nil. before is the windows from
// before the input, which is sent after the call: a window that maps from then on is seen.
func (s *Server) watchOutcome(ctx context.Context, r *actRequest, stableID string, before []hypr.Window) *outcomeWatch {
	if !r.expect.watches() {
		return nil
	}
	watched, stop := context.WithCancelCause(ctx)
	o := &outcomeWatch{ctx: watched, stop: stop, done: make(chan struct{})}
	maps := s.watchMaps(watched, false)
	maps.closes = r.expect.has(expectCloses)
	deadline, _ := ctx.Deadline()
	go func() {
		defer close(o.done)
		defer maps.close()
		// The windows are listed once at the start, for one that mapped before Hyprland took the subscription, see
		// windowsTool.
		for again := false; !again || maps.next(watched, deadline); again = true {
			windows, err := s.listWindows(watched)
			if err != nil {
				continue
			}
			if r.expect.has(expectCloses) {
				if w := findWindow(windows, r.window); w == nil || w.StableID != stableID {
					stop(errOutcome)
					return
				}
			}
			if r.expect.has(expectWindow) && slices.ContainsFunc(s.newWindows(watched, before, windows, r.window, r.pid, r.launch), func(w newWindowOut) bool { return w.fromTarget }) {
				stop(errOutcome)
				return
			}
		}
	}()
	return o
}

// end stops the watch, and returns once it has.
func (o *outcomeWatch) end() {
	if o != nil {
		o.stop(nil)
		<-o.done
	}
}

// context is the context that ends once the outcome has come, or ctx without a watch.
func (o *outcomeWatch) context(ctx context.Context) context.Context {
	if o == nil {
		return ctx
	}
	return o.ctx
}

// came tells whether the outcome ended the watch.
func (o *outcomeWatch) came() bool {
	return o != nil && errors.Is(context.Cause(o.ctx), errOutcome)
}
