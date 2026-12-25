package server

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// A page scroll measures wheel movement from images. It stops before sending another
// step when the images cannot be aligned, input fails, or the window stops settling.
// Neither the application nor the contents of the page supply a scroll distance.
type pageScrollOut struct {
	Notches  int    `json:"notches"`
	Moved    *int   `json:"moved_px,omitempty"`
	Viewport int    `json:"viewport_px,omitempty"`
	Ended    string `json:"ended"`
	// The window drew after a step.
	redrew bool
}

func (p *pageScrollOut) text() string {
	if p.Ended == "page" {
		return fmt.Sprintf("Page scroll moved the view %d logical px, leaving overlap with the previous view.", *p.Moved)
	}
	return fmt.Sprintf("Page scroll stopped after %d wheel notches (%s). Read the returned view before continuing.", p.Notches, p.Ended)
}

func endsWithPage(r *actRequest) bool {
	return len(r.batch) > 0 && r.batch[len(r.batch)-1].Unit == "page"
}

func (s *Server) actPage(ctx, sendCtx context.Context, r *actRequest, out *actOut, sh *shot, st hypr.State, start, end, sendBy time.Time, p *progress, before []hypr.Window) *mcp.CallToolResult {
	var observed *waitOut
	if sh != nil {
		observed = &waitOut{animated: slices.Clone(sh.Animated)}
	}
	a, cur, wait, page, err := s.sendPage(ctx, sendCtx, r, sh, st, start, sendBy, p, observed, true)
	out.Actions, out.Wait, out.Scroll = a, wait, page
	r.captureMode = "window"
	result := s.finish(ctx, r, out, cur, end, nil, a.Delivery != "none", before)
	if err != nil {
		return withError(result, asToolError(err), out, r.batch)
	}
	return result
}

// firstViewRetakes is how many times a page scroll takes its first view again after the window drew, and how many
// times a step takes the view that it measures from again, see sameView.
const firstViewRetakes = 2

// errViewDrew keeps the input of a step from being sent, for another look at the window.
var errViewDrew = errors.New("the window drew after the view")

// settledFirstView takes the first view of a page scroll, of a window that no input in this call has made draw, and
// returns it with the animations that it saw. Nothing has been sent yet, so a frame that comes after the view costs only
// another view. It comes often: a hidden window gets no frame callbacks some time after the last input, and an
// application or XWayland then holds a new frame back for one, which its state does not tell. Rendering the window for
// the view sends it that callback, and the frame arrives right after the view, as a change that the scroll cannot tell
// from the window's own. Frame callbacks can also start an animation that was waiting for them, as GTK 4's overlay
// scrollbar fades out then. A wait sends frame callbacks, shows whether the window drew, and ends while an animation
// goes on, whose boxes it tells. A window that draws anything else all along gets its last view anyway, and stops the
// scroll.
func (s *Server) settledFirstView(ctx, sendCtx context.Context, window string, st hypr.State, sendBy time.Time) (*frame, []hypr.IntRect, error) {
	waitCtx, done := context.WithDeadline(ctx, sendBy)
	defer done()
	var animated []hypr.IntRect
	settle := func(commits *int64, starved bool) (drew bool, err error) {
		_, reply, err := s.catchUp(waitCtx, window, commits, starved)
		switch {
		case ctx.Err() != nil:
			return false, errCancelled
		case errors.Is(err, context.DeadlineExceeded):
			// The scroll reports the deadline.
			return false, nil
		case err != nil:
			return false, err
		}
		animated = mergeAnimated(animated, reply.Animated)
		return reply.RedrawObserved, nil
	}
	f, err := s.captureFrame(sendCtx, window, st.StableID)
	if errors.Is(err, errStarved) {
		if _, err := settle(st.Commits, true); err != nil {
			return nil, nil, err
		}
		f, err = s.captureFrame(sendCtx, window, st.StableID)
		if err != nil {
			return nil, nil, err
		}
	} else if err != nil {
		return nil, nil, err
	}
	for retake := 0; retake < firstViewRetakes; retake++ {
		drew, err := settle(f.reply.Commits, false)
		if err != nil {
			return nil, nil, err
		}
		if !drew {
			break
		}
		next, err := s.captureFrame(sendCtx, window, st.StableID)
		// A window that cannot be taken again now keeps the view it has, which the scroll then finds changed.
		if errors.Is(err, errStarved) || errors.Is(err, errNotSettled) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		f = next
	}
	return f, animated, nil
}

func (s *Server) sendPage(ctx, sendCtx context.Context, r *actRequest, sh *shot, st hypr.State, start, sendBy time.Time, p *progress, observed *waitOut, settle bool) (*actionsOut, hypr.State, *waitOut, *pageScrollOut, error) {
	index := len(r.batch) - 1
	page := &pageScrollOut{Ended: "step_limit"}
	actions := &actionsOut{Done: r.from, Total: len(r.batch), Delivery: "none"}
	var wait *waitOut
	scale := 1.0
	// Tells the server what the scroll measured, once it has a view.
	var remember func(err error)
	finish := func(err error) (*actionsOut, hypr.State, *waitOut, *pageScrollOut, error) {
		if remember != nil {
			remember(err)
		}
		if page.Moved != nil {
			page.Moved = ptr(int(math.Round(float64(*page.Moved) / scale)))
		}
		page.Viewport = int(math.Round(float64(page.Viewport) / scale))
		return actions, st, wait, page, err
	}
	var f *frame
	var err error
	if settle {
		var animated []hypr.IntRect
		f, animated, err = s.settledFirstView(ctx, sendCtx, r.window, st, sendBy)
		if len(animated) > 0 {
			observed = &waitOut{animated: mergeAnimated(slices.Clone(observed.animatedBoxes()), animated)}
		}
	} else {
		// The input of the actions before the scroll got the frame callbacks going, and the wait for it ended quiet.
		f, err = s.captureFrame(sendCtx, r.window, st.StableID)
	}
	if err != nil {
		return finish(err)
	}
	img, err := f.detail.image()
	if err != nil {
		return finish(err)
	}
	scale = f.detail.Scale
	previous := toGray(img)
	previousWait := observed
	direction := int(r.batch[index].DY)
	total, rate, target := 0, 0.0, 0
	wheelX, wheelY := wheelPoint(r.batch[index], sh)
	spot := pageRate{x: wheelX, y: wheelY, width: previous.w, height: previous.h, scale: scale}
	remembered, startsKnown := s.knownPageRate(st.StableID, spot, previous)
	// The view of the last step measured, which the scroll ends with.
	var final grayImage
	remember = func(err error) {
		if err == nil && page.Ended == "page" && rate > 0 && page.Viewport > 0 {
			spot.rate, spot.viewport, spot.view = rate, page.Viewport, sampleView(final)
			s.setPageRate(st.StableID, &spot)
		} else {
			s.setPageRate(st.StableID, nil)
		}
	}
	stopAligning := func() bool { return sendCtx.Err() != nil || time.Until(sendBy) < splitCaptureBudget }
	// measure reads what a step of n notches moved, from the view before it to the view after it, and tells how the
	// scroll ends with it, or "" when it goes on.
	measure := func(before grayImage, from *frame, known *waitOut, drifted []hypr.IntRect, after *frame, current grayImage, waited *waitOut, n int) string {
		if !from.detail.sameGeometry(after.detail) {
			return "geometry_changed"
		}
		// Animations draw on their own, also between the two views, so their pixels say nothing about the movement.
		animated := animationPixels(from.detail, wheelX, wheelY, drifted, known.animatedBoxes(), waited.animatedBoxes())
		alignment := alignViews(before, current, animated, stopAligning)
		final = current
		moved := alignment.shift * direction
		if !alignment.sure {
			return "ambiguous"
		}
		if moved < 0 {
			return "opposite_movement"
		}
		if moved == 0 {
			page.Moved = ptr(total * direction)
			return "no_movement"
		}
		viewport := alignment.bottom - alignment.top
		if viewport < current.h*6/10 || moved > viewport/2 {
			return "partial_view_or_large_step"
		}
		page.Viewport = viewport
		target = int(float64(viewport) * 0.85)
		total += moved
		page.Moved = ptr(total * direction)
		observed := float64(moved) / float64(n)
		// The first step of a scroll that started from what the window's last one measured is held to that distance, as
		// a step after the first notch is held to the notch's: at the end of a page, it falls short.
		expected := rate
		if expected == 0 && startsKnown {
			expected = remembered.rate
		}
		if expected > 0 && observed < expected*0.9 {
			return "movement_shortened"
		}
		rate = max(rate, observed)
		if total >= target || target-total < int(math.Ceil(rate)) {
			return "page"
		}
		return ""
	}
	// What the scroll knew before a step was measured, for measuring it again.
	type scrolled struct {
		total, target, viewport int
		rate                    float64
	}
	// The distance that the step reported goes too: a measurement that fails claims none.
	restore := func(p scrolled) {
		total, target, page.Viewport, rate, page.Moved = p.total, p.target, p.viewport, p.rate, nil
	}
	// The view that the step in hand measures from was taken after stepQuiet alone, see pageStepQuietMs: the step that
	// came to it can be measured again, from the view, the progress and the notches below.
	early := false
	var from struct {
		frame *frame
		gray  grayImage
		wait  *waitOut
		// The boxes of the animations that drew between the view and the step's input, left out of its measurement.
		drifted []hypr.IntRect
		before  scrolled
		n       int
	}
	again := 0
	// settleEarly gives the view that the scroll ends with at the deadline, without another step, the call's quiet time
	// when it had the short quiet alone, as the view that the call returns, with the time that is left. A window that
	// drew meanwhile, or went on drawing, no longer shows what the step was measured to, and too little time is left
	// to measure it again: the scroll claims no distance.
	settleEarly := func() error {
		if !early || wait == nil {
			return nil
		}
		early = false
		drew, err := s.restAfter(ctx, r, f, wait, sendBy)
		if err != nil {
			return err
		}
		if drew || wait.Ended != "quiet" && wait.Ended != "no_redraw" {
			page.Moved = nil
		}
		return nil
	}
	for round := 0; round < pageRounds; round++ {
		if ctx.Err() != nil {
			return finish(errCancelled)
		}
		// Nothing follows the last step, whose view the call returns: it gets the call's quiet time. That is the step
		// that covers the rest of the page, or the step of the last round, which ends the scroll at step_limit.
		n, last := 1, round == pageRounds-1
		if rate > 0 {
			rest := int(math.Floor(float64(target-total) / rate))
			// Each measurement still shares most of the last view. This also
			// gives changing step sizes a chance to stop the loop early.
			n = min(rest, maxNotches, max(1, int(float64(page.Viewport)*0.45/rate)))
			if n < 1 {
				page.Ended = "page"
				break
			}
			last = last || n == rest
		} else if startsKnown {
			// The first step goes half of the page that the window's last scroll at this spot measured, at the distance
			// of a notch that it measured, and the next step, planned from what this one moved, the rest. A notch that
			// moves less far now than then stops the scroll as the end of a page does, and one that moves much farther
			// makes the step larger than half the view, which stops it too.
			n = min(maxNotches, max(1, int(float64(remembered.viewport)*0.85/2/remembered.rate)))
		}
		part := *r
		part.batch = append([]action(nil), r.batch...)
		part.batch[index].Unit, part.batch[index].DY = "notch", float64(direction*n)
		part.from = index
		short := !last && r.quietMs > pageStepQuietMs
		if short {
			part.quietMs, part.passing = pageStepQuietMs, true
		}
		// The window may draw between the view that this step measures from and its input. Asked right before the
		// input, the plugin tells what it drew: the counter alone does not tell a caret that blinks from new content.
		// While the step may take its view again, anything but animation holds the input back for that.
		var drift referenceDrift
		retakes := 0
		part.beforeInput = func(ctx context.Context, cur hypr.State) error {
			drift = s.driftSince(ctx, r.window, f, cur)
			if drift.drewMore() && retakes < firstViewRetakes {
				return errViewDrew
			}
			return nil
		}
		steps := tailSteps(part.batch, index, sh)
		enough := func() bool {
			return time.Until(sendBy) >= sendTime(steps)+time.Duration(r.quietMs)*time.Millisecond+splitCaptureBudget
		}
		if !enough() {
			page.Ended = "deadline"
			if err := settleEarly(); err != nil {
				return finish(err)
			}
			break
		}
		page.Moved = nil
		p.set("scrolling a page")
		a, cur, err := s.send(ctx, sendCtx, &part, steps, sh, st, start, p, targetLocale{})
		late, remeasured, ended := false, false, ""
		for errors.Is(err, errViewDrew) {
			// Nothing of the step has been sent. A view that cannot be taken again ends the retakes: the step goes out and
			// the scroll stops after it, as the reference changed.
			if ctx.Err() != nil {
				return finish(errCancelled)
			}
			retakes++
			p.set("looking at the page again")
			view, gray, known, same := s.sameView(ctx, sendCtx, r.window, cur, f, previous, previousWait.animatedBoxes(), wheelX, wheelY, sendBy)
			switch {
			case same:
				f, previous, previousWait = view, gray, &waitOut{animated: known}
			case view != nil && early && again < firstViewRetakes:
				// The view was taken while the window was still drawing what the step before it set off, which the short
				// quiet of that step let through. That step is measured again, to the view that the window came to rest in.
				again++
				restore(from.before)
				ended = measure(from.gray, from.frame, from.wait, from.drifted, view, gray, &waitOut{animated: known}, from.n)
				f, previous, previousWait, remeasured = view, gray, &waitOut{animated: known}, true
			default:
				// Something else shows: the step goes out, and the scroll stops after it. A first step planned from what the
				// window's last scroll measured goes out as one notch, as without it: a notch may move what shows now much
				// farther, and half a page of them could pass the whole view.
				retakes = firstViewRetakes
				if rate == 0 && startsKnown && n > 1 {
					n = 1
					part.batch[index].DY = float64(direction)
					steps = tailSteps(part.batch, index, sh)
				}
			}
			if remeasured {
				break
			}
			if late = !enough(); late {
				break
			}
			p.set("scrolling a page")
			a, cur, err = s.send(ctx, sendCtx, &part, steps, sh, cur, start, p, targetLocale{})
		}
		st = cur
		if late {
			page.Ended = "deadline"
			if err := settleEarly(); err != nil {
				return finish(err)
			}
			break
		}
		if remeasured {
			if ended == "" {
				// The step in hand is planned again, from what the step before it moved in all.
				round--
				continue
			}
			// The scroll ends with the step before, and nothing more is sent. Its view gets the call's quiet time, and the
			// step is measured once more when the window drew meanwhile: the scroll goes on when it no longer ends there.
			if wait != nil {
				drew, err := s.restAfter(ctx, r, f, wait, sendBy)
				if err != nil {
					return finish(err)
				}
				if wait.Ended != "quiet" && wait.Ended != "no_redraw" {
					// The window went on drawing: the view that the call returns is not the one measured.
					page.Ended, page.Moved = wait.Ended, nil
					break
				}
				if drew {
					view, err := s.captureFrame(sendCtx, r.window, st.StableID)
					if err != nil {
						return finish(err)
					}
					if img, err = view.detail.image(); err != nil {
						return finish(err)
					}
					gray := toGray(img)
					restore(from.before)
					ended = measure(from.gray, from.frame, from.wait, from.drifted, view, gray, wait, from.n)
					f, previous, previousWait, early = view, gray, wait, false
					if ended == "" {
						round--
						continue
					}
				}
			}
			page.Ended = ended
			break
		}
		if a.Delivery != "none" {
			actions = a
		}
		if a.Delivery == "complete" {
			page.Notches += n
		}
		if err != nil {
			if page.Notches > 0 {
				actions.Done, actions.Delivery, actions.FailedIndex = index, "partial", ptr(index)
			}
			return finish(err)
		}
		wait, err = s.waitForWindow(ctx, &part, currentBaseline(cur), dragBaseline(cur), sendBy)
		if err != nil {
			return finish(err)
		}
		page.redrew = page.redrew || wait.RedrawObserved
		if wait.Ended != "quiet" && wait.Ended != "no_redraw" {
			page.Ended = wait.Ended
			break
		}
		next, err := s.captureFrame(sendCtx, r.window, st.StableID)
		if err != nil {
			return finish(err)
		}
		img, err = next.detail.image()
		if err != nil {
			return finish(err)
		}
		current := toGray(img)
		// The scroll ends with this step's view without measuring it. A view that had the short quiet alone gets the
		// call's quiet time first, as the view that the call returns.
		endsUnmeasured := func(reason string) error {
			page.Ended = reason
			if !short {
				return nil
			}
			if _, err := s.restAfter(ctx, r, next, wait, sendBy); err != nil {
				return err
			}
			if wait.Ended != "quiet" && wait.Ended != "no_redraw" {
				page.Ended = wait.Ended
			}
			return nil
		}
		if f.reply.Commits == nil || cur.Commits == nil {
			if err := endsUnmeasured("missing_frame_counter"); err != nil {
				return finish(err)
			}
			break
		}
		drifted, ok := drift.tolerated(f, cur, previousWait, wheelX, wheelY)
		if !ok {
			if err := endsUnmeasured("reference_changed"); err != nil {
				return finish(err)
			}
			break
		}
		if deref(f.reply.SocketID) != deref(cur.SocketID) {
			if err := endsUnmeasured("geometry_changed"); err != nil {
				return finish(err)
			}
			break
		}
		before := scrolled{total, target, page.Viewport, rate}
		ended = measure(previous, f, previousWait, drifted, next, current, wait, n)
		if ended != "" && short {
			// The scroll ends here after all, with a view that had the short quiet alone: it gets the call's quiet time,
			// and the step is measured again when the window drew meanwhile.
			drew, err := s.restAfter(ctx, r, next, wait, sendBy)
			if err != nil {
				return finish(err)
			}
			if wait.Ended != "quiet" && wait.Ended != "no_redraw" {
				// The window went on drawing: the view that the call returns is not the one measured.
				page.Ended, page.Moved = wait.Ended, nil
				break
			}
			short = false
			if drew {
				if next, err = s.captureFrame(sendCtx, r.window, st.StableID); err != nil {
					return finish(err)
				}
				if img, err = next.detail.image(); err != nil {
					return finish(err)
				}
				current = toGray(img)
				restore(before)
				ended = measure(previous, f, previousWait, drifted, next, current, wait, n)
			}
		}
		if ended != "" {
			page.Ended = ended
			break
		}
		from.frame, from.gray, from.wait, from.drifted, from.before, from.n = f, previous, previousWait, drifted, before, n
		previous, f, previousWait = current, next, wait
		early, again = short, 0
	}
	return finish(nil)
}

// referenceDrift is what the window drew between the view that a step of a page scroll measures from and the step's
// input, as the plugin told right before the input.
type referenceDrift struct {
	// The counter had moved, on the same socket, so the plugin was asked.
	asked bool
	drawn hypr.Drawn
	err   error
}

func (s *Server) driftSince(ctx context.Context, window string, f *frame, cur hypr.State) referenceDrift {
	if f.reply.Commits == nil || cur.Commits == nil || *cur.Commits == *f.reply.Commits || deref(cur.SocketID) != deref(f.reply.SocketID) {
		return referenceDrift{}
	}
	drawn, err := s.hypr.Drawn(ctx, window, *f.reply.Commits)
	return referenceDrift{asked: true, drawn: drawn, err: err}
}

// drewMore tells whether the plugin answered that the window drew anything but animation.
func (d referenceDrift) drewMore() bool {
	return d.asked && d.err == nil && !d.drawn.OnlyAnimation
}

// animationPixels are the boxes of animations, from lists in window-local logical pixels, in the pixels of a view.
// Those that hold the point where the wheel goes stay out: what the wheel acts on is never left out of a comparison.
func animationPixels(d *detail, x, y float64, lists ...[]hypr.IntRect) []image.Rectangle {
	var pixels []image.Rectangle
	for _, boxes := range lists {
		for _, box := range boxes {
			if px := d.pixelsOf(box); !px.Empty() && !holds(box, x, y) {
				pixels = append(pixels, px)
			}
		}
	}
	return pixels
}

// sameView takes the view that a step measures from again, after the window drew something in it that the plugin does
// not take for an animation, and nothing of the step has been sent. That is often the start of an animation: the first
// two frames of a caret's fade or of a scrollbar's, which the plugin takes for one from the third on. The wait lets
// the window draw until nothing but animation has come for a while, and tells the animations that it saw, which are
// known before the input and not from what the scroll sets off. The new view replaces the old one only when it shows
// the same outside the boxes of the animations known by then and the scrollbar's strip: new content elsewhere fails
// the comparison. It returns the view, its gray image and the animations known.
func (s *Server) sameView(ctx, sendCtx context.Context, window string, cur hypr.State, f *frame, previous grayImage, known []hypr.IntRect, x, y float64,
	sendBy time.Time) (*frame, grayImage, []hypr.IntRect, bool) {
	// The view comes back also when it shows something else, for a step that can be measured again.
	waitCtx, done := context.WithDeadline(ctx, sendBy)
	defer done()
	_, reply, err := s.catchUp(waitCtx, window, f.reply.Commits, false)
	if err != nil || ctx.Err() != nil {
		return nil, grayImage{}, nil, false
	}
	known = mergeAnimated(slices.Clone(known), reply.Animated)
	next, err := s.captureFrame(sendCtx, window, cur.StableID)
	if err != nil || deref(next.reply.SocketID) != deref(f.reply.SocketID) || !f.detail.sameGeometry(next.detail) {
		return nil, grayImage{}, nil, false
	}
	img, err := next.detail.image()
	if err != nil {
		return nil, grayImage{}, nil, false
	}
	gray := toGray(img)
	stop := func() bool { return sendCtx.Err() != nil || time.Until(sendBy) < splitCaptureBudget }
	return next, gray, known, alignViews(previous, gray, animationPixels(f.detail, x, y, known), stop).unchanged
}

// pageRate is what a page scroll that went a whole page measured, where its wheel went in window-local logical pixels,
// in views of a size in pixels and a scale: how far a notch moved the view, and the height of the rows that scrolled,
// in the views' pixels.
type pageRate struct {
	x, y          float64
	width, height int
	scale         float64
	rate          float64
	viewport      int
	// The view that the scroll ended with, and when it was kept.
	view pageView
	kept time.Time
}

// maxPageRates is how many windows the server keeps what their last page scroll measured for: the least recent goes.
const maxPageRates = 16

// pageRateRadius is how near, in logical pixels, the wheel of a page scroll has to go to where the window's last page
// scroll went for it to start from what that one measured: the same spot of the same pane. Agents that page through a
// list send each page scroll to the point of the one before.
const pageRateRadius = 24

// knownPageRate tells what the last page scroll of the window measured, when it went a whole page at this spot, in
// views of the same size and scale. The page scroll then starts without its first notch, which only measures how far a
// notch goes and costs a step of its own: a wait, a view and a measurement, and in Firefox, which animates every notch
// for up to 370 ms, the animation. What the steps move is measured all the same.
//
// The first view has to show what the last scroll ended with, at the same place, apart from what edits since changed,
// see pageView.stillShows. A notch can move content of another size, as a page that the browser zoomed or another tab,
// much farther than the notch that was measured, and the first step, which goes half a page before anything is
// measured, would then go past the whole view and leave rows unseen. The notch that measures first can not.
func (s *Server) knownPageRate(window string, at pageRate, first grayImage) (pageRate, bool) {
	s.mu.Lock()
	known, ok := s.pageRates[window]
	s.mu.Unlock()
	if !ok || window == "" || known.width != at.width || known.height != at.height || known.scale != at.scale ||
		math.Abs(known.x-at.x) > pageRateRadius || math.Abs(known.y-at.y) > pageRateRadius || !known.view.stillShows(first) {
		return pageRate{}, false
	}
	return known, true
}

// setPageRate keeps what a page scroll of the window measured, or forgets what the last one did, with nil.
func (s *Server) setPageRate(window string, measured *pageRate) {
	if window == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if measured == nil {
		delete(s.pageRates, window)
		return
	}
	if _, ok := s.pageRates[window]; !ok && len(s.pageRates) >= maxPageRates {
		oldest := ""
		for w, r := range s.pageRates {
			if oldest == "" || r.kept.Before(s.pageRates[oldest].kept) {
				oldest = w
			}
		}
		delete(s.pageRates, oldest)
	}
	measured.kept = time.Now()
	s.pageRates[window] = *measured
}

// pageViewRowStep is the step between the rows of a view that a pageView keeps.
const pageViewRowStep = 4

// pageView is every pageViewRowStep-th row of a view, in gray levels.
type pageView struct {
	w, h int
	pix  []uint8
}

func sampleView(g grayImage) pageView {
	v := pageView{w: g.w, h: (g.h + pageViewRowStep - 1) / pageViewRowStep}
	v.pix = make([]uint8, v.w*v.h)
	for r := 0; r < v.h; r++ {
		row := g.pix[r*pageViewRowStep*g.w:][:g.w]
		for x, p := range row {
			v.pix[r*v.w+x] = uint8(min(255, max(0, p)))
		}
	}
	return v
}

// stillShows tells whether the view g shows what v kept, at the same place: fewer than half of the kept rows with
// content in either view differ, by more than 16 gray levels in a pixel as alignViews tells a changed row, outside the
// strip of an overlay scrollbar. What an agent changes between page scrolls, as boxes that it ticks or fields that it
// fills, is a few rows. Content that moved, was zoomed or was replaced changes nearly every row that has any. Rows
// that are blank in both views tell nothing, and a page mostly of blank rows, as the end of a form, would pass with
// any content in the rest.
func (v pageView) stillShows(g grayImage) bool {
	if v.w != g.w || v.h != (g.h+pageViewRowStep-1)/pageViewRowStep || v.h == 0 || v.w <= scrollStripPx {
		return false
	}
	shown, differ := 0, 0
	for r := 0; r < v.h; r++ {
		kept, now := v.pix[r*v.w:][:v.w-scrollStripPx], g.pix[r*pageViewRowStep*g.w:][:g.w-scrollStripPx]
		blank := true
		for x := range kept {
			if d := float32(kept[x]) - float32(kept[0]); d > 16 || d < -16 {
				blank = false
				break
			}
			if d := now[x] - now[0]; d > 16 || d < -16 {
				blank = false
				break
			}
		}
		if blank {
			continue
		}
		shown++
		for x := range kept {
			if d := now[x] - float32(kept[x]); d > 16 || d < -16 {
				differ++
				break
			}
		}
	}
	return shown > 0 && differ*2 < shown
}

// pageStepQuietMs is the quiet time of a step of a page scroll that another step follows, when the call's is longer.
// The call's quiet time is for the view that the call returns. A step's view is only measured, and before the next step
// goes out the plugin tells whether the window drew anything but animation after it: then the window is given time, the
// view is taken again and the step measured again, see sendPage. So a window that was still drawing costs another look,
// and no wrong measure, and the time only decides how often that is: three of the frame callbacks that a window which is
// moving draws at. Windows of GTK, Qt and Tk drew nothing after the wheel's input, and those of Chromium and Firefox
// for 110 to 370 ms without a pause, in the 580 page scrolls of the stock task's runs.
const pageStepQuietMs = 50

// pageRounds is the most steps that a page scroll sends.
const pageRounds = 6

// restAfter gives the window the call's quiet time after a view of a page scroll that had less, adds the wait to w, and
// tells whether the window drew anything but animation since the view, or may have.
func (s *Server) restAfter(ctx context.Context, r *actRequest, view *frame, w *waitOut, sendBy time.Time) (drew bool, err error) {
	remaining := time.Until(sendBy).Milliseconds()
	if view.reply.Commits == nil || remaining < 1 {
		return false, nil
	}
	reply, err := s.wait(ctx, r.window, hypr.WaitArgs{Since: *view.reply.Commits, QuietMs: r.quietMs, DeadlineMs: int(remaining), ID: s.waitID(), HoldBusy: true})
	var pe *hypr.Error
	switch {
	case errors.As(err, &pe) && pe.Code == "window_gone":
		w.Ended = "window_closed"
		return false, nil
	case ctx.Err() != nil:
		w.Ended, w.Summary = "cancelled", ""
		return false, nil
	case err != nil:
		return false, err
	}
	w.Commits += reply.CommitsSince
	w.animated = mergeAnimated(w.animated, reply.Animated)
	w.QuietMs, w.ElapsedMs, w.held = reply.QuietMs, w.ElapsedMs+reply.ElapsedMs, w.held+reply.HeldMs
	// What comes after the call's wait, as the watch for a redraw after input, counts from the end of this one.
	w.counter = reply.Commits
	if reply.Ended != "quiet" {
		resizing := reply.Ended == "timeout" && reply.Resizing
		w.Ended, w.Summary, w.Resizing = reply.Ended, waitSummary(reply.Ended, true, resizing), resizing
		return false, nil
	}
	if reply.CommitsSince == 0 {
		return false, nil
	}
	if !w.RedrawObserved {
		// The window drew after all, as an input that it answers late: the wait saw the redraw.
		w.Ended, w.Summary, w.RedrawObserved = reply.Ended, waitSummary(reply.Ended, true, false), true
	}
	drawn, err := s.hypr.Drawn(ctx, r.window, *view.reply.Commits)
	return err != nil || !drawn.OnlyAnimation, nil
}

// tolerated tells whether the step may measure from its view f although the window drew after it, before the input
// that cur was read for. It may when every commit since was part of an animation: the plugin tells that by what each
// commit damaged, as it came, from the commits before it alone. So the animations that the scroll itself starts, as an
// overlay scrollbar that shows, excuse nothing that came before it. The boxes that those commits damaged come back:
// outside them the window still showed f when the input went out, and the alignment leaves them out. A change within
// such a box is not told from the animation, which is why none of them may hold the point that the wheel goes to, where a
// change could be of what takes the wheel.
//
// A plugin without the command leaves the rule from before it: a counter that moved stops the scroll unless every
// animation known before the step lies in the scrollbar's strip.
func (d referenceDrift) tolerated(f *frame, cur hypr.State, known *waitOut, x, y float64) ([]hypr.IntRect, bool) {
	if *f.reply.Commits == *cur.Commits {
		return nil, true
	}
	var pe *hypr.Error
	switch {
	case !d.asked, errors.As(d.err, &pe) && pe.Code == "invalid_arguments":
		return nil, onlyScrollbarAnimation(known, f.detail)
	case d.err != nil, !d.drawn.OnlyAnimation, deref(d.drawn.SocketID) != deref(f.reply.SocketID):
		return nil, false
	}
	for _, box := range d.drawn.Animated {
		if holds(box, x, y) {
			return nil, false
		}
	}
	return d.drawn.Animated, true
}

// wheelPoint is where a scroll action sends the wheel, in window-local logical pixels.
func wheelPoint(a action, sh *shot) (x, y float64) {
	if sh = a.in(sh); sh == nil {
		return a.X, a.Y
	}
	return sh.toLogical(a.X, a.Y)
}

// holds tells whether the box, or the logical pixel around it that its edge can reach into, holds the point.
func holds(box hypr.IntRect, x, y float64) bool {
	return x >= float64(box.X-1) && x < float64(box.X+box.Width+1) && y >= float64(box.Y-1) && y < float64(box.Y+box.Height+1)
}

// Overlay scrollbars can keep committing after a settled view. The image
// alignment already excludes their strip; their known animation need not
// invalidate the last observation of the content.
func onlyScrollbarAnimation(wait *waitOut, d *detail) bool {
	if wait == nil || len(wait.animated) == 0 {
		return false
	}
	for _, a := range wait.animated {
		if float64(a.X) < d.Frame.X+d.Frame.Width-float64(scrollStripPx)/d.Scale || float64(a.X+a.Width) > d.Frame.X+d.Frame.Width {
			return false
		}
	}
	return true
}
