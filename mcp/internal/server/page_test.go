package server

import (
	"encoding/json"
	"fmt"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func scrollShift(a, b grayImage) (int, bool, int, int) {
	v := alignViews(a, b, nil, func() bool { return false })
	return v.shift, v.sure, v.top, v.bottom
}

// page draws a long page, scrolled down by offset logical pixels, under a toolbar 20 pixels high that stays: rows of
// text-like blocks that differ from row to row, so that no other shift matches.
func page(offset float64) func(x, y float64) uint8 {
	return func(x, y float64) uint8 {
		if y < 20 {
			if int(x)/9%2 == 0 {
				return 60
			}
			return 200
		}
		line := uint32(int(y+offset) / 6)
		word := uint32(int(x)/13) + line*7
		if (line*73856093^word*19349663)>>7%7 < 3 {
			return 30
		}
		return 240
	}
}

func grayOf(paint func(x, y float64) uint8, w, h int) grayImage {
	g := grayImage{w: w, h: h, pix: make([]float32, w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			g.pix[y*w+x] = float32(paint(float64(x)+0.5, float64(y)+0.5))
		}
	}
	return g
}

// The alignment finds how far the content moved and the rows that scrolled below a toolbar, and is never sure of a wrong
// shift of a page whose rows repeat, as a spreadsheet's empty ones do.
func TestScrollShift(t *testing.T) {
	shift, sure, top, bottom := scrollShift(grayOf(page(0), 320, 200), grayOf(page(42), 320, 200))
	if shift != 42 || !sure || top != 20 || bottom != 200 {
		t.Errorf("shift %d sure %v rows %d to %d", shift, sure, top, bottom)
	}
	// Empty cells, as in a spreadsheet, match at every whole number of rows: without row numbers, a shift by part of a
	// row is not sure, and with row numbers that differ, a sure shift is the true one.
	grid := func(offset float64, numbered bool) func(x, y float64) uint8 {
		return func(x, y float64) uint8 {
			if row := uint32(int(y+offset) / 12); numbered && x < 24 && (row*2654435761)>>(uint32(x)/4+3)&1 == 1 {
				return 0
			}
			if int(y+offset)%12 == 0 || int(x)%40 == 0 {
				return 120
			}
			return 250
		}
	}
	if _, sure, _, _ := scrollShift(grayOf(grid(0, false), 320, 200), grayOf(grid(42, false), 320, 200)); sure {
		t.Error("sure of a grid without row numbers")
	}
	if shift, sure, _, _ := scrollShift(grayOf(grid(0, true), 320, 200), grayOf(grid(42, true), 320, 200)); sure && shift != 42 {
		t.Errorf("a grid with row numbers: sure of shift %d", shift)
	}
	// Short labels down the left edge of a wide window that is blank otherwise, as a list of names: thin strokes, a
	// few pixels a row, that move with the page and match at one shift alone.
	labels := func(offset float64) func(x, y float64) uint8 {
		return func(x, y float64) uint8 {
			// An overlay scrollbar's thumb at the right edge, which moves its own way.
			if x >= 1274 {
				if y >= offset/10 && y < offset/10+60 {
					return 120
				}
				return 246
			}
			line, in := int(y+offset)/25, int(y+offset)%25
			if x < 24 && in >= 6 && in < 14 && (uint32(line)*2654435761^uint32(x)*40503^uint32(in)*9973)>>9%9 == 0 {
				return 40
			}
			return 246
		}
	}
	if shift, sure, _, _ := scrollShift(grayOf(labels(0), 1280, 400), grayOf(labels(131), 1280, 400)); shift != 131 || !sure {
		t.Errorf("labels: shift %d sure %v", shift, sure)
	}
	if shift, sure, _, _ := scrollShift(grayOf(page(0), 320, 200), grayOf(page(0), 320, 200)); shift != 0 || !sure {
		t.Errorf("unchanged: shift %d sure %v", shift, sure)
	}
}

func TestPageBordersAreNotFixedPanes(t *testing.T) {
	bordered := func(offset float64) func(float64, float64) uint8 {
		return func(x, y float64) uint8 {
			if x == 8.5 || x == 778.5 {
				return 0
			}
			if x >= 30 && x < 130 {
				return page(offset)(x, y)
			}
			return 240
		}
	}
	v := alignViews(grayOf(bordered(0), 800, 600), grayOf(bordered(42), 800, 600), nil, func() bool { return false })
	if !v.sure || v.shift != 42 {
		t.Fatalf("bordered page: %+v", v)
	}
	panes := func(offset float64) func(float64, float64) uint8 {
		return func(x, y float64) uint8 {
			if x >= 200 {
				return page(0)(x, y)
			}
			return page(offset)(x, y)
		}
	}
	v = alignViews(grayOf(panes(0), 320, 200), grayOf(panes(42), 320, 200), nil, func() bool { return false })
	if v.sure {
		t.Fatalf("a fixed content pane: %+v", v)
	}
}

// The coarse pass drops the shifts whose first rows match too badly. Rows that repeat but for a slight tint, a gray level
// or two darker each time, match one repeat off almost as well as at the true shift: one level still makes the shift
// unsure, and two do not. Rows whose mean gray is the same everywhere give no hint of a likely shift, and the true one is
// found all the same. In the wide window, the coarse and the fine pass share only some of their columns.
func TestScrollShiftDropsNoShiftThatCounts(t *testing.T) {
	bit := func(x, line int) bool { return (uint32(line)*2654435761^uint32(x)*40503)*2246822519>>13&1 == 1 }
	repeats := func(tint int) func(offset int) func(x, y float64) uint8 {
		return func(offset int) func(x, y float64) uint8 {
			return func(x, y float64) uint8 {
				line := int(y) + offset
				level := 200 - tint*(line/60)
				if bit(int(x)/3, line%60) {
					level -= 60
				}
				return uint8(level)
			}
		}
	}
	evenRows := func(offset int) func(x, y float64) uint8 {
		return func(x, y float64) uint8 {
			// One of each two neighbours is dark.
			if bit(int(x)/2, int(y)+offset) == (int(x)%2 == 0) {
				return 40
			}
			return 220
		}
	}
	for _, c := range []struct {
		name string
		page func(offset int) func(x, y float64) uint8
		sure bool
	}{
		{"repeats one level apart", repeats(1), false},
		{"repeats two levels apart", repeats(2), true},
		{"rows of one mean gray", evenRows, true},
	} {
		for _, width := range []int{320, 2560} {
			shift, sure, _, _ := scrollShift(grayOf(c.page(0), width, 200), grayOf(c.page(42), width, 200))
			if sure != c.sure || sure && shift != 42 {
				t.Errorf("%s, %d wide: shift %d sure %v", c.name, width, shift, sure)
			}
		}
	}
}

// Animations can cover all the rows that the coarse pass compares at some shift, which is then found only around a
// neighbour that matches badly. That neighbour is not dropped: it leads to the true shift, or, in rows that repeat, to
// another one that matches as well.
func TestScrollShiftFindsCoveredOnes(t *testing.T) {
	for _, c := range []struct {
		name    string
		level   func(line int) int
		height  int
		covered []int
		sure    bool
	}{
		{"the true shift", func(line int) int { return 100*(line%2) + 6*line }, 24, []int{1, 9, 17}, true},
		{"another repeat", func(line int) int { return 25 * (line % 6) }, 23, []int{7, 9, 15, 17}, false},
	} {
		view := func(offset int) grayImage {
			return grayOf(func(_, y float64) uint8 { return uint8(c.level(int(y) + offset)) }, 17, c.height)
		}
		var boxes []image.Rectangle
		for _, y := range c.covered {
			boxes = append(boxes, image.Rect(0, y, 17, y+1))
		}
		if v := alignViews(view(0), view(1), boxes, func() bool { return false }); v.sure != c.sure || v.sure && v.shift != 1 {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
}

// An animation that stays in place over the content that scrolls, as a banner that fades, differs between the views at
// every shift. Its box, which the plugin tells, is left out of the comparison of the shifts too, so the shift of the
// content around it is as sure as without it.
func TestScrollShiftAroundAnAnimationInTheContent(t *testing.T) {
	box := image.Rect(100, 60, 180, 160)
	animating := func(offset float64, level uint8) func(x, y float64) uint8 {
		return func(x, y float64) uint8 {
			if image.Pt(int(x), int(y)).In(box) {
				return level
			}
			return page(offset)(x, y)
		}
	}
	a, b := grayOf(animating(0, 0), 320, 200), grayOf(animating(42, 255), 320, 200)
	v := alignViews(a, b, []image.Rectangle{box}, func() bool { return false })
	if !v.sure || v.shift != 42 || v.top != 20 || v.bottom != 200 {
		t.Errorf("with the animation's box: %+v", v)
	}
	// Without the box the same pixels are a change that no shift explains.
	if v := alignViews(a, b, nil, func() bool { return false }); v.sure {
		t.Errorf("without the animation's box: %+v", v)
	}
}

// Independent painted offsets represent a wheel moving 15 logical pixels per
// notch in a 180-pixel viewport below a fixed toolbar. A page must expose new
// content without losing the overlap, in either direction, after edits too.
func TestPageScrollKeepsOverlap(t *testing.T) {
	for _, direction := range []int{1, -1} {
		for _, prefix := range []bool{false, true} {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
			e.screenshot(`{"window":"0xa1"}`)
			paints := []func(float64, float64) uint8{page(float64(300 + direction*15)), page(float64(300 + direction*90)), page(float64(300 + direction*150))}
			actions := ""
			if prefix {
				paints = append([]func(float64, float64) uint8{page(300)}, paints...)
				actions = `{"action":"click","x":20,"y":20},`
			}
			paintOnWaits(e, nil, paints...)
			request := `{"window":"0xa1","shot":"s1","actions":[` + actions + `{"action":"scroll","x":200,"y":100,"unit":"page","dy":` + strconv.Itoa(direction) + `}]}`
			if prefix {
				way := "down"
				if direction < 0 {
					way = "up"
				}
				request = `{"window":"0xa1","shot":"s1","actions":[{"action":"click","x":20,"y":20}],"next_page":{"x":200,"y":100,"direction":"` + way + `"},"capture":"window"}`
			}
			res := e.act(request)
			if res.IsError || get(t, res, "scroll.ended") != "page" || math.Abs(get(t, res, "scroll.moved_px").(float64)-float64(150*direction)) > 2 || images(res) == 0 {
				t.Fatalf("direction %d prefix %v: %s", direction, prefix, text(res))
			}
			if prefix && get(t, res, "before_scroll.wait.ended") != "quiet" {
				t.Fatal(text(res))
			}
			for _, input := range e.inputs() {
				if strings.Contains(strings.Join(input, " "), "scroll") {
					t.Fatalf("page sent as an app-scaled smooth scroll: %v", input)
				}
			}
		}
	}
}

func TestPageScrollStopsWhenOnlyAControlChanges(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = func(x, y float64) uint8 { return 0 } })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, block(hypr.Rect{X: 100, Y: 50, Width: 20, Height: 10}))
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[{"action":"scroll","x":200,"y":100,"unit":"page","dy":1}]}`)
	if res.IsError || len(e.inputs()) != 1 || strings.Contains(text(res), "at its end") {
		t.Fatal(text(res), e.inputs())
	}
}

func TestPageSmallNotchesStayWithinSenderLimit(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 64, 400, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(301), page(401), page(501), page(601), page(623))
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":60,"y":300},"deadline_ms":30000}`)
	if res.IsError || get(t, res, "scroll.ended") != "page" {
		t.Fatal(text(res))
	}
	for _, args := range e.inputs() {
		for i, arg := range args {
			if arg == "wheel" {
				n, err := strconv.Atoi(args[i+2])
				if err != nil || n < 1 || n > maxNotches {
					t.Fatalf("wheel exceeds sender limit: %v", args)
				}
			}
		}
	}
}

func TestInvalidPageRequestsSendNothing(t *testing.T) {
	for _, fields := range []string{
		`"next_page":true`, `"next_page":[]`, `"next_page":{}`, `"next_page":{"x":null,"y":50}`,
		`"next_page":{"x":50,"y":50,"direction":"left"}`, `"next_page":{"x":50,"y":50,"dy":1}`,
		`"next_page":{"x":5000,"y":50}`, `"next_page":{"x":50,"y":50},"capture":"none"`,
		`"next_page":{"x":50,"y":50},"capture":{"shot":"s1","x":0,"y":0,"width":50,"height":50}`,
		`"actions":[["scroll",50,50,1],["scroll",50,50,1,"page"]]`,
		`"actions":[["scroll",50,50,1,"page"],["key","enter"]]`,
	} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"window":"0xa1","shot":"s1",` + fields + `}`)
		if errorCode(t, res) == "" || get(t, res, "actions.delivery") != "none" || len(e.inputs()) != 0 {
			t.Fatal(fields, text(res), e.inputs())
		}
	}
}

// An agent that clicks in a zoom tends to give next_page the point it read from a full shot: Terra did in most
// benchmark runs of a long form, after it picked an entry of a menu that a zoom showed. Such a point is refused, as any
// point outside the act's shot is, with next_page named and with the way to say whose pixels it is in.
func TestPagePointOutsideAZoomSendsNothing(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	zoom := shotID(t, e.screenshot(`{"window":"0xa1","region":{"shot":"s1","x":40,"y":20,"width":100,"height":50}}`))
	res := e.act(fmt.Sprintf(`{"shot":%q,"actions":[[10,20]],"next_page":{"x":400,"y":300}}`, zoom))
	if errorCode(t, res) != "out_of_bounds" || get(t, res, "actions.delivery") != "none" || len(e.inputs()) != 0 {
		t.Fatal(text(res), e.inputs())
	}
	if got, want := get(t, res, "error.message"), "next_page: 400,300 lies outside shot "+zoom+" (100×50)"; got != want {
		t.Errorf("message %q, want %q", got, want)
	}
	sh := e.server.shots.get(zoom)
	if got, want := get(t, res, "hint"), pageBoundsHint(action{NextPage: true}, sh)+" "+hintNothingSent; got != want {
		t.Errorf("hint %q, want %q", got, want)
	}
	// The explicit page scroll is an action, and is named as one.
	res = e.act(fmt.Sprintf(`{"shot":%q,"actions":[[10,20],["scroll",400,300,1,"page"]]}`, zoom))
	if got, want := get(t, res, "error.message"), "actions[1] (scroll): 400,300 lies outside shot "+zoom+" (100×50)"; got != want || len(e.inputs()) != 0 {
		t.Errorf("message %q, want %q, inputs %v", got, want, e.inputs())
	}
}

// next_page.shot names the shot that its point was read from, so that a click in a zoom and a page scroll over the
// background that only the full shot shows go in one call. Without it, a point inside the zoom is the zoom's.
func TestPagePointInItsOwnShot(t *testing.T) {
	for _, c := range []struct {
		name, shot, actions, page string
		want                      []string
	}{
		{"a full shot's point after a click in a zoom", "zoom", `[[10,20]]`, `{"shot":"s1","x":400,"y":300}`, []string{"move 25 20 click left 1 -", "move 200 150 wheel 0 1"}},
		{"a zoom's point after a click in the full shot", "s1", `[[10,20]]`, `{"shot":"zoom","x":60,"y":40}`, []string{"move 5 10 click left 1 -", "move 50 30 wheel 0 1"}},
		{"the act's own shot, named again", "zoom", `[]`, `{"shot":"zoom","x":60,"y":40}`, []string{"move 50 30 wheel 0 1"}},
		{"no shot of its own", "zoom", `[]`, `{"x":60,"y":40}`, []string{"move 50 30 wheel 0 1"}},
		{"the only shot of the call", "", `[["key","a"]]`, `{"shot":"zoom","x":60,"y":40}`, []string{"keys a 1", "move 50 30 wheel 0 1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
			e.screenshot(`{"window":"0xa1"}`)
			zoom := shotID(t, e.screenshot(`{"window":"0xa1","region":{"shot":"s1","x":40,"y":20,"width":100,"height":50}}`))
			paintOnWaits(e, nil, page(300), page(315), page(390), page(450))
			name := func(s string) string { return strings.ReplaceAll(s, `"zoom"`, `"`+zoom+`"`) }
			shot := `"window":"0xa1"`
			if c.shot != "" {
				shot = name(`"shot":"` + c.shot + `"`)
			}
			res := e.act(`{` + shot + `,"actions":` + c.actions + `,"next_page":` + name(c.page) + `}`)
			if res.IsError || errorCode(t, res) != "" || get(t, res, "scroll.ended") != "page" || get(t, res, "scroll.moved_px") != 150.0 {
				t.Fatal(text(res))
			}
			inputs := e.inputs()
			if len(inputs) < len(c.want) {
				t.Fatal(inputs)
			}
			for i, want := range c.want {
				if got := strings.Join(inputs[i], " "); got != want {
					t.Errorf("input %d: %q, want %q", i, got, want)
				}
			}
		})
	}
}

func TestPageShotIsChecked(t *testing.T) {
	for _, c := range []struct{ name, request, code, message string }{
		{"a shot that is not there", `{"shot":"s2","actions":[[10,20]],"next_page":{"shot":"s9","x":400,"y":300}}`,
			"stale_shot", "next_page.shot: there is no shot s9; this server keeps the last 64 shots of each window"},
		{"a shot of another window", `{"shot":"s2","actions":[[10,20]],"next_page":{"shot":"s3","x":400,"y":300}}`,
			"stale_shot", "next_page.shot: shot s3 is of window 0xb2, not 0xa1"},
		{"a point outside it", `{"shot":"s2","actions":[[10,20]],"next_page":{"shot":"s1","x":640,"y":300}}`,
			"out_of_bounds", "next_page: 640,300 lies outside shot s1 (640×400)"},
		{"an action without a shot", `{"window":"0xa1","actions":[[10,20]],"next_page":{"shot":"s1","x":400,"y":300}}`,
			"invalid_arguments", "shot is missing: actions[0] (click) has coordinates, which are pixels of the shot they were read from"},
		{"a shot that is no string", `{"shot":"s2","next_page":{"shot":1,"x":400,"y":300}}`,
			"invalid_arguments", "next_page.shot must be a string, not a number"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
			e.window("0xb2", "2b", 320, 200)
			e.screenshot(`{"window":"0xa1"}`)
			e.screenshot(`{"window":"0xa1","region":{"shot":"s1","x":40,"y":20,"width":100,"height":50}}`)
			e.screenshot(`{"window":"0xb2"}`)
			res := e.act(c.request)
			if errorCode(t, res) != c.code || get(t, res, "error.message") != c.message || get(t, res, "actions.delivery") != "none" || len(e.inputs()) != 0 {
				t.Fatal(text(res), e.inputs())
			}
			if c.code == "out_of_bounds" {
				if got, want := get(t, res, "hint"), pageBoundsHint(action{NextPage: true, Shot: e.server.shots.get("s1")}, nil)+" "+hintNothingSent; got != want {
					t.Errorf("hint %q, want %q", got, want)
				}
			}
		})
	}
}

// A completed edit capture does not imply enough budget for another quiet wait.
// The fake wait returns at once, but the requested second wait cannot fit even
// then. Keep the edits delivered and show them without attempting a wheel step.
func TestPageWithoutBudgetKeepsDeliveredEdits(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, block(hypr.Rect{X: 100, Y: 50, Width: 20, Height: 10}))
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[["click",10,10]],"next_page":{"x":200,"y":100},"wait":{"quiet_ms":10000},"deadline_ms":10000}`)
	if res.IsError || get(t, res, "actions.done") != 1.0 || get(t, res, "actions.delivery") != "partial" || get(t, res, "actions.held_back") != "too little time was left for it" || len(e.inputs()) != 1 {
		t.Fatal(text(res), e.inputs())
	}
	if images(res) != 1 || get(t, res, "before_scroll") != nil || grayAt(t, res, 0, 210, 110) != 255 {
		t.Fatal(text(res))
	}
}

// A frame can come right after the first view of the scroll, which sends a hidden window the frame callback that it held
// a frame back for. Nothing has been sent yet, so the view is taken again, and the scroll goes on.
func TestPageScrollIsNotStoppedByAFrameRightAfterItsFirstView(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(315), page(390), page(450))
	e.fake.with(func() { e.fake.find("0xa1").HeldFrame = true })
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "page" || get(t, res, "scroll.moved_px") != 150.0 {
		t.Fatal(text(res))
	}
}

// Frame callbacks can start an animation in the window, which goes on through the first view and the first notch. A
// plugin from before the drawn command does not tell what the window drew then. The wait before the first view tells
// of the animation, so a scrollbar's fade does not stop the scroll, while an animation in the content does.
func TestPageTakesAnimationsFromTheWaitBeforeItsFirstView(t *testing.T) {
	for _, strip := range []bool{false, true} {
		e := newTestEnv(t)
		e.fake.with(func() { e.fake.noDrawn = true })
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
		e.screenshot(`{"window":"0xa1"}`)
		paintOnWaits(e, nil, page(315), page(390), page(450))
		box, ended := hypr.IntRect{X: 20, Y: 40, Width: 16, Height: 20}, "reference_changed"
		if strip {
			box, ended = hypr.IntRect{X: 312, Y: 20, Width: 8, Height: 100}, "page"
		}
		e.fake.with(func() {
			wait := e.fake.onWait
			e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
				var reply map[string]any
				if err := json.Unmarshal([]byte(wait(w, args, cancel)), &reply); err != nil {
					panic(err)
				}
				reply["animated"] = []hypr.IntRect{box}
				return jsonReply(reply)
			}
			e.fake.onState = func(w *fakeWindow) { w.Commits++ }
		})
		res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
		if res.IsError || get(t, res, "scroll.ended") != ended {
			t.Fatalf("strip %v: %s", strip, text(res))
		}
	}
}

// With a plugin from before the drawn command, a known fading scrollbar may keep committing between the reference and
// input. Its evidence must survive both an edit capture and the previous act's shot. An animation in the content
// still makes that same counter drift refuse more input.
func TestPageKeepsScrollbarEvidence(t *testing.T) {
	for _, prefix := range []bool{false, true} {
		for _, strip := range []bool{false, true} {
			t.Run(strconv.FormatBool(prefix)+"/"+strconv.FormatBool(strip), func(t *testing.T) {
				e := newTestEnv(t)
				e.fake.with(func() { e.fake.noDrawn = true })
				e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
				e.screenshot(`{"window":"0xa1"}`)
				paintOnWaits(e, nil, page(300), page(315), page(390), page(450))
				box := hypr.IntRect{X: 20, Y: 40, Width: 16, Height: 20}
				if strip {
					box = hypr.IntRect{X: 312, Y: 20, Width: 8, Height: 100}
				}
				e.fake.with(func() {
					wait := e.fake.onWait
					e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
						var reply map[string]any
						if err := json.Unmarshal([]byte(wait(w, args, cancel)), &reply); err != nil {
							panic(err)
						}
						reply["animated"] = []hypr.IntRect{box}
						return jsonReply(reply)
					}
					// Capture and send read the counter separately. Represent commits
					// that change only the known animation between those reads.
					e.fake.onState = func(w *fakeWindow) { w.Commits++ }
				})
				shot, actions := "s1", `[[20,20]]`
				if !prefix {
					shot = shotID(t, e.act(`{"window":"0xa1","capture":"window"}`))
					actions = `[]`
				}
				res := e.act(`{"shot":"` + shot + `","actions":` + actions + `,"next_page":{"x":200,"y":100}}`)
				ended, notches := "reference_changed", 1.0
				if strip {
					ended, notches = "page", 10
				}
				if res.IsError || get(t, res, "scroll.ended") != ended || get(t, res, "scroll.notches") != notches {
					t.Fatal(text(res))
				}
				if prefix && get(t, res, "before_scroll.wait.animated.0") == nil {
					t.Fatalf("the first view's animation has no shot coordinates: %s", text(res))
				}
			})
		}
	}
}

// A window with an animation, as a caret that blinks in a text field or a spinner, draws between the view that a step
// measures from and the step's input. The scroll goes on when the plugin tells that nothing but the animation drew, and
// measures the page as without it: the animation's pixels differ from view to view, in the content and in the toolbar
// that stays, and neither makes the view look taller. It stops when the window keeps drawing something else, or when
// the animation is where the wheel goes, and sends no more than the first notch then.
//
// A single frame that the plugin does not take for an animation holds the first notch back for another view. The
// scroll goes on from it when it shows the same as the view before, apart from the animations that the wait before it
// told: the frame showed nothing new, or was the first of an animation. New content in it stops the scroll.
func TestPageScrollGoesOnThroughAnimationAndStopsForAChange(t *testing.T) {
	content, toolbar := hypr.IntRect{X: 20, Y: 40, Width: 2, Height: 12}, hypr.IntRect{X: 100, Y: 4, Width: 10, Height: 10}
	const (
		// The animation draws before the input of each step.
		animation = iota
		// And the window draws something else before the input of each step.
		animationAndChanges
		// The animation draws only after the input of each step, where the wait tells of it.
		animationAfterInput
		// A frame that is no animation comes right after each of the views that the scroll takes first, so that one comes
		// between the last of them and the input, and the box shows the same.
		oneFrame
		// That frame changes the box, and the wait after it tells the box as an animation.
		firstFrameOfAnimation
		// That frame changes the box, and no wait tells of an animation.
		newContent
	)
	for _, c := range []struct {
		name  string
		box   hypr.IntRect
		draws int
		ended string
	}{
		{"a caret in the content", content, animation, "page"},
		{"a spinner in the toolbar", toolbar, animation, "page"},
		{"a spinner in the toolbar that draws after the input", toolbar, animationAfterInput, "page"},
		{"a caret in the content and changes", content, animationAndChanges, "reference_changed"},
		{"a spinner in the toolbar and changes", toolbar, animationAndChanges, "reference_changed"},
		{"an animation under the pointer", hypr.IntRect{X: 90, Y: 40, Width: 20, Height: 20}, animation, "reference_changed"},
		{"a frame that shows nothing new", content, oneFrame, "page"},
		{"the first frame of an animation", content, firstFrameOfAnimation, "page"},
		{"a frame with new content", content, newContent, "reference_changed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			w := e.window("0xa1", "1a", 320, 200)
			// The box shows another gray level in every view.
			changing := func(paint func(x, y float64) uint8) func(x, y float64) uint8 {
				if c.draws == oneFrame {
					return paint
				}
				return func(x, y float64) uint8 {
					if x >= float64(c.box.X) && x < float64(c.box.X+c.box.Width) && y >= float64(c.box.Y) && y < float64(c.box.Y+c.box.Height) {
						return uint8(20 + w.Frames*37%200)
					}
					return paint(x, y)
				}
			}
			e.fake.with(func() { w.Paint = changing(page(300)) })
			e.screenshot(`{"window":"0xa1"}`)
			paintOnWaits(e, nil, changing(page(315)), changing(page(390)), changing(page(450)))
			e.fake.with(func() {
				switch c.draws {
				case animation, animationAndChanges:
					e.fake.onState = func(w *fakeWindow) {
						w.animate(c.box)
						if c.draws == animationAndChanges {
							w.Commits++
						}
					}
				case oneFrame, firstFrameOfAnimation, newContent:
					// The scroll takes its first view up to three times while the window draws after it.
					views := w.Frames
					e.fake.onScreenshot = func(w *fakeWindow) string {
						w.HeldFrame = w.Frames < views+1+firstViewRetakes
						return ""
					}
				}
				if c.draws != animationAfterInput && c.draws != firstFrameOfAnimation {
					return
				}
				wait := e.fake.onWait
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					var reply map[string]any
					if err := json.Unmarshal([]byte(wait(w, args, cancel)), &reply); err != nil {
						panic(err)
					}
					reply["animated"] = []hypr.IntRect{c.box}
					return jsonReply(reply)
				}
			})
			// The shot has two pixels a logical pixel, so the wheel goes to 100,50.
			res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
			if res.IsError || get(t, res, "scroll.ended") != c.ended {
				t.Fatal(text(res))
			}
			if c.ended != "page" {
				if get(t, res, "scroll.notches") != 1.0 || get(t, res, "scroll.moved_px") != nil {
					t.Fatal(text(res))
				}
				return
			}
			if get(t, res, "scroll.moved_px") != 150.0 || get(t, res, "scroll.viewport_px") != 180.0 {
				t.Fatal(text(res))
			}
		})
	}
}

// A page scroll aligns two views after each of its steps. The views are the benchmark's: 1920×1080 pixels, of a page
// that moved by about a notch, 96 pixels.
func BenchmarkAlignViews(b *testing.B) {
	before, after := grayOf(page(300), 1920, 1080), grayOf(page(396), 1920, 1080)
	b.ResetTimer()
	for range b.N {
		if v := alignViews(before, after, nil, func() bool { return false }); v.shift != 96 || !v.sure {
			b.Fatalf("shift %d sure %v rows %d-%d", v.shift, v.sure, v.top, v.bottom)
		}
	}
}

// An alignment whose deadline has passed gives up unsure, also on views small enough that the shifts of a pass,
// spread over the processors, are few for each.
func TestAlignViewsGivesUpOnceStopSays(t *testing.T) {
	a, b := grayOf(page(300), 320, 200), grayOf(page(348), 320, 200)
	if v := alignViews(a, b, nil, func() bool { return false }); !v.sure || v.shift != 48 {
		t.Fatalf("without a deadline: %+v", v)
	}
	if v := alignViews(a, b, nil, func() bool { return true }); v.sure {
		t.Fatalf("past the deadline: %+v", v)
	}
	// So few shifts are left in this one that no pass over them would ask.
	line := func(offset int) grayImage {
		return grayOf(func(_, y float64) uint8 { l := int(y) + offset; return uint8(l * l * 37) }, 40, 25)
	}
	if v := alignViews(line(0), line(2), nil, func() bool { return false }); !v.sure || v.shift != 2 {
		t.Fatalf("a small view without a deadline: %+v", v)
	}
	if v := alignViews(line(0), line(2), nil, func() bool { return true }); v.sure {
		t.Fatalf("a small view past the deadline: %+v", v)
	}
}

// The steps of a page scroll that another step follows wait for a short quiet, and its last step, whose view the call
// returns, for the call's. A call that asks for less quiet than the short one gets its own for every step.
func TestPageScrollGivesItsInnerStepsAShortQuiet(t *testing.T) {
	for _, c := range []struct {
		wait   string
		quiets []string
	}{
		{``, []string{"50", "50", "200"}},
		{`,"wait":{"quiet_ms":1000}`, []string{"50", "50", "1000"}},
		{`,"wait":{"quiet_ms":30}`, []string{"30", "30", "30"}},
	} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
		e.screenshot(`{"window":"0xa1"}`)
		paintOnWaits(e, nil, page(315), page(390), page(450))
		var mu sync.Mutex
		var quiets []string
		e.fake.with(func() {
			wait := e.fake.onWait
			e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
				if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
					mu.Lock()
					quiets = append(quiets, args["quiet"])
					mu.Unlock()
				}
				return wait(w, args, cancel)
			}
		})
		res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}` + c.wait + `}`)
		if res.IsError || get(t, res, "scroll.ended") != "page" || get(t, res, "scroll.moved_px") != 150.0 {
			t.Fatal(text(res))
		}
		if strings.Join(quiets, " ") != strings.Join(c.quiets, " ") {
			t.Errorf("%q: the steps waited for %v of quiet, want %v", c.wait, quiets, c.quiets)
		}
	}
}

// drawsAfterItsView makes the window draw once more after the view that follows the wait numbered after, counted from
// 0 among the waits that paintOnWaits answers: at the first state request after that view's own, which is the one
// before the next input, the window commits a frame that is no animation and shows paint. With every, it does so after
// every later view too, each time with another gray level in a box of the page.
func drawsAfterItsView(e *testEnv, after int, paint func(x, y float64) uint8, every bool) {
	var mu sync.Mutex
	waits, frames, states, armed := 0, 0, 0, false
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			reply := wait(w, args, cancel)
			if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
				mu.Lock()
				if waits == after {
					e.fake.with(func() { frames = w.Frames })
					armed, states = true, 0
				}
				waits++
				mu.Unlock()
			}
			return reply
		}
		e.fake.onState = func(w *fakeWindow) {
			mu.Lock()
			defer mu.Unlock()
			if !armed || w.Frames <= frames {
				return
			}
			// The view's own state request comes first.
			if states++; states < 2 {
				return
			}
			level := uint8(40 + w.Frames*53%160)
			w.Paint = paint
			if every {
				w.Paint = func(x, y float64) uint8 {
					if x >= 250 && x < 280 && y >= 60 && y < 90 {
						return level
					}
					return paint(x, y)
				}
			}
			w.Commits++
			armed, frames, states = every, w.Frames, 0
		}
	})
}

// A window that was still moving when the view of an inner step was taken, after its short quiet, has drawn again by
// the next step's input. The scroll takes the view again and measures the step again, where it stopped before: the
// page comes out as it does of a window that had come to rest. A window that draws something else after every look
// stops the scroll, as it did.
func TestPageScrollMeasuresAStepAgainWhenItsViewWasEarly(t *testing.T) {
	for _, c := range []struct {
		name  string
		every bool
		ended string
	}{
		{"still moving", false, "page"},
		{"never at rest", true, "reference_changed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
			e.screenshot(`{"window":"0xa1"}`)
			// The second step's view shows the page 5 logical pixels short of where it comes to rest, which is within what
			// the step may fall short of the first by.
			paintOnWaits(e, nil, page(315), page(385), page(450))
			drawsAfterItsView(e, 1, page(390), c.every)
			res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
			if res.IsError || get(t, res, "scroll.ended") != c.ended {
				t.Fatal(text(res))
			}
			if c.ended == "page" && (get(t, res, "scroll.moved_px") != 150.0 || get(t, res, "scroll.notches") != 10.0) {
				t.Fatal(text(res))
			}
			// The step is measured again firstViewRetakes times at most, each from one more view.
			var frames int
			e.fake.with(func() { frames = e.fake.find("0xa1").Frames })
			if frames > 12 {
				t.Fatalf("%d views of the window: %s", frames, text(res))
			}
		})
	}
}

// A scroll that ends with a step that was not planned as its last, as at the end of a page, gives that step's view the
// call's quiet time before it returns, and measures the step again when the window drew meanwhile: a window that was
// still moving goes on to a whole page, and one at the end of its page ends there, with the call's quiet in its wait.
func TestPageScrollRestsBeforeItEndsEarly(t *testing.T) {
	for _, c := range []struct {
		name   string
		paints []func(x, y float64) uint8
		ended  string
		moved  float64
	}{
		{"still moving", []func(x, y float64) uint8{page(315), page(360), page(390), page(450)}, "page", 150},
		{"the end of the page", []func(x, y float64) uint8{page(315), page(360), page(360)}, "movement_shortened", 60},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
			e.screenshot(`{"window":"0xa1"}`)
			paintOnWaits(e, nil, c.paints...)
			res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
			if res.IsError || get(t, res, "scroll.ended") != c.ended || get(t, res, "scroll.moved_px") != c.moved || get(t, res, "wait.quiet_ms") != 200.0 {
				t.Fatal(text(res))
			}
		})
	}
}

// scrollingPage is a window that shows a page, which moves perNotch() logical pixels for every wheel notch that reaches
// it, shown by the wait after the input. change replaces what the window shows at once, from the offset, as a page that
// the user zoomed or scrolled.
type scrollingPage struct {
	e      *testEnv
	mu     sync.Mutex
	offset float64
	look   func(offset float64) func(x, y float64) uint8
	seen   int
}

func wheelScrolls(e *testEnv, perNotch func() float64) *scrollingPage {
	sp := &scrollingPage{e: e, offset: 300, look: page}
	e.fake.with(func() {
		e.fake.find("0xa1").Paint = page(sp.offset)
		e.fake.onWait = func(w *fakeWindow, args map[string]string, _ <-chan struct{}) string {
			since, _ := strconv.ParseInt(args["since"], 10, 64)
			if args["ignore"] == "animations" || args["quiet"] == strconv.Itoa(catchUpQuietMs) {
				return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": w.Commits, "socketId": w.socketID(),
					"redrawObserved": w.Commits > since, "commitsSince": w.Commits - since, "quietMs": catchUpQuietMs, "elapsedMs": catchUpQuietMs, "resizing": false})
			}
			sp.mu.Lock()
			steps := wheelSteps(e.inputs())
			for _, n := range steps[sp.seen:] {
				sp.offset += float64(n) * perNotch()
			}
			sp.seen = len(steps)
			paint := sp.look(sp.offset)
			sp.mu.Unlock()
			e.fake.with(func() {
				w.Paint = paint
				w.Commits += 3
			})
			return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": since + 3, "socketId": w.socketID(), "redrawObserved": true,
				"commitsSince": 3, "quietMs": 200, "elapsedMs": 412, "resizing": false, "animated": []hypr.IntRect{}})
		}
	})
	return sp
}

func (sp *scrollingPage) change(by float64, look func(offset float64) func(x, y float64) uint8) {
	sp.mu.Lock()
	sp.offset += by
	sp.look = look
	paint := look(sp.offset)
	sp.mu.Unlock()
	sp.e.fake.with(func() {
		w := sp.e.fake.find("0xa1")
		w.Paint = paint
		w.Commits++
	})
}

// zoomed is the page with everything twice as large, as a browser that zoomed in shows it: a notch moves it twice as
// far as before.
func zoomed(offset float64) func(x, y float64) uint8 {
	return zoomedLook(page)(offset)
}

// zoomedLook is a page shown with everything twice as large below its toolbar.
func zoomedLook(look func(offset float64) func(x, y float64) uint8) func(offset float64) func(x, y float64) uint8 {
	return func(offset float64) func(x, y float64) uint8 {
		p := look(offset)
		return func(x, y float64) uint8 {
			if y < 20 {
				return p(x, y)
			}
			return p(x/2, 20+(y-20)/2)
		}
	}
}

// sparse is the page with one line of text in six and blank between, as the end of a form.
func sparse(offset float64) func(x, y float64) uint8 {
	p := page(offset)
	return func(x, y float64) uint8 {
		if line := uint32(int(y+offset) / 6); y >= 20 && (line*2654435761)>>13%6 != 0 {
			return 240
		}
		return p(x, y)
	}
}

// ticked is the page with a box ticked in its view, as an agent ticks one between two page scrolls.
func ticked(offset float64) func(x, y float64) uint8 {
	p := page(offset)
	return func(x, y float64) uint8 {
		if x >= 40 && x < 52 && y >= 100 && y < 112 {
			return 0
		}
		return p(x, y)
	}
}

// wheelSteps are the notches of every wheel input, signed, in the order sent.
func wheelSteps(inputs [][]string) []int {
	var steps []int
	for _, args := range inputs {
		for i, arg := range args {
			if arg == "wheel" && i+2 < len(args) {
				n, _ := strconv.Atoi(args[i+2])
				steps = append(steps, n)
			}
		}
	}
	return steps
}

// A page scroll at the spot of the window's last one, which went a whole page, starts from the distance of a notch
// that the last one measured, without a first notch that only measures it: half a page, then the rest. It does so only
// while the window shows what the last one ended with, apart from edits such as a ticked box: content that was zoomed
// or moved since gets the first notch, as a page scroll elsewhere in the window does. What the steps move is measured
// all the same: a first step that falls short, as at the end of the page, stops the scroll as a step after the first
// notch does, and one that goes much farther stops it too. Either way the scroll forgets what it knew, and the next
// starts with a notch again.
func TestPageScrollStartsFromTheNotchOfTheLastOne(t *testing.T) {
	for _, c := range []struct {
		name string
		// The page, when not page, whose scrolls are not checked step by step.
		start  func(offset float64) func(x, y float64) uint8
		x      string
		change func(sp *scrollingPage)
		then   float64
		steps  []int
		ended  string
		moved  float64
	}{
		{"the same spot", nil, "200", nil, 15, []int{5, 5}, "page", 150},
		{"near the spot", nil, "210", nil, 15, []int{5, 5}, "page", 150},
		{"a box ticked since", nil, "200", func(sp *scrollingPage) { sp.change(0, ticked) }, 15, []int{5, 5}, "page", 150},
		{"another spot", nil, "60", nil, 15, []int{1, 5, 4}, "page", 150},
		{"zoomed since", nil, "200", func(sp *scrollingPage) { sp.change(0, zoomed) }, 15, []int{1, 2, 2}, "page", 150},
		{"scrolled since", nil, "200", func(sp *scrollingPage) { sp.change(40, page) }, 15, []int{1, 5, 4}, "page", 150},
		{"a sparse page zoomed since", sparse, "200", func(sp *scrollingPage) { sp.change(0, zoomedLook(sparse)) }, 15, nil, "", 0},
		{"a notch that goes less far now", nil, "200", nil, 10, []int{5}, "", 0},
		{"a notch that goes much farther now", nil, "200", nil, 25, []int{5}, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200)
			var mu sync.Mutex
			perNotch := 15.0
			sp := wheelScrolls(e, func() float64 {
				mu.Lock()
				defer mu.Unlock()
				return perNotch
			})
			if c.start != nil {
				sp.change(0, c.start)
			}
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
			if res.IsError || get(t, res, "scroll.ended") != "page" || c.start == nil && get(t, res, "scroll.moved_px") != 150.0 {
				t.Fatal(text(res))
			}
			if steps := wheelSteps(e.inputs()); c.start == nil && !slices.Equal(steps, []int{1, 5, 4}) {
				t.Fatalf("the first page scroll went in steps of %v notches", steps)
			}
			mu.Lock()
			perNotch = c.then
			mu.Unlock()
			shot := get(t, res, "shot.id").(string)
			if c.change != nil {
				c.change(sp)
				shot = get(t, e.screenshot(`{"window":"0xa1"}`), "shot.id").(string)
			}
			sent := len(wheelSteps(e.inputs()))
			res = e.act(`{"window":"0xa1","shot":"` + shot + `","next_page":{"x":` + c.x + `,"y":100}}`)
			steps := wheelSteps(e.inputs())[sent:]
			if c.steps == nil {
				// Only that it starts with a notch: how the scroll goes on depends on the page.
				if res.IsError || len(steps) == 0 || steps[0] != 1 {
					t.Fatalf("steps %v: %s", steps, text(res))
				}
				return
			}
			if c.ended == "" {
				if res.IsError || get(t, res, "scroll.ended") == "page" || !slices.Equal(steps, c.steps) {
					t.Fatalf("steps %v: %s", steps, text(res))
				}
				// The scroll after it starts with a notch again.
				sent = len(wheelSteps(e.inputs()))
				res = e.act(`{"window":"0xa1","shot":"` + get(t, res, "shot.id").(string) + `","next_page":{"x":200,"y":100}}`)
				if steps := wheelSteps(e.inputs())[sent:]; res.IsError || len(steps) == 0 || steps[0] != 1 {
					t.Fatalf("steps %v after the stop: %s", steps, text(res))
				}
				return
			}
			if res.IsError || get(t, res, "scroll.ended") != c.ended || get(t, res, "scroll.moved_px") != c.moved || !slices.Equal(steps, c.steps) {
				t.Fatalf("steps %v: %s", steps, text(res))
			}
		})
	}
}

// When the window shows something else by the time the first step of a scroll that starts from the remembered
// distance goes out, as content that came while the step waited for another window's input, that step goes out as one
// notch, and the scroll stops after it: a notch may move what shows now much farther than the one measured, and half a
// page of them could pass the whole view.
func TestPageScrollSendsOneNotchWhenTheViewChangesBeforeItsInput(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	sp := wheelScrolls(e, func() float64 { return 15 })
	e.screenshot(`{"window":"0xa1"}`)
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "page" {
		t.Fatal(text(res))
	}
	// The window draws the page zoomed at the state request after the first view's own, which is the one before the
	// input, and at every one after it: the views taken again show it too.
	var mu sync.Mutex
	frames, states, armed := 0, 0, true
	e.fake.with(func() {
		frames = e.fake.find("0xa1").Frames
		e.fake.onState = func(w *fakeWindow) {
			mu.Lock()
			defer mu.Unlock()
			if !armed || w.Frames <= frames {
				return
			}
			if states++; states < 2 {
				return
			}
			sp.mu.Lock()
			sp.look = zoomed
			w.Paint = zoomed(sp.offset)
			sp.mu.Unlock()
			w.Commits++
			armed = false
		}
	})
	sent := len(wheelSteps(e.inputs()))
	res = e.act(`{"window":"0xa1","shot":"` + get(t, res, "shot.id").(string) + `","next_page":{"x":200,"y":100}}`)
	if steps := wheelSteps(e.inputs())[sent:]; res.IsError || get(t, res, "scroll.ended") != "reference_changed" || !slices.Equal(steps, []int{1}) {
		t.Fatalf("steps %v: %s", steps, text(res))
	}
}

// A page scroll whose notches move little ends at step_limit after its last round, and that round's view, which the
// call returns, gets the call's quiet time as a last step does.
func TestPageScrollGivesItsLastRoundTheCallsQuiet(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 640, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(301), page(401), page(501), page(601), page(701), page(801))
	var mu sync.Mutex
	var quiets []string
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
				mu.Lock()
				quiets = append(quiets, args["quiet"])
				mu.Unlock()
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":300},"deadline_ms":30000}`)
	if res.IsError || get(t, res, "scroll.ended") != "step_limit" || get(t, res, "scroll.moved_px") != 501.0 {
		t.Fatal(text(res))
	}
	if strings.Join(quiets, " ") != "50 50 50 50 50 200" {
		t.Errorf("the steps waited for %v of quiet", quiets)
	}
}

// A step measured again from the view that the window came to rest in can end the scroll, as when the page bounced
// back at its end. Before the call returns, that view gets the call's quiet time, and when the window drew meanwhile,
// the step is measured once more from where it rests: here the page came back, and the scroll goes on to a whole page.
func TestPageScrollMeasuresAgainWhenTheWindowDrewAfterItsEnd(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	// The second step's view shows the page 75 pixels on, then the window draws it 40 pixels on before the next input,
	// short of the notches' distance, and back at 75 while the scroll waits out the call's quiet time.
	paintOnWaits(e, nil, page(315), page(390), page(390), page(450))
	drawsAfterItsView(e, 1, page(340), false)
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "page" || get(t, res, "scroll.moved_px") != 150.0 {
		t.Fatal(text(res))
	}
}

// A scroll that ends after a step with the short quiet alone, without measuring that step, as when the window drew new
// content before the step's input, gives the view that the call returns the call's quiet time first.
func TestPageScrollRestsBeforeItEndsUnmeasured(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(315), page(390), page(390), page(450))
	// After the first notch's view, the window draws something new before every input.
	drawsAfterItsView(e, 0, page(320), true)
	var mu sync.Mutex
	var quiets []string
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
				mu.Lock()
				quiets = append(quiets, args["quiet"])
				mu.Unlock()
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "reference_changed" {
		t.Fatal(text(res))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(quiets) == 0 || quiets[len(quiets)-1] != "200" {
		t.Errorf("the steps waited for %v of quiet: the last view had no rest of the call's quiet time", quiets)
	}
}

// A step that ended the scroll after the short quiet is measured again from the view that the call's quiet time left,
// and when that measurement fails, the scroll claims no distance, not the one measured from the earlier view.
func TestPageScrollClaimsNoDistanceWhenItsLastMeasurementFails(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	// The second step's view falls short of the notches' distance, and while the scroll rests the window draws
	// something that cannot be aligned with the view before.
	paintOnWaits(e, nil, page(315), page(330), func(x, y float64) uint8 { return 128 })
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") == "page" || get(t, res, "scroll.ended") == "movement_shortened" || get(t, res, "scroll.moved_px") != nil {
		t.Fatal(text(res))
	}
}

// A step that ends the scroll after the short quiet gets the call's quiet time, and when the window goes on drawing
// until the deadline instead, the scroll ends at the wait's timeout without a distance: the view that the call returns
// is not the one that the step was measured to.
func TestPageScrollClaimsNoDistanceWhenItsRestTimesOut(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	// The second step's view falls short of the notches' distance, and the rest after it times out.
	paintOnWaits(e, nil, page(315), page(330))
	var mu sync.Mutex
	waits := 0
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
				mu.Lock()
				waits++
				third := waits == 3
				mu.Unlock()
				if third {
					since, _ := strconv.ParseInt(args["since"], 10, 64)
					return jsonReply(map[string]any{"ok": true, "ended": "timeout", "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": true,
						"commitsSince": w.Commits - since, "quietMs": 0, "elapsedMs": 5000, "resizing": false})
				}
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "timeout" || get(t, res, "scroll.moved_px") != nil {
		t.Fatal(text(res))
	}
}

// A scroll that runs short of time for its next step ends at deadline with the view of the step before. When that view
// had the short quiet alone, it gets the call's quiet time first, as the view that the call returns, and when the
// window drew meanwhile, the scroll claims no distance: there is no time to measure the step again. Here the first
// notch moves the page 1 pixel, so the next step would be 100 notches, which take 2 s to send: with the quiet time
// and the capture after them, more than the 5 s that the deadline leaves.
func TestPageScrollRestsBeforeItEndsAtTheDeadline(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 640, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(301), page(302))
	var mu sync.Mutex
	var quiets []string
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
				mu.Lock()
				quiets = append(quiets, args["quiet"])
				mu.Unlock()
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":300},"wait":{"quiet_ms":2000},"deadline_ms":6000}`)
	if res.IsError || get(t, res, "scroll.ended") != "deadline" || get(t, res, "scroll.moved_px") != nil || get(t, res, "scroll.notches") != 1.0 {
		t.Fatal(text(res))
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(quiets, " ") != "50 2000" {
		t.Errorf("the steps waited for %v of quiet", quiets)
	}
}

// A step whose wait saw no redraw, and that ends the scroll, gets the call's quiet time, and when the window draws
// then, the wait reports the redraw: the call returns the view after it.
func TestPageScrollReportsARedrawThatCameInItsRest(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	// The first notch moves the page, the second step's wait ends without a redraw, and in the rest after it the
	// window draws the page 15 pixels on, short of the notches' distance.
	paintOnWaits(e, nil, page(315), page(330))
	var mu sync.Mutex
	waits := 0
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if args["quiet"] != strconv.Itoa(catchUpQuietMs) && args["ignore"] == "" {
				mu.Lock()
				waits++
				second := waits == 2
				mu.Unlock()
				if second {
					since, _ := strconv.ParseInt(args["since"], 10, 64)
					return jsonReply(map[string]any{"ok": true, "ended": "no_redraw", "commits": since, "socketId": w.socketID(), "redrawObserved": false,
						"commitsSince": 0, "quietMs": 0, "elapsedMs": 100, "resizing": false})
				}
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "movement_shortened" || get(t, res, "wait.ended") != "quiet" || get(t, res, "wait.redraw_observed") != true {
		t.Fatal(text(res))
	}
}

// The watch for a redraw after a click, which follows a page scroll in the same call, counts from the end of the
// scroll's last wait: the rest that the scroll ended with, which saw the window draw, and not the step's wait before
// it, whose commits the rest already counted.
func TestPageScrollWatchCountsFromItsRest(t *testing.T) {
	e := newTestEnv(t)
	e.server.cfg.NewWindowGrace = 500 * time.Millisecond
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	// The click, the first notch, a second step that falls short of the notches' distance, and in the rest after it
	// the page a little farther, still short.
	paintOnWaits(e, nil, page(300), page(315), page(330), page(345))
	var mu sync.Mutex
	var since []string
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if args["ignore"] == "animations" {
				mu.Lock()
				since = append(since, args["since"])
				mu.Unlock()
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[["click",20,20]],"next_page":{"x":200,"y":100},"capture":"window"}`)
	if res.IsError || get(t, res, "scroll.ended") != "movement_shortened" {
		t.Fatal(text(res))
	}
	var commits int64
	e.fake.with(func() { commits = e.fake.find("0xa1").Commits })
	mu.Lock()
	defer mu.Unlock()
	if len(since) == 0 || since[len(since)-1] != strconv.FormatInt(commits, 10) {
		t.Errorf("the watch counted from %v, and the window's counter is %d", since, commits)
	}
}

// A model that has seen one shot of a window may leave it out. Its coordinates are that shot's then, and refused as
// before once another shot, or a zoom, makes it a guess.
func TestTheOnlyShotOfAWindowNeedsNoName(t *testing.T) {
	const click = `{"window":"0xa1","capture":"none","actions":[[10,20]]}`
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.window("0xb2", "2b", 320, 200)
	if res := e.act(click); errorCode(t, res) != "invalid_arguments" {
		t.Fatal(text(res))
	}
	e.screenshot(`{"window":"0xa1"}`)
	e.screenshot(`{"window":"0xb2"}`)
	if res := e.act(click); res.IsError || !strings.HasPrefix(get(t, res, "hint").(string), "The call named no shot, so its coordinates were taken as pixels of s1, ") {
		t.Fatal(text(res))
	}
	if got := e.inputs(); len(got) != 1 || strings.Join(got[0], " ") != "move 5 10 click left 1 -" {
		t.Fatalf("inputs %q", got)
	}
	e.screenshot(`{"window":"0xa1","region":{"shot":"s1","x":40,"y":20,"width":100,"height":50}}`)
	res := e.act(click)
	if errorCode(t, res) != "invalid_arguments" || !strings.Contains(text(res), "shot is missing: actions[0] (click)") || len(e.inputs()) != 1 {
		t.Fatal(text(res), e.inputs())
	}
}

// The watch for windows that the actions before a page scroll open counts from when the window had settled after them,
// so a scroll of a whole page, which takes longer in the end, leaves less of it. A scroll that ends early keeps it.
func TestAPageScrollCountsTowardsTheWatchForNewWindows(t *testing.T) {
	r := &actRequest{quietMs: defaultQuietMs, settledAt: time.Now().Add(-300 * time.Millisecond)}
	s := &Server{cfg: Config{NewWindowGrace: 500 * time.Millisecond}}
	for _, c := range []struct {
		ended       string
		settled     bool
		least, most time.Duration
	}{
		{"page", true, 100 * time.Millisecond, 200 * time.Millisecond},
		{"page", false, 500 * time.Millisecond, 500 * time.Millisecond},
		{"movement_shortened", true, 500 * time.Millisecond, 500 * time.Millisecond},
	} {
		req := *r
		if !c.settled {
			req.settledAt = time.Time{}
		}
		if got := s.graceLeft(&req, &actOut{Wait: &waitOut{Ended: "quiet"}, Scroll: &pageScrollOut{Ended: c.ended}}); got < c.least || got > c.most {
			t.Errorf("%s, settled %v: %v left, want %v to %v", c.ended, c.settled, got, c.least, c.most)
		}
	}
}

// Through a whole act: the scroll's own waits have 50 ms of quiet or the call's, and what is left of the watch after
// them expects a redraw for at most the grace less the scroll's time.
func TestAnActWithAPageScrollWatchesFromTheActionsBeforeIt(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	e.server.cfg.NewWindowGrace = 500 * time.Millisecond
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(300), page(315), page(390), page(450))
	var watched []int
	e.fake.with(func() {
		wait := e.fake.onWait
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			time.Sleep(100 * time.Millisecond)
			if expect, _ := strconv.Atoi(args["expect"]); expect < 1000 && expect != answerExpectMs {
				watched = append(watched, expect)
			}
			return wait(w, args, cancel)
		}
	})
	res := e.act(`{"shot":"s1","actions":[[20,20]],"next_page":{"x":200,"y":100}}`)
	if res.IsError || get(t, res, "scroll.ended") != "page" {
		t.Fatal(text(res))
	}
	if len(watched) > 1 || len(watched) == 1 && watched[0] > 400 {
		t.Errorf("watched for %v ms after the scroll", watched)
	}
}

// The views that a call returns wait for a busy app, which may draw the end of a scroll only with the frame that it
// builds. The waits between the actions of a batch and between the steps of a page scroll, whose views are taken again,
// do not, and a plugin that does not report the option is not asked for it.
func TestOnlyTheWaitsForAReturnedViewHoldForABusyApp(t *testing.T) {
	slow(t)
	for _, takes := range []bool{true, false} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint, w.Caps.HoldBusy = page(300), takes })
		e.screenshot(`{"window":"0xa1"}`)
		paintOnWaits(e, nil, page(300), page(300), page(315), page(390), page(450))
		held, free := map[string]int{}, map[string]int{}
		e.fake.with(func() {
			wait := e.fake.onWait
			e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
				e.fake.with(func() {
					if args["hold"] == "busy" {
						held[args["quiet"]]++
					} else {
						free[args["quiet"]]++
					}
				})
				return wait(w, args, cancel)
			}
		})
		res := e.act(`{"shot":"s1","actions":[[20,20],[30,30]],"next_page":{"x":200,"y":100}}`)
		if res.IsError || get(t, res, "scroll.ended") != "page" {
			t.Fatal(text(res))
		}
		call, step, answer := strconv.Itoa(defaultQuietMs), strconv.Itoa(pageStepQuietMs), strconv.Itoa(answerQuietMs)
		if free[step] == 0 || free[answer] == 0 || takes && (held[call] < 2 || free[call] > 0 || len(held) != 1) || !takes && len(held) > 0 {
			t.Errorf("plugin takes hold %v: waits by their quiet time, held %v, not held %v", takes, held, free)
		}
	}
}

// The time that a busy app held the wait is part of the watch for new windows, which a scroll of a whole page counts
// from the actions before it anyway.
func TestAHeldWaitCountsTowardsTheWatchForNewWindows(t *testing.T) {
	s := &Server{cfg: Config{NewWindowGrace: 500 * time.Millisecond}}
	for _, c := range []struct {
		held int
		want time.Duration
	}{{0, 500 * time.Millisecond}, {350, 150 * time.Millisecond}, {900, 0}} {
		out := &actOut{Wait: &waitOut{Ended: "quiet", held: c.held}, Scroll: &pageScrollOut{Ended: "movement_shortened"}}
		if got := s.graceLeft(&actRequest{quietMs: defaultQuietMs}, out); got != c.want {
			t.Errorf("held for %d ms: %v left, want %v", c.held, got, c.want)
		}
	}
}

// A call that returns no view does not wait for a busy app either.
func TestAnActWithoutACaptureDoesNotHoldForABusyApp(t *testing.T) {
	for capture, want := range map[string]bool{"window": true, "none": false} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Caps.HoldBusy = true })
		e.screenshot(`{"window":"0xa1"}`)
		held := 0
		e.fake.with(func() {
			e.fake.onWait = func(_ *fakeWindow, args map[string]string, _ <-chan struct{}) string {
				e.fake.with(func() {
					if args["hold"] == "busy" {
						held++
					}
				})
				return ""
			}
		})
		if res := e.act(`{"shot":"s1","capture":"` + capture + `","actions":[[20,20]]}`); res.IsError {
			t.Fatal(text(res))
		}
		if held > 0 != want {
			t.Errorf("capture %s: %d waits held for a busy app", capture, held)
		}
	}
}
