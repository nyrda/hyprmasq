package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

const (
	defaultDeadline = 15 * time.Second
	maxDeadline     = 30 * time.Second
	captureReserve  = time.Second
	defaultQuietMs  = 200
)

// actArgs are the arguments of act as the client sends them; parseActArgs checks them.
type actArgs struct {
	Window     string            `json:"window" args:"required"`
	Shot       string            `json:"shot"`
	Actions    []json.RawMessage `json:"actions"`
	NextPage   json.RawMessage   `json:"next_page"`
	Expect     json.RawMessage   `json:"expect"`
	Wait       json.RawMessage   `json:"wait"`
	Capture    json.RawMessage   `json:"capture"`
	DeadlineMs *int              `json:"deadline_ms"`
	Record     string            `json:"record"`
	Caption    *string           `json:"caption"`
}

// waitArgs are the fields of act's wait argument.
type waitArgs struct {
	ExpectChange *bool `json:"expect_change"`
	ExpectMs     *int  `json:"expect_ms"`
	QuietMs      *int  `json:"quiet_ms"`
}

// actRequest is a checked act call.
type actRequest struct {
	window       string
	shotID       string
	batch        []action
	expectChange bool
	// What the agent expects its input to do, and the watch for a window or a close among it, or nil. See expect.go.
	expect  expected
	outcome *outcomeWatch
	// The agent expects nothing that shows, so the call's last wait needs no redraw, see lastWait.
	noRedraw bool
	// The window drew the answer to the call's last action, and not only to one before it, see lastInputDrew.
	lastDrawn bool
	expectMs  int
	quietMs   int
	// The view after the wait is not one that the call returns, but one that a step of a page scroll measures and takes
	// again when the window drew after it, see holdsForBusy.
	passing bool
	// The call says how to wait, so the wait is the one it asks for, see steadyWait.
	waitGiven     bool
	deadline      time.Duration
	captureMode   string
	captureRegion *regionArgs
	// For capture "changes": the shot to compare with, or why there is none.
	base       *shot
	baseReason string
	// The token of the launch by this server that the window belongs to, read before the input, which may close it.
	launch string
	// The pid of the window's process, read before the input, which decides the send lock it shares, or 0.
	pid int
	// The first action of the part of the batch that a send sends and checks: act sends a batch that ends with
	// scrolling in two parts, see split.go.
	from        int
	joinChanges bool
	// When the window had settled after the actions before the scrolls of such a batch, or zero.
	settledAt time.Time
	// Why the call needs a shot that it does not name, or nil, see soleShot.
	shotMissing error
	// Called by send with the state that it read last, right before it starts the input, or nil. An error keeps the
	// input from being sent, and send returns it.
	beforeInput func(ctx context.Context, cur hypr.State) error
	// record and caption as given, and the step of the session's recording that the call is, or nil.
	record  string
	caption *string
	rec     *recStep
	// The shot that next_page names for its point, when it is not the call's shot, or "".
	pageShotID string
	// The serial of the agent's last copy that the result does not report, and whether it is known. See copy.go.
	copyBase  uint64
	copyKnown bool
	// The button that hyprmasq-input held for each look whose button it decided at the sync before it, by the look's
	// index in the batch, see runBatch. The parts of a split batch share it.
	lookButtons map[int]string
	// For a call of the macro tool, whose input is the events of a macro and no actions: the events, see macro.go.
	macro *macroRequest
	// The macro of this session on the window, if it has one, through whose sender the call's input goes, and the
	// presses of the call's actions that were not sent because the macro held their key or button.
	running   *macroRun
	swallowed int
	// The macro that the call started, whose turn it has until it returns, see macroRun.enter.
	started *macroRun
	// The window's lock, which the macro that the call ended gave back to it, see macroRun.finished.
	handed *fileLock
	// The deadline ended the call's wait for the macro's last event, and the macro goes on.
	cutShort bool
}

// regionShot is the shot of a capture region, or "".
func (r *actRequest) regionShot() string {
	if r.captureRegion == nil {
		return ""
	}
	return r.captureRegion.Shot
}

// intArg is an optional integer argument, def when it is missing, which must lie from lo to hi.
func intArg(v *int, def, lo, hi int, name string) (int, error) {
	if v == nil {
		return def, nil
	}
	if *v < lo || *v > hi {
		return 0, invalidf("%s must be %d to %d, not %d", name, lo, hi, *v)
	}
	return *v, nil
}

// parseActArgs checks the arguments of an act call. It also returns the number of actions, which a failure reports.
func parseActArgs(c *call) (*actRequest, int, error) {
	var args actArgs
	if err := c.decode(&args); err != nil {
		return nil, 0, err
	}
	total := len(args.Actions)
	window := args.Window
	var err error
	if window != "" || args.Shot == "" {
		if window, err = canonicalWindow(window); err != nil {
			return nil, total, err
		}
	}
	r := &actRequest{window: window, shotID: args.Shot, expectChange: true}
	if r.batch, err = parseActions(args.Actions); err != nil {
		return nil, total, err
	}
	hasNextPage := len(args.NextPage) > 0 && string(args.NextPage) != "null"
	if hasNextPage {
		if len(r.batch) >= maxActions {
			return nil, total, invalidf("actions and next_page together allow at most %d actions", maxActions)
		}
		var next struct {
			X         *float64 `json:"x"`
			Y         *float64 `json:"y"`
			Direction string   `json:"direction"`
			Shot      string   `json:"shot"`
		}
		if err := decodeStrict(args.NextPage, &next, "next_page"); err != nil {
			return nil, total, err
		}
		if next.X == nil || next.Y == nil {
			return nil, total, invalidf("next_page needs x and y on the scrolling background, in pixels of the act's shot, or of the shot that next_page.shot names")
		}
		dy := 1.0
		if next.Direction == "up" {
			dy = -1
		} else if next.Direction != "" && next.Direction != "down" {
			return nil, total, invalidf("next_page.direction must be down or up")
		}
		r.batch = append(r.batch, action{Kind: "scroll", X: *next.X, Y: *next.Y, DY: dy, Unit: "page", NextPage: true})
		total++
		if next.Shot != args.Shot {
			r.pageShotID = next.Shot
		}
	}
	if r.expect, err = parseExpect(args.Expect); err != nil {
		return nil, total, err
	}
	w := &waitArgs{}
	if len(args.Wait) > 0 && string(args.Wait) != "null" {
		if err := decodeStrict(args.Wait, w, "wait"); err != nil {
			return nil, total, err
		}
	}
	switch args.Record {
	case "", "slides", "video", "stop":
		r.record = args.Record
	default:
		return nil, total, invalidf("record must be slides, video or stop, not %q", args.Record)
	}
	if args.Caption != nil {
		if n := utf8.RuneCountInString(*args.Caption); n > captionMax {
			return nil, total, invalidf("caption has %d characters, at most %d", n, captionMax)
		}
		r.caption = args.Caption
	}
	// A call that only starts or stops a recording captures at once.
	if r.record != "" && len(r.batch) == 0 {
		r.expectChange = false
	}
	r.noRedraw = r.expect.has(expectNothing) && w.ExpectChange == nil
	if w.ExpectChange != nil {
		r.expectChange = *w.ExpectChange
	}
	r.waitGiven = w.ExpectChange != nil || w.ExpectMs != nil || w.QuietMs != nil
	if r.expectMs, err = intArg(w.ExpectMs, 1000, 1, int((maxDeadline-captureReserve)/time.Millisecond), "wait.expect_ms"); err != nil {
		return nil, total, err
	}
	if r.quietMs, err = intArg(w.QuietMs, defaultQuietMs, 1, 10000, "wait.quiet_ms"); err != nil {
		return nil, total, err
	}
	deadlineMs, err := intArg(args.DeadlineMs, int(defaultDeadline/time.Millisecond), int(captureReserve/time.Millisecond), int(maxDeadline/time.Millisecond), "deadline_ms")
	if err != nil {
		return nil, total, err
	}
	r.deadline = time.Duration(deadlineMs) * time.Millisecond
	// The wait ends where the capture's reserve starts, also in its change phase.
	if limit := r.deadline - captureReserve; r.expectChange && w.ExpectMs != nil && time.Duration(r.expectMs)*time.Millisecond > limit {
		return nil, total, invalidf("wait.expect_ms %d does not fit in deadline_ms %d, whose last 1000 ms are kept for the capture; give a deadline_ms of at least %d",
			r.expectMs, deadlineMs, r.expectMs+int(captureReserve/time.Millisecond))
	}
	if r.captureMode, r.captureRegion, err = parseCapture(args.Capture); err != nil {
		return nil, total, err
	}
	for i, a := range r.batch {
		if a.Unit != "page" {
			continue
		}
		misplaced := i != len(r.batch)-1 || slices.ContainsFunc(r.batch[:i], func(a action) bool { return a.Kind == "scroll" })
		switch {
		case misplaced && hasNextPage:
			return nil, total, invalidf("next_page is a page scroll of its own, after the actions: take the scroll out of actions, or leave out next_page")
		case misplaced:
			return nil, total, invalidf("a page scroll must be the last action and the only scroll in the batch")
		case r.captureMode == "none" || r.captureMode == "region":
			subject := "a page scroll"
			if hasNextPage {
				subject = "next_page"
			}
			return nil, total, invalidf("%s needs capture changes or window, not none or a region", subject)
		}
	}
	if r.shotID == "" {
		for i, a := range r.batch {
			if a.hasCoordinates() && (!a.NextPage || r.pageShotID == "") {
				r.shotMissing = invalidf("shot is missing: %s has coordinates, which are pixels of the shot they were read from", describe(i, a))
				return r, total, nil
			}
		}
		// Only next_page has coordinates, and names their shot, which is the call's then.
		r.shotID, r.pageShotID = r.pageShotID, ""
	}
	return r, total, nil
}

// actTool runs the act tool.
func (s *Server) actTool(ctx context.Context, c *call) *mcp.CallToolResult {
	start := time.Now()
	r, total, err := parseActArgs(c)
	if err == nil && r.shotMissing != nil {
		// Some models leave the shot out when they have seen only one, whose pixels the coordinates then are.
		if r.shotID = s.shots.soleShot(r.window); r.shotID == "" {
			err = r.shotMissing
		}
	}
	if err != nil {
		return errorResult(asToolError(err), &actOut{Actions: &actionsOut{Total: total, Delivery: "none"}, NewWindows: []newWindowOut{}}, nil, nil)
	}
	if err := s.recordCheck(r); err != nil {
		return errorResult(asToolError(err), &actOut{Actions: &actionsOut{Total: total, Delivery: "none"}, NewWindows: []newWindowOut{}}, nil, nil)
	}
	p := c.startProgress(ctx, r.deadline)
	defer p.stop()
	if s.recordsAct(r) {
		return s.recordedAct(ctx, r, start, p)
	}
	return s.act(ctx, r, start, p)
}

// failsWithoutShot tells the errors after which a capture is not possible or not useful.
var failsWithoutShot = map[string]bool{"window_gone": true, "plugin_missing": true, "plugin_version": true, "cancelled": true}

// act runs a checked act call: it takes the window's locks, sends the batch, waits for the window and captures it,
// within the call's deadline.
func (s *Server) act(ctx context.Context, r *actRequest, start time.Time, p *progress) *mcp.CallToolResult {
	out := &actOut{Actions: &actionsOut{Total: len(r.batch), Delivery: "none"}, NewWindows: []newWindowOut{}}
	fail := func(err error) *mcp.CallToolResult {
		return errorResult(asToolError(err), out, r.batch, nil)
	}
	// A shot already binds its coordinates to one window and stable identity.
	// Never infer a target from the last or active window.
	if r.window == "" {
		shown := s.shots.get(r.shotID)
		if shown == nil {
			return fail(&toolError{Code: "stale_shot", Message: fmt.Sprintf("there is no shot %s to identify the window", r.shotID), Hint: hintWindows})
		}
		r.window = shown.Window
	}
	end := start.Add(r.deadline)
	sendBy := end.Add(-captureReserve)
	callCtx, cancel := context.WithDeadline(ctx, end)
	defer cancel()

	if err := s.checkPlugin(callCtx); err != nil {
		return fail(err)
	}
	before, err := s.listWindows(callCtx)
	if err != nil {
		return fail(err)
	}
	r.launch = s.launchOf(callCtx, before, r.window)
	r.pid = windowPID(before, r.window)
	// A shot names the window by its stable_id too, so a window that closed since, also one whose address another
	// window has now, fails before anything opens a socket or captures.
	shown, stableID := s.shownWindow(r.window, r.shotID, r.regionShot())
	st, err := s.openState(callCtx, r.window, stableID)
	if err != nil {
		return fail(goneSinceShot(err, r.window, shown, stableID, st, before))
	}
	var region *zoom
	if r.captureMode == "region" {
		if region, err = s.resolveRegion(*r.captureRegion, r.window, st, "capture"); err != nil {
			return fail(err)
		}
	}
	// From here on the window is known, so a failure comes with a shot of it as it is now.
	failShot := func(err error) *mcp.CallToolResult {
		return s.failCaptured(ctx, r, out, asToolError(err), end, st.StableID, region)
	}
	coordinates := batchHasCoordinates(r.batch) || r.macro.hasCoordinates()
	var sh *shot
	if r.shotID != "" {
		if sh, err = s.checkShot(r.shotID, r.window, st, coordinates); err != nil {
			return failShot(err)
		}
	}
	if r.pageShotID != "" {
		page := &r.batch[len(r.batch)-1]
		if page.Shot, err = s.checkShot(r.pageShotID, r.window, st, true); err != nil {
			te := *asToolError(err)
			te.Message = "next_page.shot: " + te.Message
			return failShot(&te)
		}
	}
	// What the agent has seen of the window when the call starts.
	if r.captureMode == "changes" || endsWithPage(r) {
		r.base, r.baseReason = s.changesBase(r.window, sh, st)
	}
	resolveLooks(r.batch, st)
	r.lookButtons = map[int]string{}
	if err := validateBatch(r.batch, sh, untilUserPauses(st.Capabilities), r.window); err != nil {
		return failShot(err)
	}
	if r.macro != nil {
		if err := checkMacro(r.macro, sh, untilUserPauses(st.Capabilities), r.window); err != nil {
			return failShot(err)
		}
	}
	if !st.Pastes() {
		typePastes(r.batch)
		if err := checkPaste(r.batch, st); err != nil {
			return failShot(err)
		}
	}
	steps := translateBatch(r.batch, sh)
	if err := fitsDeadline(steps, r.deadline); err != nil {
		te := asToolError(err)
		te.Hint = joinHints(typedPasteNote(r.batch), te.Hint)
		return fail(te)
	}

	// Locks and input share the time before the capture's reserve. Input ends senderStop earlier, so that a sender the
	// deadline stops has reported by sendBy, and waiting for the locks past that point would be in vain.
	inputBy := sendBy
	if len(r.batch) > 0 {
		inputBy = start.Add(inputTime(r.deadline))
	}
	sendCtx, sendCancel := context.WithDeadline(ctx, inputBy)
	defer sendCancel()
	p.set("waiting for other calls on the window")
	lockStart := time.Now()
	// A macro of this session keeps the window's lock, and its calls on the window take turns among themselves.
	var windowLock *fileLock
	keptLock := false
	// The window's lock is the call's until its result is captured, unless a macro keeps it.
	defer func() {
		if !keptLock {
			windowLock.release()
		}
	}()
	for {
		// A macro that is ending gives the window's lock back in a moment.
		if ending := s.macroOn(r.window, st.StableID); ending != nil && ending.ending() {
			select {
			case <-ending.closed:
			case <-sendCtx.Done():
			}
		}
		running := s.macroOn(r.window, st.StableID)
		if running != nil {
			err = running.enter(sendCtx)
			if errors.Is(err, errMacroGone) {
				continue
			}
			if err == nil {
				r.running = running
				defer running.leave()
				break
			}
		} else if windowLock, err = acquireLock(sendCtx, s.lockPath(st.StableID)); err != nil && sendCtx.Err() == nil && s.macroOn(r.window, st.StableID) != nil {
			// A call of this session started a macro meanwhile, which keeps the lock: the call takes its turn there.
			continue
		}
		if err != nil {
			err = lockError(ctx, err, start, "the window lock, held by another call on this window")
			if errors.Is(err, errCancelled) {
				out.Wait = &waitOut{Ended: "cancelled"}
				return s.finish(ctx, r, out, st, end, region, false, before)
			}
			return failShot(err)
		}
		break
	}
	r.copyBase, r.copyKnown = s.copyBaseline(sendCtx, r.window, st.StableID)
	// Another call held the lock, and the windows that its input opened meanwhile are not new to this one.
	if time.Since(lockStart) >= lockPoll {
		if latest, err := s.listWindows(sendCtx); err == nil {
			before = latest
		}
	}

	var base baseline
	drags := dragBaseline(st)
	applied := false
	// The call waited for the last event of a macro that runs.
	joined := false
	if len(r.batch) > 0 {
		r.outcome = s.newOutcomeWatch(callCtx, r, st.StableID, before)
		defer r.outcome.end()
		var locale targetLocale
		if batchTypes(r.batch) {
			locale = s.windowLocale(before, r.window, st.StableID)
		}
		if k := scrollSplitAt(r, sh, inputBy); k > 0 {
			return s.actSplit(ctx, sendCtx, splitCall{r: r, at: k, out: out, sh: sh, st: st, start: start, end: end, sendBy: sendBy, region: region,
				before: before, locale: locale, p: p, failShot: failShot})
		}
		if endsWithPage(r) {
			return s.actPage(ctx, sendCtx, r, out, sh, st, start, end, sendBy, p, before)
		}
		actions, cur, err := s.send(ctx, sendCtx, r, steps, sh, st, start, p, locale)
		out.Actions = actions
		applied = actions.Delivery != "none"
		if errors.Is(err, errCancelled) {
			out.Wait = &waitOut{Ended: "cancelled"}
			return s.finish(ctx, r, out, cur, end, region, applied, before)
		}
		if err != nil {
			te := asToolError(err)
			if !applied {
				return failShot(te)
			}
			if te.Code == "window_gone" {
				// The input may have closed the window, so there is nothing to wait for or capture.
				out.Wait = &waitOut{Ended: "window_closed"}
			}
			res := s.finish(ctx, r, out, cur, end, region, applied, before)
			return withError(res, te, out, r.batch)
		}
		st, base, drags = cur, currentBaseline(cur), dragBaseline(cur)
	} else if r.macro != nil && (len(r.macro.events) > 0 || r.running != nil) {
		// The wait counts from what the window showed before the events, or before the wait for a macro that runs.
		base = currentBaseline(st)
		if sh != nil {
			base = shotBaseline(sh, st)
		}
		if len(r.macro.events) > 0 {
			cur, kept, err := s.sendMacro(ctx, sendCtx, r, sh, st, r.running, windowLock, before, start, p)
			keptLock = kept
			if r.started != nil {
				defer r.started.leave()
			}
			// The macro ended with the call's events, and the call has the window again for its wait and its shot.
			if r.handed != nil {
				windowLock, keptLock = r.handed, false
			}
			if errors.Is(err, errCancelled) {
				out.Wait = &waitOut{Ended: "cancelled"}
				return s.finish(ctx, r, out, cur, end, region, false, before)
			}
			if err != nil {
				return failShot(err)
			}
			st, applied = cur, true
			r.running = s.macroOn(r.window, st.StableID)
		} else {
			// The window has just got the last of the macro's events, as from a call that sent them. A macro that only
			// holds something has none to wait for.
			if status := r.running.status(); status != nil {
				joined = status.State == "running"
			}
			p.set("waiting for the macro's last event")
			r.running.waitIdle(sendCtx)
			if ctx.Err() != nil {
				// A cancelled call leaves nothing running, as one that was cancelled with its own events.
				s.cancelMacro(r.running)
				out.Wait = &waitOut{Ended: "cancelled"}
				return s.finish(ctx, r, out, st, end, region, false, before)
			}
			if status := r.running.status(); status != nil && status.State == "running" {
				// The deadline came first: the macro goes on, and its result says how long it has left.
				joined, r.cutShort = false, true
			} else if lock := r.running.finished(true); lock != nil {
				windowLock = lock
			}
		}
		// A call that detaches returns what the window shows as the events start, without a wait for the window,
		// which the first one on a game would hold for the second that the plugin gives a window to answer input
		// before it takes its frames for animation.
		if r.macro.detach {
			r.expectChange = false
			if len(r.macro.events) > 0 {
				p.set("capturing")
				return s.finish(ctx, r, out, st, end, region, applied, before)
			}
		}
	} else {
		// Without a shot, the baseline is read when the call starts.
		base = currentBaseline(st)
		// Without actions there is no send to read the window again, so it is read here: it may have closed while the
		// call waited for its lock, and another window may have its address now.
		cur, err := s.openState(sendCtx, r.window, st.StableID)
		switch {
		case ctx.Err() != nil:
			out.Wait = &waitOut{Ended: "cancelled"}
			return s.finish(ctx, r, out, st, end, region, false, before)
		case err == nil:
			st = cur
		case sendCtx.Err() == nil:
			return failShot(err)
		}
		// After the deadline there is no time to wait, and the capture checks the window itself.
		if sh != nil {
			base = shotBaseline(sh, st)
		}
	}

	p.set("waiting for the window to settle")
	var wait *waitOut
	var waitErr error
	began := time.Now()
	if applied || joined {
		wait, waitErr = s.steadyWait(ctx, r, st, sendBy)
	}
	if wait == nil && waitErr == nil {
		// The time that a short wait took before the usual one counts as waited.
		tried := time.Since(began)
		if wait, waitErr = s.waitForOutcome(ctx, r.lastWait(), base, drags, sendBy); waitErr == nil {
			r.lastDrawn = s.lastInputDrew(ctx, r, out.Actions, wait)
			wait.ElapsedMs += int(tried.Milliseconds())
			s.noteDrawing(r, st, wait)
		}
	}
	if waitErr != nil {
		te := asToolError(waitErr)
		if !applied {
			return failShot(te)
		}
		res := s.finish(ctx, r, out, st, end, region, applied, before)
		return withError(res, te, out, r.batch)
	}
	if wait != nil && r.macro != nil && (len(r.macro.events) > 0 || joined) && !r.cutShort {
		wait.afterEvents = true
	}
	out.Wait = wait
	p.set("capturing")
	return s.finish(ctx, r, out, st, end, region, applied, before)
}

// captureContext gives a capture the rest of the deadline, and at least its reserve, also after a cancellation.
func captureContext(ctx context.Context, end time.Time) (context.Context, context.CancelFunc) {
	capEnd := end
	if reserve := time.Now().Add(captureReserve); capEnd.Before(reserve) || ctx.Err() != nil {
		capEnd = reserve
	}
	return context.WithDeadline(context.WithoutCancel(ctx), capEnd)
}

// failCaptured reports a failure before any input was applied, with a shot of the window as it is now, so the agent
// can go on from there without another call. With capture "changes" it is a full shot, from which the agent reads
// coordinates anew.
func (s *Server) failCaptured(ctx context.Context, r *actRequest, out *actOut, te *toolError, end time.Time, stableID string, region *zoom) *mcp.CallToolResult {
	if r.captureMode == "none" || failsWithoutShot[te.Code] || s.stopping() {
		return errorResult(te, out, r.batch, nil)
	}
	capCtx, cancel := captureContext(ctx, end)
	defer cancel()
	sh, png, err := s.captureResult(capCtx, r, out, stableID, region)
	if err != nil {
		return errorResult(te, out, r.batch, nil)
	}
	out.Shot = shotInfo(sh)
	s.shots.returned(sh)
	sh.Animated = mergeAnimated(slices.Clone(sh.Animated), te.animated)
	images := oneImage(png)
	// The windows that earlier input opened after its act come with this result too, which the agent reads before it
	// acts again.
	if ctx.Err() == nil {
		capEnd, _ := capCtx.Deadline()
		var lateImages [][]byte
		out.LateWindows, lateImages = s.lateShots(ctx, capEnd, s.lateWindowsFor(capCtx, r.window, stableID))
		images = append(images, lateImages...)
	}
	return errorResult(te, out, r.batch, images)
}

// lockError maps a failure to take a lock, which what names, to a cancellation or the deadline.
func lockError(ctx context.Context, err error, start time.Time, what string) error {
	if ctx.Err() != nil {
		return errCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &toolError{Code: "deadline", Message: fmt.Sprintf("waited %d ms for %s, until too little time was left before the deadline", time.Since(start).Milliseconds(), what),
			Hint: "Retry, or give a larger deadline_ms (at most 30000)."}
	}
	var held *lockHeld
	if errors.As(err, &held) {
		return &toolError{Code: "busy", Message: held.Error() + ", which keeps input out of the window and of the other windows of its app",
			Hint: "Nothing was sent. Retry later, or use a separate instance of the app, which takes input at the same time."}
	}
	return err
}

// finish captures, renews the lease and lists new windows, for every outcome after the locks were taken.
func (s *Server) finish(ctx context.Context, r *actRequest, out *actOut, st hypr.State, end time.Time, region *zoom, applied bool, before []hypr.Window) *mcp.CallToolResult {
	waited := time.Now()
	capCtx, cancel := captureContext(ctx, end)
	defer cancel()

	watch := waited.Add(s.graceLeft(r, out))
	// When the watch ends for a call whose expected outcome came and went.
	until := watch
	if r.outcome.came() {
		until = waited.Add(s.usualGrace(r, out))
	}
	watches := opensWindows(r.batch) || r.expect.watches()
	watched := applied && watches && out.Wait != nil && (out.Wait.Ended == "quiet" || out.Wait.Ended == "no_redraw")
	closed := watched && s.watchForRedraw(ctx, capCtx, r, out.Wait, st.Capabilities, watch, end)
	r.rec.finishing()
	closed = closed || out.Wait != nil && out.Wait.Ended == "window_closed"
	cancelled := out.Wait != nil && out.Wait.Ended == "cancelled"
	var images [][]byte
	// The shot of the result, which also tells what the window's app had asked of the pointer by then.
	var captured *shot
	// capture takes the result's shot, and returns the call's result when it fails before any input was applied.
	capture := func() *mcp.CallToolResult {
		if closed || r.captureMode == "none" || s.stopping() {
			return nil
		}
		var sh *shot
		var err error
		if r.captureMode == "changes" {
			// captureChanges describes the shot in out itself.
			sh, images, err = s.captureChanges(capCtx, r, out, st.StableID)
		} else {
			var png []byte
			if sh, png, err = s.captureResult(capCtx, r, out, st.StableID, region); err == nil {
				out.Shot, images = shotInfo(sh), oneImage(png)
			}
		}
		if err != nil {
			switch te := asToolError(err); {
			case te.Code == "window_gone":
				// The window closed after the wait, as a file chooser does a moment after it has drawn the path that Enter
				// gave it.
				closed = true
			case !applied:
				return errorResult(te, out, r.batch, nil)
			default:
				out.CaptureError = &errorOut{Code: te.Code, Message: te.Message}
			}
		} else {
			captured = sh
			// A call that may go on after its shot, see below, returns the last one that it takes.
			if r.outcome == nil {
				s.shots.returned(sh)
			}
			// The animations count for the check of targets in the shot, as they do for its changes.
			sh.Animated = mergeAnimated(slices.Clone(sh.Animated), out.Wait.animatedBoxes())
			if out.Wait != nil {
				for _, a := range out.Wait.animated {
					if box, ok := sh.pixelBox(a); ok {
						out.Wait.Animated = append(out.Wait.Animated, box)
					}
				}
			}
		}
		return nil
	}
	if res := capture(); res != nil {
		return res
	}
	if !closed {
		switch {
		case applied:
			out.Lease = leaseInfo(s.renewLease(capCtx, r.window, st.Capabilities))
		default:
			// A lease keeps the emulated focus that input gave, and gives none itself. A call that sent nothing renews a
			// lease that is held, unless it was cancelled, but starts none, and none of another window at the address.
			if cur, err := s.hypr.State(capCtx, r.window); err == nil && cur.StableID == st.StableID {
				if cur.Lease != nil && cur.Lease.Held && !cancelled {
					out.Lease = leaseInfo(s.renewLease(capCtx, r.window, cur.Capabilities))
				} else {
					out.Lease = leaseInfo(cur.Lease)
				}
			}
		}
	}
	// What the window's app has asked of the pointer by now, and what became of the batch's looks. st is the window
	// right before the input.
	pointer := ""
	if !closed && out.Actions != nil {
		// The capture read the window after the wait. Without one, the window is read for a batch that looked, and for
		// a pointer that was locked, which a result names as long as it is.
		before, after, known := pointerOf(st), pointerSeen{}, false
		if captured != nil {
			after, known = pointerSeen{captured.PointerLock, captured.PointerLocks}, true
		} else if applied && batchLooks(r.batch) || before.lock != "" {
			if cur, err := s.hypr.State(capCtx, r.window); err == nil && cur.StableID == st.StableID {
				after, known = pointerOf(cur), true
			}
		}
		if known {
			out.Pointer = after.lock
			if applied {
				out.Actions.Look = looked(r.batch[:min(out.Actions.Done, len(r.batch))], r.lookButtons, before, after)
			}
			pointer = lookHint(out.Actions.Look, after.lock == "locked" && s.tellsLock(r.window, st.StableID))
			// The lock's first result is where an agent in a 3D app learns of the macro tool, which the others never
			// pay for.
			if pointer == hintPointerLocked && s.cfg.Macro {
				pointer = joinHints(pointer, hintLockedMacro)
			}
		}
	}
	if !closed {
		out.Macro = s.macroStatus(r.window, st.StableID)
		// Also when the macro ended while the call ran, without a word otherwise.
		if out.Macro == nil && r.swallowed > 0 {
			out.Macro = &macroOut{State: "ended", Ended: "done"}
		}
		if out.Macro != nil {
			out.Macro.Swallowed = r.swallowed
		}
	}
	// An app may open a window a moment after the window that got the input has settled, so input that was delivered
	// is followed by a grace period, which the capture and the lease use too: input that can open a window.
	// A game that keeps drawing got a short wait so that its steps are quick, and has the pointer still: a window that
	// it opens later comes with the next result.
	// The grace ends as soon as an outcome that the call expects has come. A call that expects a window keeps the time for
	// its shot.
	latest := end.Add(-newWindowListing)
	if r.expect.has(expectWindow) {
		latest = end.Add(-captureReserve)
	}
	expectedClose := closed && r.expect.has(expectCloses)
	if applied && !cancelled && watches && !expectedClose && (out.Wait == nil || out.Wait.Ended != "steady") {
		s.newWindowGrace(r.outcome.context(ctx), watch, latest)
	}
	after, err := s.listWindows(capCtx)
	// The expected window has closed again, as one that shows progress does: the call goes on for the time that it had.
	for err == nil && !closed && !cancelled && s.lostOutcome(capCtx, r, after) && time.Now().Before(until) && time.Now().Before(latest) && ctx.Err() == nil {
		s.resumeOutcome(r)
		if out.Wait != nil && out.Wait.Ended == "outcome" {
			if wait, waitErr := s.waitForOutcome(ctx, r.lastWait(), r.outcome.base, r.outcome.drags, end.Add(-captureReserve)); waitErr == nil {
				out.Wait = wait
			}
		}
		if out.Wait != nil && (out.Wait.Ended == "quiet" || out.Wait.Ended == "no_redraw") {
			s.watchForRedraw(ctx, capCtx, r, out.Wait, st.Capabilities, until, end)
		}
		if out.Wait != nil {
			cancelled = out.Wait.Ended == "cancelled"
			out.Wait.Animated = nil
		}
		if !cancelled {
			// The window as it is now. One that has closed meanwhile is missing in the next listing too.
			out.Shot, out.CaptureError, images, out.captureNote, captured = nil, nil, nil, "", nil
			if capture(); closed {
				out.Lease = nil
			} else {
				out.Lease = leaseInfo(s.renewLease(capCtx, r.window, st.Capabilities))
			}
			s.newWindowGrace(r.outcome.context(ctx), until, latest)
		}
		after, err = s.listWindows(capCtx)
	}
	if err == nil && !closed {
		if w := findWindow(after, r.window); w == nil || w.StableID != st.StableID {
			// The window closed after its capture, during the grace: the shot is of a window that is gone, which the
			// listing has forgotten, and so is the note about a capture region that it replaced.
			closed = true
			out.Shot, out.CaptureError, out.Lease, images, out.captureNote = nil, nil, nil, nil, ""
			if out.Wait != nil {
				out.Wait.Animated = nil
			}
		}
	}
	if r.outcome != nil && out.Shot != nil {
		s.shots.returned(captured)
	}
	if closed {
		out.WindowClosed = true
		s.shots.dropWindow(r.window)
		s.setLeased(r.window, false)
	}
	reports := !cancelled && ctx.Err() == nil && !s.stopping()
	var late []newWindowOut
	if err == nil {
		out.NewWindows = s.newWindows(capCtx, before, after, r.window, windowPID(before, r.window), r.launch)
		if reports {
			// The result reports the window and the windows that its input opened, which are not late, and claims the
			// late windows of earlier acts when it can give them a shot.
			s.settle(append(newWindowKeys(out.NewWindows, nil, true), r.window+"/"+st.StableID)...)
			// The window that a closed one came from is reported as such, and not again as a late window.
			if closed {
				if out.Source = s.closedSource(capCtx, st.Source, r.window, after); out.Source != nil {
					s.settle(out.Source.Window + "/" + out.Source.StableID)
				}
			}
			if r.captureMode != "none" {
				late = s.claimLate(capCtx, after)
			}
		}
		if applied && !cancelled && watches {
			s.watchOpener(r.window, st.StableID, windowPID(before, r.window), after)
		}
	}
	if r.captureMode != "none" && reports {
		if src := out.Source; src != nil {
			switch sh, png, err := s.captureSource(ctx, src.Window, src.StableID, r.quietMs, end); {
			case err == nil:
				s.shots.returned(sh)
				src.Shot = shotInfo(sh)
				images = append(images, png)
			case asToolError(err).Code == "window_gone":
				// It closed too, so there is no window to go back to.
				out.Source = nil
			}
		}
		images = append(images, s.newWindowShots(ctx, end, out.NewWindows, late)...)
	}
	// A late window that maps while this act runs is reported as late, with its shot, and not as one of the act's new
	// windows. One without a shot stays for a later result.
	out.LateWindows = s.keepLate(late)
	out.NewWindows = withoutLate(out.NewWindows, out.LateWindows)
	// Without a claim, as with capture "none", a new window may be a late one of an earlier act, which a later result
	// reports with its shot.
	if reports && r.captureMode != "none" {
		s.settle(newWindowKeys(out.NewWindows, late, false)...)
	}
	if applied && !closed && !cancelled && s.focusReturned(capCtx, r, st) {
		out.Actions.SharedFocusReturned, out.Actions.Interrupted = &focusReturnedOut{Effect: "unknown"}, true
	}
	// A drag that was going on before the call counts also without input.
	if out.Actions != nil && !closed && !cancelled && (applied || len(r.batch) == 0) {
		waited := ""
		if out.Wait != nil {
			waited = out.Wait.socket
		}
		out.Actions.DragAndDrop = s.dragged(capCtx, r, st, waited)
	}

	// A copy that a cancelled call would not report stays for the next act on the window.
	if out.Actions != nil && reports {
		out.Actions.Copied = s.copied(ctx, r, st.StableID)
	}

	if applied && !cancelled && out.Actions != nil && out.Actions.Delivery == "complete" {
		out.Expected = r.expect.result(out, r.outcome)
	}
	out.Summary = summaryLine(out, r.batch)
	// The hints speak of the input that went out, without scrolls held back.
	sent := r.batch
	if out.Actions != nil && out.Actions.HeldBack != "" {
		sent = r.batch[:out.Actions.Done]
	}
	wait, unchanged := waitHint(out.Wait, sent, r.shotID, out.Actions, out.Shot), noChangeHint(out, sent)
	// The returned focus already tells to check the shot before repeating anything, which the hints about a missing
	// redraw or change would repeat with a guess at the cause.
	focus := ""
	if out.Actions != nil && out.Actions.SharedFocusReturned != nil {
		focus, unchanged = focusReturnedHint(out.Shot), ""
		if out.Wait != nil && out.Wait.Ended == "no_redraw" {
			wait = ""
		}
	}
	// A drag-and-drop that did not go through tells why the window may not have changed, which the hints about a
	// missing redraw or change would only guess at.
	drag := ""
	if out.Actions != nil && out.Actions.DragAndDrop != nil {
		drag = dragHint(out.Actions.DragAndDrop, out.Shot)
		if drag != "" {
			unchanged = ""
			// A drag that goes on keeps the wait from ending before the deadline.
			if out.Wait != nil && (out.Wait.Ended == "no_redraw" || out.Wait.Ended == "timeout" && out.Actions.DragAndDrop.Outcome == "pending") {
				wait = ""
			}
		}
	}
	// That the window did not change says nothing about the input when it opened a window.
	if opened := openedHint(out.NewWindows); opened != "" {
		if out.Wait != nil && out.Wait.Ended == "no_redraw" {
			wait = ""
		}
		unchanged = opened
	}
	if closed {
		// The window is gone, so what the wait saw of it, such as no redraw after a click, says nothing that the input
		// should be repeated for.
		if out.Wait == nil || out.Wait.Ended != "cancelled" {
			wait = ""
		}
		wait = joinHints(wait, closedHint(out.Source))
	}
	// A shortcut beside the user's window that changed nothing may have come too late for the shared keyboard focus.
	out.Hint = joinHints(soleShotHint(r), heldBackHint(out.Actions, r.batch), focus, drag, wait, endPauseHint(out, r.batch), unchanged, pointer, partScrolledHint(out, sent), splitHint(out), lateShortcutHint(out, sent, st),
		out.captureNote, frameHints(out.Shot), frameHints(sourceShot(out.Source)), newWindowsHint(out.NewWindows), lateHint(out.LateWindows), newWindowsHint(out.LateWindows))
	if out.Actions != nil {
		out.Hint = joinHints(out.Hint, out.Actions.composeNote, unreadPasteHint(out.Actions.UnreadPastes), copiedHint(out.Actions.Copied))
	}
	if out.CaptureError != nil {
		out.Hint = joinHints(out.Hint, hintCaptureFailed)
	}
	if reports {
		s.noteReported(out.NewWindows, out.LateWindows)
	}
	// The zooms of the actions before a scroll come first, as the summary lists them.
	return newResult(out, out.resultText, append(slices.Clone(out.beforeImages), images...), "")
}

// focusReturned tells whether the user's own input to the window's app took the keyboard back from the window within a
// quarter of a second of a shortcut of the batch, from the plugin's interrupted counter before the input, in st, and
// now. A window may share its app's connection with the user's focused window, and then keeps the keyboard focus
// after a shortcut for that quarter of a second, which the wait and the capture have taken by now. Whether the shortcut
// ran before the focus returned is not known.
func (s *Server) focusReturned(ctx context.Context, r *actRequest, st hypr.State) bool {
	if (st.Capabilities.Hold && !st.Capabilities.Shared) || st.Interrupted == nil || !slices.ContainsFunc(r.batch, func(a action) bool { return a.Kind == "key" || a.Kind == "paste" }) {
		return false
	}
	cur, err := s.hypr.State(ctx, r.window)
	return err == nil && cur.StableID == st.StableID && deref(cur.SocketID) == deref(st.SocketID) && cur.Interrupted != nil && *cur.Interrupted > *st.Interrupted
}

// captureResult captures the window for the result of an act. A capture region whose shot no longer has the window's
// size, after a resize during the call, would show another part of the window than it did in that shot, so the whole
// window is captured instead, and the hint says why.
func (s *Server) captureResult(ctx context.Context, r *actRequest, out *actOut, stableID string, z *zoom) (*shot, []byte, error) {
	sh, png, err := s.capture(ctx, r.window, stableID, z)
	var zr *zoomResized
	if !errors.As(err, &zr) {
		return sh, png, err
	}
	if sh, png, err = s.capture(ctx, r.window, stableID, nil); err == nil {
		out.captureNote = fmt.Sprintf("The window was resized from %s to %s since shot %s, which the capture region was read from, so shot %s shows the whole window instead.",
			formatSize(zr.from.Size), formatSize(zr.size), zr.from.ID, sh.ID)
	}
	return sh, png, err
}

// withError turns a finished result into a failure, keeping its images, unless it reports a failure already.
func withError(res *mcp.CallToolResult, te *toolError, out *actOut, batch []action) *mcp.CallToolResult {
	if out.Error != nil {
		return res
	}
	var images [][]byte
	for _, c := range res.Content {
		if img, ok := c.(*mcp.ImageContent); ok {
			images = append(images, img.Data)
		}
	}
	return errorResult(te, out, batch, images)
}
