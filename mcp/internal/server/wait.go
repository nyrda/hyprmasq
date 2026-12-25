package server

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// A baseline is a count of the window's commits that a change is measured from.
type baseline struct {
	commits int64
	// The id of the socket it counts for, or "" from a plugin that names none.
	socket string
	// The window had drawn and gone quiet by then: what it draws after it answers later input. See answerClick.
	settled bool
}

// unsettled is the baseline of a wait that did not see the window settle.
func (b baseline) unsettled() baseline {
	b.settled = false
	return b
}

// currentBaseline is the counter of a state with an open socket.
func currentBaseline(st hypr.State) baseline {
	return baseline{commits: *st.Commits, socket: deref(st.SocketID)}
}

// shotBaseline measures a change since a shot. A shot from an earlier socket, which was closed and opened again, was
// taken before the current socket opened, so every commit the current one counted came after it.
func shotBaseline(sh *shot, st hypr.State) baseline {
	cur := currentBaseline(st)
	if sh.SocketID == "" || cur.socket == "" {
		// Without socket ids, a count above the counter can only be of an earlier socket.
		return baseline{commits: min(sh.Commits, cur.commits), socket: cur.socket}
	}
	if sh.SocketID != cur.socket {
		return baseline{socket: cur.socket}
	}
	return baseline{commits: sh.Commits, socket: cur.socket}
}

// socketReplaced tells whether the wait read the counter of a socket that was opened after the baseline was read.
func socketReplaced(base baseline, reply hypr.WaitReply, err error) bool {
	var pe *hypr.Error
	if errors.As(err, &pe) {
		// The counter never falls, so a baseline above it was read from an earlier socket.
		return pe.Code == "invalid_arguments"
	}
	return err == nil && base.socket != "" && reply.SocketID != nil && *reply.SocketID != base.socket
}

// waitForWindow waits for the window to redraw and settle, until sendBy at the latest. A drag-and-drop after the one
// with the id drags keeps it from ending while it goes on, and its end ends the change phase as a redraw does. A busy
// app holds it, see holdsForBusy.
func (s *Server) waitForWindow(ctx context.Context, r *actRequest, base baseline, drags *int64, sendBy time.Time) (*waitOut, error) {
	expect := 0
	if r.expectChange {
		expect = r.expectMs
	}
	out := &waitOut{expectMs: expect}
	var reply hypr.WaitReply
	var err error
	for {
		remaining := time.Until(sendBy).Milliseconds()
		if remaining < 1 {
			out.Ended, out.Summary, out.skipped = "timeout", waitSummary("timeout", false, false), true
			return out, nil
		}
		reply, err = s.wait(ctx, r.window, hypr.WaitArgs{Since: base.commits, ExpectMs: expect, QuietMs: r.quietMs, DeadlineMs: int(remaining), ID: s.waitID(), Drags: drags, HoldBusy: r.holdsForBusy()})
		// A counter of 0 counts from the new socket's start already, but a drag id may be the old socket's.
		if base.commits == 0 && (drags == nil || *drags == 0) || !socketReplaced(base, reply, err) || ctx.Err() != nil {
			break
		}
		// The new socket opened after the baseline was read, so every commit it counted came after it, and every drag.
		base = baseline{}
		if drags != nil {
			drags = ptr(int64(0))
		}
	}
	if err != nil {
		var pe *hypr.Error
		if errors.As(err, &pe) && pe.Code == "window_gone" {
			out.Ended = "window_closed"
			return out, nil
		}
		if ctx.Err() != nil {
			out.Ended = "cancelled"
			return out, nil
		}
		return nil, err
	}
	out = waitResult(reply)
	out.expectMs = expect
	// A reply that came after the cancellation, from a plugin that did not take the cancel in time, ended otherwise.
	if ctx.Err() != nil && out.Ended != "window_closed" {
		out.Ended, out.Summary = "cancelled", ""
	}
	return out, nil
}

// waitForOutcome waits as waitForWindow does, and ends as soon as a window or a close that the call expects has come.
func (s *Server) waitForOutcome(ctx context.Context, r *actRequest, base baseline, drags *int64, sendBy time.Time) (*waitOut, error) {
	start := time.Now()
	if r.outcome != nil {
		r.outcome.base, r.outcome.drags = base, drags
	}
	if r.outcome.came() && ctx.Err() == nil {
		// It came while the batch went out.
		return &waitOut{Ended: "outcome", counter: base.commits, socket: base.socket}, nil
	}
	wait, err := s.waitForWindow(r.outcome.context(ctx), r, base, drags, sendBy)
	if err != nil || wait.Ended != "cancelled" || ctx.Err() != nil || !r.outcome.came() {
		return wait, err
	}
	// The outcome ended the wait. When it is the close, finish finds the window gone.
	wait.Ended, wait.Summary, wait.ElapsedMs = "outcome", "", int(time.Since(start).Milliseconds())
	return wait, nil
}

// holdsForBusy tells whether a busy app holds the call's waits: it may draw what the input did only with the frame that
// it builds, which the view that the call returns then has to show. A wait without such a view is not held.
func (r *actRequest) holdsForBusy() bool {
	return !r.passing && r.captureMode != "none"
}

// watchForRedraw goes on waiting for the window through the grace period after input that can open a window, until
// the time given. An app may draw again a moment after it settled, when work that does not draw ends: a browser the
// page that Enter loads, a mail client the results of a search it starts after a pause in typing. The window gets frame
// callbacks meanwhile, without which an app on a hidden workspace does not draw at all, and a redraw is waited out with
// the call's quiet time, so the capture shows the window after it. After a wait that saw no redraw, a redraw now makes
// it one that did; one that is still going on at the deadline makes it a timeout. It tells whether the window closed
// meanwhile, which keeps the wait as it ended, as a close after the wait does. A reply for another socket, which
// replaced the one the wait counted for, and other errors keep the wait as it ended too.
func (s *Server) watchForRedraw(ctx, capCtx context.Context, r *actRequest, w *waitOut, caps hypr.Capabilities, until, end time.Time) (closed bool) {
	// A deadline that leaves less than the grace period shortens the watch, keeping the quiet time for a redraw at its
	// end.
	budget := func() (deadline, expect int64) {
		deadline = time.Until(end.Add(-captureReserve - newWindowListing)).Milliseconds()
		return deadline, min(time.Until(until).Milliseconds(), deadline-int64(r.quietMs))
	}
	if _, expect := budget(); expect < 1 {
		return false
	}
	// A lease shorter than the wait and the watch would run out meanwhile, which ends the emulated focus, and with it
	// a menu that the input opened, before the capture. Its round trip, which a busy compositor stretches, comes out
	// of the watch.
	s.renewLease(capCtx, r.window, caps)
	deadline, expect := budget()
	if expect < 1 {
		return false
	}
	// A spinner or a blinking caret that was animating before the input does not count as the window drawing again.
	reply, err := s.wait(r.outcome.context(ctx), r.window, hypr.WaitArgs{Since: w.counter, ExpectMs: int(expect), QuietMs: r.quietMs, DeadlineMs: int(deadline), ID: s.waitID(),
		IgnoreAnimations: true, HoldBusy: r.holdsForBusy()})
	var pe *hypr.Error
	switch {
	case errors.As(err, &pe) && pe.Code == "window_gone", err == nil && reply.Ended == "window_closed":
		return true
	case ctx.Err() != nil:
		w.Ended, w.Summary = "cancelled", ""
		return false
	case r.outcome.came():
		// A window or a close that the call expects ended the watch: the capture finds a window that is gone.
		return false
	case err != nil, w.socket != "" && deref(reply.SocketID) != w.socket:
		return false
	}
	// Its commits count, also those of an animation, which end no change phase, and so do its animations, which the
	// capture leaves out of the changes.
	w.Commits += reply.CommitsSince
	w.animated = mergeAnimated(w.animated, reply.Animated)
	switch {
	case reply.Ended == "no_redraw":
		return false
	case w.Ended == "quiet" && w.RedrawObserved && reply.Ended == "quiet":
		w.Again = &waitAgainOut{QuietMs: reply.QuietMs, ElapsedMs: reply.ElapsedMs}
		return false
	}
	resizing := reply.Ended == "timeout" && reply.Resizing
	w.Ended, w.Summary, w.RedrawObserved, w.Resizing = reply.Ended, waitSummary(reply.Ended, true, resizing), true, resizing
	w.QuietMs, w.ElapsedMs = reply.QuietMs, w.ElapsedMs+reply.ElapsedMs
	return false
}

// mergeAnimated adds the animations of a second wait to those of the first, joining the boxes of one animation as the
// plugin does within a wait: boxes that overlap or touch, when the box around both is at most 1.5 times the larger. An
// animation that goes on through both waits is then counted once where its area weighs the changes.
func mergeAnimated(boxes, more []hypr.IntRect) []hypr.IntRect {
	size := func(r image.Rectangle) int { return r.Dx() * r.Dy() }
	for _, m := range more {
		box := rectOf(m)
		for joined := true; joined; {
			joined = false
			for i, b := range boxes {
				r := rectOf(b)
				touch := r.Min.X <= box.Max.X && box.Min.X <= r.Max.X && r.Min.Y <= box.Max.Y && box.Min.Y <= r.Max.Y
				if u := r.Union(box); touch && 2*size(u) <= 3*max(size(r), size(box)) {
					box, boxes, joined = u, append(boxes[:i:i], boxes[i+1:]...), true
					break
				}
			}
		}
		boxes = append(boxes, intRectOf(box))
	}
	return boxes
}

const (
	// How long after its deadline, or the call's, the reply of a wait may come before the server gives up on it.
	waitSlack = 500 * time.Millisecond
	// How long the reply of a cancelled wait may take after the server sent the first cancel, and how long it goes on
	// sending cancels for a wait that has not reached the plugin yet.
	cancelGrace  = 250 * time.Millisecond
	cancelBudget = time.Second
)

// wait runs the plugin's wait. When ctx ends, it cancels the wait by its id and reads the reply for cancelGrace more.
func (s *Server) wait(ctx context.Context, window string, a hypr.WaitArgs) (hypr.WaitReply, error) {
	end := time.Now().Add(time.Duration(a.DeadlineMs) * time.Millisecond)
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(end) {
		end = deadline
	}
	reqCtx, giveUp := context.WithDeadline(context.WithoutCancel(ctx), end.Add(waitSlack))
	defer giveUp()
	// Closed once the plugin has answered, which ends its wait.
	answered := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		time.AfterFunc(cancelGrace, giveUp)
		// The wait may not have reached the plugin yet, so the cancel is repeated until it finds it, also after the reply
		// was given up, since such a wait would run to its deadline.
		budget, done := context.WithTimeout(context.WithoutCancel(ctx), cancelBudget)
		defer done()
		for {
			if found, _ := s.hypr.Cancel(budget, a.ID); found {
				return
			}
			select {
			case <-answered:
				return
			case <-budget.Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	})
	defer stop()
	reply, err := s.hypr.Wait(reqCtx, window, a)
	if err == nil || reqCtx.Err() == nil {
		close(answered)
	}
	switch {
	case err == nil || reqCtx.Err() == nil:
		return reply, err
	case ctx.Err() != nil:
		return reply, ctx.Err()
	}
	return reply, &toolError{Code: "internal", Message: fmt.Sprintf("the plugin did not answer a wait within %d ms of its deadline", waitSlack.Milliseconds())}
}

const (
	// How long a window that keeps drawing gets to show what the input did: a game draws the turn of a look or the
	// step of a key within two or three frames.
	steadySettle = 150 * time.Millisecond
	// The commits that such a window makes at least within steadySettle, as at 20 frames a second. One that makes
	// fewer has stopped drawing, or is too slow for that time to show its answer.
	steadyCommits = 3
)

// steadyDraw is a window that a wait found redrawing whole, as a game or a 3D view does: the animations of that wait
// that cover more than maxChangedArea of it, in window-local logical pixels, and the size that it had.
type steadyDraw struct {
	stableID string
	size     hypr.Size
	boxes    []hypr.IntRect
}

// noteDrawing remembers a window that the wait found redrawing whole, and forgets one that a wait of the usual length
// found drawing nothing else by its end. A wait that the deadline ended tells neither. The size is the one from
// before the input, so after input that resized the window, the next wait is a usual one too.
func (s *Server) noteDrawing(r *actRequest, st hypr.State, w *waitOut) {
	var large []hypr.IntRect
	for _, a := range w.animatedBoxes() {
		if float64(a.Width)*float64(a.Height) > maxChangedArea*st.Size.Width*st.Size.Height {
			large = append(large, a)
		}
	}
	s.drawingMu.Lock()
	defer s.drawingMu.Unlock()
	switch {
	case len(large) > 0:
		if s.drawing == nil {
			s.drawing = map[string]steadyDraw{}
		}
		s.drawing[r.window] = steadyDraw{st.StableID, st.Size, large}
	case !r.waitGiven && (w.Ended == "quiet" || w.Ended == "no_redraw"):
		delete(s.drawing, r.window)
	}
}

// forgetDrawing forgets the windows that are not in the list.
func (s *Server) forgetDrawing(windows []hypr.Window) {
	s.drawingMu.Lock()
	defer s.drawingMu.Unlock()
	for address, known := range s.drawing {
		if !slices.ContainsFunc(windows, func(w hypr.Window) bool { return w.Address == address && w.StableID == known.stableID }) {
			delete(s.drawing, address)
		}
	}
}

// steadyWait is the wait after input to a window that never settles: one whose app has the pointer locked, as a game
// has while it is played, and that an earlier wait found redrawing whole, at the size it has now. The plugin takes
// such a window's frames for animation only once a second has passed since the input, since it cannot tell them from
// the window's answer, which makes every step in a game take that second. A game answers within a few frames, so the
// window gets steadySettle here, and the capture follows.
//
// It returns nil, for which the usual wait runs, when the call says how to wait or sent nothing but pauses, when the
// window committed fewer than steadyCommits times in that time, which counts the commits of all its surfaces, when it
// has another size by then or has not caught up with one, and when its app let the pointer go, as a game does for a
// menu that the input opened, which then gets the time to draw. A window that closed and a call that was cancelled meanwhile end the wait
// as they end the usual one, and so does an error of the plugin.
func (s *Server) steadyWait(ctx context.Context, r *actRequest, st hypr.State, sendBy time.Time) (*waitOut, error) {
	// A macro call has its events, or those of the macro that it waited for, in place of a batch.
	if r.waitGiven || lastKind(r.batch) == "" && r.macro == nil || !st.PointerLocked() || time.Until(sendBy) < steadySettle {
		return nil, nil
	}
	s.drawingMu.Lock()
	known, ok := s.drawing[r.window]
	s.drawingMu.Unlock()
	if !ok || known.stableID != st.StableID || known.size != st.Size {
		return nil, nil
	}
	// The window's state is read within the time that the wait has, as the wait is.
	readCtx, done := context.WithDeadline(ctx, sendBy)
	defer done()
	// ended is the end of the wait when the call was cancelled or the window is gone, also when another has its address.
	ended := func(cur hypr.State, err error) *waitOut {
		var pe *hypr.Error
		switch {
		case ctx.Err() != nil:
			return &waitOut{Ended: "cancelled"}
		case errors.As(err, &pe) && pe.Code == "window_gone", err == nil && cur.StableID != st.StableID:
			return &waitOut{Ended: "window_closed"}
		}
		return nil
	}
	// The commits count from here, after the input, and not from the baseline, which was read before it. A game that
	// has let the pointer go by now, or that the input resized, gets the usual wait at once.
	pre, err := s.hypr.State(readCtx, r.window)
	if out := ended(pre, err); out != nil {
		return out, nil
	}
	if err != nil || pre.Commits == nil || !pre.PointerLocked() || pre.Resizing || pre.Size != known.size || time.Until(sendBy) < steadySettle {
		return nil, nil
	}
	// A quiet longer than the deadline, so that the wait takes this long whatever the window draws. It also sends a
	// hidden window the frame callbacks that it draws by.
	ms := int(steadySettle.Milliseconds())
	reply, err := s.wait(ctx, r.window, hypr.WaitArgs{Since: *pre.Commits, QuietMs: ms + 1, DeadlineMs: ms, ID: s.waitID()})
	if out := ended(pre, err); out != nil {
		return out, nil
	}
	switch {
	case err == nil && reply.Ended == "window_closed":
		return &waitOut{Ended: "window_closed"}, nil
	case socketReplaced(currentBaseline(pre), reply, err):
		// The usual wait counts for the new socket.
		return nil, nil
	case err != nil:
		return nil, err
	}
	// What the window did in that time does not show that it keeps drawing. Without time left for the usual wait, the
	// time it had is the wait.
	unsure := func() (*waitOut, error) {
		if time.Until(sendBy) >= time.Millisecond {
			return nil, nil
		}
		return waitResult(reply), nil
	}
	if reply.Ended != "timeout" || reply.Resizing || reply.CommitsSince < steadyCommits {
		return unsure()
	}
	post, err := s.hypr.State(readCtx, r.window)
	if out := ended(post, err); out != nil {
		return out, nil
	}
	if err != nil || !post.PointerLocked() || post.Resizing || post.Size != known.size {
		return unsure()
	}
	// The window draws as it did when the plugin told its animation, which the capture takes for one as after any wait.
	return &waitOut{Ended: "steady", Summary: waitSummary("steady", true, false), RedrawObserved: true, Commits: reply.CommitsSince, ElapsedMs: reply.ElapsedMs,
		animated: known.boxes, counter: reply.Commits, socket: deref(reply.SocketID)}, nil
}
