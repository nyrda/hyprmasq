package server

import (
	"image"
	"math"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
)

const (
	scrollStripPx       = 16
	scrollAmbiguousRows = 8
	scrollAmbiguity     = 3
)

type grayImage struct {
	w, h int
	pix  []float32
}

func toGray(img image.Image) grayImage {
	b := img.Bounds()
	g := grayImage{w: b.Dx(), h: b.Dy(), pix: make([]float32, b.Dx()*b.Dy())}
	if n, ok := img.(*image.NRGBA); ok {
		for y := 0; y < g.h; y++ {
			row := n.Pix[y*n.Stride:]
			for x := 0; x < g.w; x++ {
				p := row[4*x:]
				g.pix[y*g.w+x] = float32(54*int(p[0])+183*int(p[1])+19*int(p[2])) / 256
			}
		}
		return g
	}
	for y := 0; y < g.h; y++ {
		for x := 0; x < g.w; x++ {
			r, gr, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			g.pix[y*g.w+x] = float32(54*(r>>8)+183*(gr>>8)+19*(bl>>8)) / 256
		}
	}
	return g
}

// viewAlignment is what alignViews found.
type viewAlignment struct {
	shift int
	sure  bool
	// The rows that scrolled.
	top, bottom int
	// Nothing changed but a strip of scrollStripPx at the right edge, as an overlay scrollbar that fades.
	unchanged bool
}

// alignViews is scrollShift, and tells too whether nothing changed at all. It gives up, unsure,
// once stop says so.
//
// The boxes of animated, in the images' pixels, hold animations, as a caret that blinks or a spinner, which draw on
// their own between the two views. A difference within them tells neither which rows scrolled nor which columns
// changed: a spinner in a toolbar would else make the rows from it down to the list below look like part of what
// scrolled, and the view taller than it is. Nor does it tell the shift: an animation over the content that scrolls
// differs at every shift, and would make the true one look no better than the others.
func alignViews(a, b grayImage, animated []image.Rectangle, stop func() bool) viewAlignment {
	if a.w != b.w || a.h != b.h || a.h < 16 {
		return viewAlignment{}
	}
	h, w := b.h, b.w
	// The pixels that an animation's box holds, in either view: the boxes are places of the window, not of the content.
	var masked []bool
	for _, box := range animated {
		box = box.Intersect(image.Rect(0, 0, w, h))
		if box.Empty() {
			continue
		}
		if masked == nil {
			masked = make([]bool, w*h)
		}
		for y := box.Min.Y; y < box.Max.Y; y++ {
			row := masked[y*w+box.Min.X : y*w+box.Max.X]
			for x := range row {
				row[x] = true
			}
		}
	}
	same := make([]bool, h)
	changed := make([]bool, w)
	kept := 0
	for y := 0; y < h; y++ {
		ra, rb := a.pix[y*w:(y+1)*w], b.pix[y*w:(y+1)*w]
		same[y] = true
		for x := range rb {
			if d := rb[x] - ra[x]; d > 16 || d < -16 {
				if masked != nil && masked[y*w+x] {
					continue
				}
				same[y], changed[x] = false, true
			}
		}
		if same[y] {
			kept++
		}
	}
	// The columns that changed somewhere, which alone tell the shift: a narrow column of text, as a list of names on a
	// wide page that is blank otherwise, would hide between the columns of a fixed step. About 480 of them are compared
	// in a coarse pass, and every other one in a fine one.
	var cols []int
	for x, c := range changed {
		// An overlay scrollbar at the right edge moves its own way, not with the content.
		if c && x < w-scrollStripPx {
			cols = append(cols, x)
		}
	}
	coarseStep := max(1, len(cols)/480)
	// Nothing changed, or only a strip at the right edge, where an overlay scrollbar fades: a control that changed, as a
	// digit of a spin box, is narrow too, and is a change.
	if len(cols) == 0 {
		return viewAlignment{sure: true, bottom: h, unchanged: true}
	}
	if kept*100 > 95*h {
		return viewAlignment{sure: true, bottom: h}
	}
	top, bottom := 0, h
	for top < h && same[top] {
		top++
	}
	for bottom > top && same[bottom-1] {
		bottom--
	}
	// Content beside the columns that changed, which stayed where it was in the rows that scrolled, is a pane of its
	// own, as a list beside a fixed panel: the part that scrolled is then no view of the whole window. A page that is
	// blank beside a narrow column of text has nothing there.
	// A fixed pane has content that varies down its columns. A thin vertical
	// frame or scrollbar edge is nearly constant along its height. Ignore
	// columns whose variation occupies at most 5% of the band, including the
	// few corner pixels where a frame meets a horizontal edge.
	textured := make([]bool, w)
	for x := 1; x < w-scrollStripPx; x++ {
		if changed[x] {
			continue
		}
		var levels [16]int
		n := 0
		for y := top; y < bottom; y += 2 {
			levels[min(15, max(0, int(b.pix[y*w+x])/16))]++
			n++
		}
		mode := 0
		for i := range levels {
			if levels[i] > levels[mode] {
				mode = i
			}
		}
		different := 0
		for y := top; y < bottom; y += 2 {
			if d := b.pix[y*w+x] - float32(mode*16+8); d > 24 || d < -24 {
				different++
			}
		}
		textured[x] = different*20 > n
	}
	stayed, beside := 0, 0
	for y := top; y < bottom; y += 2 {
		rb := b.pix[y*w : (y+1)*w]
		for x := 1; x < w-scrollStripPx; x++ {
			if changed[x] || changed[x-1] {
				continue
			}
			beside++
			if !textured[x] && !textured[x-1] {
				continue
			}
			if d := rb[x] - rb[x-1]; d > 16 || d < -16 {
				stayed++
			}
		}
	}
	if beside > 0 && stayed*200 > beside {
		return viewAlignment{top: top, bottom: bottom}
	}
	minRows := max(h/7, 16)
	fineStep := max(1, coarseStep/2)
	// The mean of the squared differences at a shift, in some rows and columns. It gives up once their sum exceeds most,
	// with that sum.
	residual := func(o, rowStep, colStep int, most float64) (r float64, over bool) {
		lo, hi := max(top, top-o), min(bottom, bottom-o)
		if hi-lo < minRows {
			return math.Inf(1), false
		}
		var sum float64
		n := 0
		for y := lo; y < hi; y += rowStep {
			if sum > most {
				return sum, true
			}
			ra, rb := a.pix[(y+o)*w:], b.pix[y*w:]
			for i := 0; i < len(cols); i += colStep {
				// A pixel of the content that an animation covers in either view says nothing of this shift.
				if masked != nil && (masked[y*w+cols[i]] || masked[(y+o)*w+cols[i]]) {
					continue
				}
				d := float64(rb[cols[i]] - ra[cols[i]])
				sum += d * d
				n++
			}
		}
		if n == 0 {
			return math.Inf(1), false
		}
		return sum / float64(n), false
	}
	fine := func(o int) float64 {
		r, _ := residual(o, 2, fineStep, math.Inf(1))
		return r
	}
	// The residuals of many shifts, each as the function gives it alone, on all the processors at once: a page scroll
	// compares views after every one of its steps, and the shifts are most of the time that takes. The search stops,
	// unsure, once stop says so, which is asked every polls residuals of the whole search, whichever worker and pass
	// computes them.
	const polls = 32
	var stopped atomic.Bool
	var calls atomic.Int64
	residuals := func(shifts []int, residual func(o int) float64) []float64 {
		out := make([]float64, len(shifts))
		var next atomic.Int64
		var workers sync.WaitGroup
		for range min(runtime.GOMAXPROCS(0), len(shifts)) {
			workers.Add(1)
			go func() {
				defer workers.Done()
				for {
					i := int(next.Add(1)) - 1
					if i >= len(shifts) {
						return
					}
					if calls.Add(1)%polls == 0 && stop() {
						stopped.Store(true)
					}
					if stopped.Load() {
						out[i] = math.Inf(1)
						continue
					}
					out[i] = residual(shifts[i])
				}
			}()
		}
		workers.Wait()
		return out
	}
	// Most shifts match so badly that their first rows tell that their fine residual is above limit, which the one of a
	// likely shift gives: they are neither the best shift nor make it unsure. The coarse pass drops them there. The
	// pixels that tell it are among those of both passes, every sharedStep-th column, so the sum of a few of them is a
	// lower bound for both.
	sharedStep := coarseStep
	if coarseStep%fineStep != 0 {
		sharedStep *= fineStep
	}
	last := bottom - top - minRows
	if last < 0 {
		return viewAlignment{top: top, bottom: bottom}
	}
	likely, found := likelyShift(a, b, cols, top, bottom, minRows, func(n int) bool { return n%polls == 0 && stop() })
	if !found {
		return viewAlignment{top: top, bottom: bottom}
	}
	limit := scrollAmbiguity * math.Max(fine(likely), 0.5)
	// What the coarse residual of a dropped shift is at least.
	atLeast := make([]float64, 2*last+1)
	// An animation covers all that the coarse pass compares at some shift, which only a neighbour of it leads to then.
	var covered atomic.Bool
	coarseResidual := func(o int) float64 {
		rows := min(bottom, bottom-o) - max(top, top-o)
		r, over := residual(o, 8, sharedStep, limit*float64(samples(rows, 2)*samples(len(cols), fineStep)))
		if over {
			atLeast[o+last] = r / float64(samples(rows, 8)*samples(len(cols), coarseStep))
			return math.Inf(1)
		}
		if sharedStep != coarseStep {
			r, _ = residual(o, 8, coarseStep, math.Inf(1))
		}
		if math.IsInf(r, 1) {
			covered.Store(true)
		}
		return r
	}
	type cand struct {
		o int
		r float64
	}
	// The best six of the shifts, the best one first, and three around each of them.
	around := func(from []cand) (picked []cand, shifts []int) {
		for i := 0; i < 6 && i < len(from); i++ {
			for j := i + 1; j < len(from); j++ {
				if from[j].r < from[i].r {
					from[i], from[j] = from[j], from[i]
				}
			}
		}
		picked = from[:min(6, len(from))]
		for _, c := range picked {
			for o := c.o - 3; o <= c.o+3; o++ {
				shifts = append(shifts, o)
			}
		}
		return picked, shifts
	}
	// Coarse, on every shift, as sharp text matches at one shift alone, with a few rows and columns, then in full around
	// the best six.
	var every []int
	for o := -last; o <= last; o++ {
		every = append(every, o)
	}
	for {
		for i := range atLeast {
			atLeast[i] = math.Inf(1)
		}
		var coarse []cand
		for i, r := range residuals(every, coarseResidual) {
			if !math.IsInf(r, 1) {
				coarse = append(coarse, cand{every[i], r})
			}
		}
		if covered.Load() && !math.IsInf(limit, 1) && !stopped.Load() {
			limit = math.Inf(1)
			continue
		}
		if len(coarse) == 0 || stopped.Load() {
			return viewAlignment{top: top, bottom: bottom}
		}
		picked, near := around(coarse)
		worst := picked[len(picked)-1].r
		best, bestR := 0, math.Inf(1)
		for i, r := range residuals(near, fine) {
			if r < bestR {
				best, bestR = near[i], r
			}
		}
		// The best of the shifts farther away, found among all coarse ones and refined as finely as the best one: content
		// that repeats, as a grid's lines, matches as well a whole number of its periods off.
		var far []cand
		for _, c := range coarse {
			if d := c.o - best; d > scrollAmbiguousRows || d < -scrollAmbiguousRows {
				far = append(far, c)
			}
		}
		picked, near = around(far)
		if len(picked) > 0 {
			worst = max(worst, picked[len(picked)-1].r)
		}
		var others []int
		for _, o := range near {
			if d := o - best; d > scrollAmbiguousRows || d < -scrollAmbiguousRows {
				others = append(others, o)
			}
		}
		otherR := math.Inf(1)
		for _, r := range residuals(others, fine) {
			otherR = min(otherR, r)
		}
		if stopped.Load() {
			return viewAlignment{top: top, bottom: bottom}
		}
		// Dropping changed nothing when the dropped shifts match worse than those picked, which are then the ones picked
		// among all, and too badly to make the best one unsure. Otherwise the likely shift misled, and none is dropped.
		// With fewer than six picked, those that a dropped one would lead to are dropped too, or picked themselves.
		unsureBelow := scrollAmbiguity * math.Max(bestR, 0.5)
		if limit >= unsureBelow && worst < slices.Min(atLeast) {
			return viewAlignment{shift: best, sure: otherR >= unsureBelow, top: top, bottom: bottom}
		}
		limit = math.Inf(1)
	}
}

// samples is how many of n rows or columns a pass with the step compares.
func samples(n, step int) int {
	return (n + step - 1) / step
}

// likelyShift is the shift at which the mean gray levels of the rows, in the columns cols, match best, or false once stop,
// which gets the number of shifts compared so far, says so.
func likelyShift(a, b grayImage, cols []int, top, bottom, minRows int, stop func(n int) bool) (int, bool) {
	means := func(g grayImage) []float32 {
		m := make([]float32, bottom-top)
		for y := range m {
			row := g.pix[(y+top)*g.w:]
			for i := 0; i < len(cols); i += max(1, len(cols)/480) {
				m[y] += row[cols[i]]
			}
		}
		return m
	}
	ma, mb := means(a), means(b)
	best, bestR := 0, math.Inf(1)
	for o := minRows - len(ma); o <= len(ma)-minRows; o++ {
		if stop(o + len(ma) - minRows) {
			return 0, false
		}
		lo, hi := max(0, -o), min(len(ma), len(ma)-o)
		var sum float32
		for y := lo; y < hi; y++ {
			d := mb[y] - ma[y+o]
			sum += d * d
		}
		if r := float64(sum) / float64(hi-lo); r < bestR {
			best, bestR = o, r
		}
	}
	return best, true
}
