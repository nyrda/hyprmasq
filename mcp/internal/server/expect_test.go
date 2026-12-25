package server

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

func TestParseExpect(t *testing.T) {
	for _, c := range []struct {
		raw     string
		want    []string
		message string
	}{
		{``, nil, ""},
		{`null`, nil, ""},
		// An empty list says nothing about the input, as a model that fills in every argument sends it.
		{`[]`, nil, ""},
		{`["window","here"]`, []string{"window", "here"}, ""},
		{`"closes"`, []string{"closes"}, ""},
		{`["popup"]`, nil, `expect takes here, window, closes, nothing, not "popup"`},
		{`{"window":true}`, nil, `expect must be an array such as ["window","here"]`},
		{`[1]`, nil, `expect must be an array such as ["window","here"]`},
	} {
		x, err := parseExpect(json.RawMessage(c.raw))
		message := ""
		if err != nil {
			message = asToolError(err).Message
		}
		if !slices.Equal(x, c.want) || message != c.message {
			t.Errorf("%s: %q, %q", c.raw, x, message)
		}
	}
}

// The watch after the wait is left out only when what came is all that the call expects.
func TestExpectedRedrawEndsTheWatch(t *testing.T) {
	for _, c := range []struct {
		expect, ended string
		watches       bool
	}{
		{`[]`, "quiet", true},
		{`["here"]`, "quiet", false},
		{`["here"]`, "no_redraw", true},
		{`["nothing"]`, "quiet", false},
		{`["window","here"]`, "quiet", true},
		{`["closes","here"]`, "quiet", true},
	} {
		t.Run(c.expect+" "+c.ended, func(t *testing.T) {
			e := newTestEnv(t)
			e.server.cfg.NewWindowGrace = 300 * time.Millisecond
			e.window("0xa1", "1a", 320, 200)
			var waits []map[string]string
			e.fake.with(func() {
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					waits = append(waits, args)
					ended := c.ended
					if len(waits) > 1 {
						ended = "no_redraw"
					}
					return jsonReply(map[string]any{"ok": true, "ended": ended, "commits": 0, "redrawObserved": ended == "quiet", "commitsSince": 1, "quietMs": 200, "elapsedMs": 300})
				}
			})
			res := e.act(`{"window":"0xa1","actions":[["key","a"]],"capture":"none","expect":` + c.expect + `}`)
			if res.IsError {
				t.Fatal(text(res))
			}
			if watched := len(waits) > 1; watched != c.watches {
				t.Errorf("%d waits: %s", len(waits), text(res))
			}
			if _, waited := waits[0]["expect"]; waited == strings.Contains(c.expect, "nothing") {
				t.Errorf("first wait %v", waits[0])
			}
		})
	}
}

// A window that the call expects ends the wait for the target as soon as it has mapped, and comes with its shot. Another
// app's window does not.
func TestExpectedWindowEndsTheWait(t *testing.T) {
	for _, during := range []string{"wait", "watch", "grace"} {
		t.Run(during, func(t *testing.T) {
			e := newTestEnv(t)
			e.server.cfg.NewWindowGrace = 8 * time.Second
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Commits = 1 })
			e.screenshot(`{"window":"0xa1"}`)
			waits := 0
			opens := func() {
				time.AfterFunc(100*time.Millisecond, func() {
					e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "other", PID: 888}, Width: 100, Height: 100})
				})
				time.AfterFunc(300*time.Millisecond, func() {
					e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xd1", StableID: "d1", Class: "test.app", Title: "Open", PID: 4242}, Width: 100, Height: 100,
						Source: &hypr.Source{Window: "0xa1", Placed: true}})
				})
			}
			e.fake.with(func() {
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					if w.Address != "0xa1" {
						return ""
					}
					waits++
					last := map[string]int{"wait": 1, "watch": 2, "grace": 2}[during]
					if waits == last {
						opens()
						if during != "grace" {
							select {
							case <-cancel:
								return jsonReply(map[string]any{"ok": true, "ended": "cancelled", "commits": 1})
							case <-time.After(8 * time.Second):
							}
						}
					}
					return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": 1, "redrawObserved": true, "commitsSince": 1, "quietMs": 200, "elapsedMs": 300})
				}
			})
			start := time.Now()
			res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5]],"expect":["window"]}`)
			if took := time.Since(start); res.IsError || took > 4*time.Second {
				t.Fatalf("took %v: %s", took, text(res))
			}
			if get(t, res, "new_windows.1.window") != "0xd1" || get(t, res, "new_windows.1.shot.id") == nil || get(t, res, "expected.met.0") != "window" || get(t, res, "shot.id") == nil {
				t.Errorf("result %s", text(res))
			}
		})
	}
}

func TestExpectedOutcomeThatDidNotCome(t *testing.T) {
	for _, c := range []struct{ expect, want string }{
		{`["window"]`, "expected a new window, none came"},
		{`["closes"]`, "expected the window to close, it did not"},
		{`["closes","window"]`, "expected a new window or a close, neither came"},
		// The redraw came.
		{`["window","here"]`, ""},
		{`["here"]`, ""},
	} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		res := e.act(`{"window":"0xa1","actions":[["key","a"]],"expect":` + c.expect + `}`)
		summary := get(t, res, "summary").(string)
		if c.want != "" && !strings.Contains(summary, " · "+c.want+" · ") || c.want == "" && strings.Contains(summary, "expected") {
			t.Errorf("%s: %s", c.expect, summary)
		}
	}
}

// A target that closes as expected ends the call at once, also when it had drawn and settled before.
func TestExpectedCloseEndsTheWait(t *testing.T) {
	for _, settled := range []bool{false, true} {
		e := newTestEnv(t)
		e.server.cfg.NewWindowGrace = 8 * time.Second
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Commits = 1 })
		waits := 0
		e.fake.with(func() {
			e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
				waits++
				if !settled {
					e.fake.removeWindow("0xa1")
					return jsonReply(map[string]any{"ok": true, "ended": "window_closed", "commits": 1})
				}
				if waits == 2 {
					// The window drew again in the watch and closes after it, which only Hyprland's event tells.
					time.AfterFunc(200*time.Millisecond, func() { e.fake.removeWindow("0xa1") })
				}
				return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": 1, "redrawObserved": true, "commitsSince": 1, "quietMs": 200, "elapsedMs": 300})
			}
		})
		start := time.Now()
		res := e.act(`{"window":"0xa1","actions":[["key","enter"]],"expect":["closes"]}`)
		if took := time.Since(start); res.IsError || took > 4*time.Second || get(t, res, "window_closed") != true || get(t, res, "expected.met.0") != "closes" {
			t.Errorf("settled %v, took %v: %s", settled, took, text(res))
		}
	}
}

// The schema names the outcomes and no longer expect_change, which act goes on taking.
func TestExpectIsAdvertised(t *testing.T) {
	schema := string(actSchema(500 * time.Millisecond))
	if !strings.Contains(schema, `"expect":{`) || strings.Contains(schema, "expect_change") || !json.Valid([]byte(schema)) {
		t.Errorf("schema %s", schema)
	}
}

// A window that alone would do is waited for longer than the grace period, since a file chooser of another process maps
// later than that. A redraw that would do as well keeps the usual one.
func TestExpectedWindowGetsLonger(t *testing.T) {
	s := &Server{cfg: Config{NewWindowGrace: 500 * time.Millisecond}}
	for _, c := range []struct {
		expect expected
		batch  []action
		want   time.Duration
	}{
		{expected{"window"}, nil, 3 * time.Second},
		{expected{"window", "closes"}, nil, 3 * time.Second},
		// The window had the pause to open in.
		{expected{"window"}, []action{{Kind: "pause", Ms: 1000}}, 2 * time.Second},
		{expected{"window", "here"}, nil, 500 * time.Millisecond},
		{expected{"window", "nothing"}, nil, 500 * time.Millisecond},
		{expected{"closes"}, nil, 500 * time.Millisecond},
		{nil, nil, 500 * time.Millisecond},
	} {
		out := &actOut{Wait: &waitOut{Ended: "quiet", RedrawObserved: true}, Actions: &actionsOut{Delivery: "complete"}}
		if got := s.graceLeft(&actRequest{quietMs: defaultQuietMs, expect: c.expect, batch: c.batch}, out); got != c.want {
			t.Errorf("%v after %v: %s, want %s", c.expect, c.batch, got, c.want)
		}
	}
}

// A client that does not look at the result has its call back once the input is delivered, and hears of a window that the
// input opens with its next call.
func TestExpectNothingReturnsAtOnce(t *testing.T) {
	e := newTestEnv(t)
	e.server.cfg.NewWindowGrace = 5 * time.Second
	e.window("0xa1", "1a", 320, 200)
	start := time.Now()
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+s"]],"capture":"none","expect":["nothing"],"wait":{"quiet_ms":1}}`)
	if took := time.Since(start); res.IsError || took > 3*time.Second {
		t.Fatalf("took %v: %s", took, text(res))
	}
	e.lateWindow("0xd1", "d1", "Save As", &hypr.Source{Window: "0xa1", StableID: "1a", Placed: true})
	if res := e.screenshot(`{"window":"0xa1"}`); get(t, res, "late_windows.0.window") != "0xd1" {
		t.Errorf("late window: %s", text(res))
	}
}

// The redraw of an earlier action does not stand for the last one's: a click redraws at once, and the key after it is
// answered 300 ms later, which only the watch sees.
func TestExpectedRedrawIsTheLastActions(t *testing.T) {
	const click, key = `["click",5,5]`, `["key","enter"]`
	for _, c := range []struct {
		name, actions string
		// How the wait for the click's answer ended, and what the window drew between it and the end of the last wait.
		answer string
		drawn  int64
		// Whether act watches after the wait.
		watches bool
	}{
		{"one action", click, "", 0, false},
		{"one action and a pause", click + `,["pause",10]`, "", 0, false},
		{"a key that is not answered yet", click + "," + key, "quiet", 0, true},
		{"a key that is answered", click + "," + key, "quiet", 2, false},
		{"a click whose own answer may still come", click + "," + key, "no_redraw", 2, true},
		{"a click after a key", key + "," + click, "quiet", 2, false},
		{"a pause before it", `["pause",10],` + click, "", 0, true},
		{"a pause between them", click + `,["pause",10],` + key, "quiet", 2, true},
		{"text and a key", `["type","abc"],` + key, "", 2, true},
		{"text that ends in Enter", `["type","abc\n"]`, "", 0, true},
		{"Enter as text", `["type","\n"]`, "", 0, false},
		{"a scroll at the end", click + `,["scroll",5,5,1]`, "quiet", 2, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.server.cfg.NewWindowGrace = 400 * time.Millisecond
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Commits = 10 })
			e.screenshot(`{"window":"0xa1"}`)
			watched := false
			e.fake.with(func() {
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					ended := "quiet"
					e.fake.with(func() {
						switch {
						case args["quiet"] == strconv.Itoa(answerQuietMs):
							if ended = c.answer; ended == "quiet" {
								w.Commits += 3
							}
						case args["ignore"] == "animations":
							// The answer that came late.
							watched = true
							w.Commits += 3
						case c.answer == "":
							w.Commits += 3
						default:
							w.Commits += c.drawn
						}
					})
					return jsonReply(map[string]any{"ok": true, "ended": ended, "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": ended == "quiet", "commitsSince": 3,
						"quietMs": 200, "elapsedMs": 300})
				}
			})
			res := e.act(`{"window":"0xa1","shot":"s1","actions":[` + c.actions + `],"expect":["here"],"capture":"window"}`)
			if res.IsError || watched != c.watches || strings.Contains(text(res), "drew again") != c.watches {
				t.Errorf("watched %v: %s", watched, text(res))
			}
		})
	}
}

// A wait before the last action that ended once the app had handled the input, and not once the window was quiet, leaves
// open whose redraw comes after it, so act watches. The look between the motion and the press only adds to the wait before
// it, whose quiet still counts.
func TestARedrawAfterAnEarlyClickIsWatched(t *testing.T) {
	const click, second, key = `["click",5,5]`, `["click",50,50]`, `["key","enter"]`
	for _, c := range []struct {
		name, actions string
		// How the wait for the first click's answer ended.
		answer  string
		watches bool
	}{
		{"a click after a quiet window", click + "," + second, "quiet", false},
		{"a click after an early end", click + "," + second, "answered", true},
		{"a key after an early end", click + "," + key, "answered", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.server.cfg.NewWindowGrace = 400 * time.Millisecond
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) {
				w.Socket, w.Commits = true, 10
				w.Caps = hypr.Capabilities{Lease: true, Hold: true, PrivateDnD: true, Keyboard: "yes", Answered: true}
			})
			e.screenshot(`{"window":"0xa1"}`)
			watched := false
			e.fake.with(func() {
				e.fake.maps[4242] = func() string { return mapsOf("/usr/lib/libgtk-4.so.1") }
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					ended := "quiet"
					e.fake.with(func() {
						w.Commits += 3
						switch {
						case args["pointer"] != "":
							ended = "answered"
						case args["quiet"] == strconv.Itoa(answerQuietMs):
							ended = c.answer
						case args["ignore"] == "animations":
							watched = true
						}
					})
					return jsonReply(map[string]any{"ok": true, "ended": ended, "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": true, "commitsSince": 3,
						"quietMs": 200, "elapsedMs": 100})
				}
			})
			res := e.act(`{"window":"0xa1","shot":"s1","actions":[` + c.actions + `],"expect":["here"],"capture":"window"}`)
			if res.IsError || watched != c.watches {
				t.Errorf("watched %v: %s", watched, text(res))
			}
		})
	}
}

// An animation, such as a caret that blinks, is no answer to the last action.
func TestAnAnimationIsNotTheLastActionsRedraw(t *testing.T) {
	e := newTestEnv(t)
	w := e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits = true, 10 })
	r, sent := &actRequest{window: "0xa1", expect: expected{"here"}, batch: []action{{Kind: "click"}, {Kind: "key", Keys: []string{"a"}}}}, &actionsOut{}
	e.fake.with(func() {
		sent.lastBase = baseline{commits: 9, socket: w.socketID(), settled: true}
		w.animation = map[int64]hypr.IntRect{10: {Width: 1, Height: 10}}
	})
	settled := &waitOut{Ended: "quiet", RedrawObserved: true}
	if e.server.lastInputDrew(t.Context(), r, sent, settled) {
		t.Error("a caret counts")
	}
	e.fake.with(func() { w.animation = nil })
	if !e.server.lastInputDrew(t.Context(), r, sent, settled) {
		t.Error("a redraw does not count")
	}
}

// nothing is about the call's last input. An edit before a scroll that draws nothing holds the scroll back as always,
// and the steps of a page scroll wait for their redraw.
func TestExpectNothingKeepsTheWaitsBeforeTheLast(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.screenshot(`{"window":"0xa1"}`)
	e.fake.with(func() {
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			// As the plugin: without a change phase, a window that draws nothing is quiet.
			ended := "quiet"
			if args["expect"] != "" {
				ended = "no_redraw"
			}
			return jsonReply(map[string]any{"ok": true, "ended": ended, "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": false, "commitsSince": 0, "quietMs": 200, "elapsedMs": 200})
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5],["scroll",5,5,1]],"expect":["nothing"]}`)
	if get(t, res, "actions.done") != 1.0 || get(t, res, "actions.held_back") != "the actions before it drew nothing, so they may have missed" || len(e.inputs()) != 1 {
		t.Errorf("result %s, inputs %q", text(res), e.inputs())
	}

	e = newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Paint = page(300) })
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, page(315), page(390), page(450))
	res = e.act(`{"window":"0xa1","shot":"s1","actions":[["scroll",200,100,1,"page"]],"expect":["nothing"]}`)
	if res.IsError || get(t, res, "scroll.ended") != "page" {
		t.Fatal(text(res))
	}
	steps := 0
	for _, w := range e.fake.requestsMatching("j/hyprmasq wait") {
		if args := waitArgsOf(t, w); args["expect"] == "1000" {
			steps++
		}
	}
	if steps != 3 {
		t.Errorf("%d waits of the steps ask for a redraw: %q", steps, e.fake.requestsMatching("j/hyprmasq wait"))
	}
	if met := get(t, res, "expected.met").([]any); len(met) != 0 {
		t.Errorf("met %v", met)
	}
}

// opensOn makes the wait for the target end quiet, and runs do meanwhile.
func (e *testEnv) opensOn(do func(n int)) {
	waits := 0
	e.fake.with(func() {
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			if w.Address == "0xa1" {
				waits++
				do(waits)
			}
			ended := "quiet"
			if args["ignore"] == "animations" {
				ended = "no_redraw"
				expect, _ := strconv.Atoi(args["expect"])
				select {
				case <-cancel:
				case <-time.After(time.Duration(expect) * time.Millisecond):
				}
			}
			return jsonReply(map[string]any{"ok": true, "ended": ended, "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": ended == "quiet", "commitsSince": 1, "quietMs": 200, "elapsedMs": 300})
		}
	})
}

func (e *testEnv) openedBy(address, source, reason string, pid int) {
	e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: address, StableID: address[2:], Class: "test.app", Title: "Dialog", PID: pid}, Width: 100, Height: 100,
		Source: &hypr.Source{Window: source, Reason: reason, Placed: reason == ""}})
}

// A dialog that the call before opened late maps while this one waits for its turn. It is not the window that this one's
// input is expected to open.
func TestExpectedWindowCountsFromTheInput(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.screenshot(`{"window":"0xa1"}`)
	e.opensOn(func(n int) {
		if n == 1 {
			time.AfterFunc(300*time.Millisecond, func() { e.openedBy("0xd2", "0xa1", "", 4242) })
		}
	})
	lock, err := acquireLock(context.Background(), e.server.sendLockPath(4242, false))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() {
		e.openedBy("0xd1", "0xa1", "", 4242)
		lock.release()
	})
	start := time.Now()
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5]],"expect":["window"]}`)
	if took := time.Since(start); res.IsError || took < 500*time.Millisecond || get(t, res, "expected.met.0") != "window" || get(t, res, "new_windows.1.window") != "0xd2" {
		t.Errorf("took %v: %s", took, text(res))
	}
	// Alone, it does not meet the expectation.
	e.opensOn(func(int) {})
	lock, err = acquireLock(context.Background(), e.server.sendLockPath(4242, false))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, func() {
		e.openedBy("0xd3", "0xa1", "", 4242)
		lock.release()
	})
	res = e.act(`{"window":"0xa1","actions":[["key","a"]],"expect":["window"]}`)
	if len(get(t, res, "expected.met").([]any)) != 0 || !strings.Contains(text(res), "expected a new window, none came") {
		t.Errorf("result %s", text(res))
	}
}

// For expect, the source that the plugin found decides, also for a window of the target's own launch.
func TestExpectedWindowComesFromTheTarget(t *testing.T) {
	for _, c := range []struct {
		source, reason string
		met            bool
	}{{"0xa1", "", true}, {"0xa1", "user_input", false}, {"0xb1", "", false}} {
		t.Run(c.source+c.reason, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.PID = 777 })
			e.window("0xb1", "1b", 320, 200, func(w *fakeWindow) { w.PID = 777 })
			e.server.tokens["t0k3n"] = 777
			e.setLaunched(777, "t0k3n")
			e.opensOn(func(n int) {
				if n == 1 {
					e.openedBy("0xd1", c.source, c.reason, 777)
				}
			})
			res := e.act(`{"window":"0xa1","actions":[["key","a"]],"expect":["window"]}`)
			// The window is listed as without expect.
			if met := len(get(t, res, "expected.met").([]any)) == 1; met != c.met || get(t, res, "new_windows.0.window") != "0xd1" || get(t, res, "new_windows.0.shot.id") == nil {
				t.Errorf("met %v: %s", met, text(res))
			}
		})
	}
}

// A window that maps and closes again, as one that shows progress, ends the call all the same. The result says what
// became of it, and the window that follows is a late one of the next result.
func TestExpectedWindowThatClosesAgain(t *testing.T) {
	for _, during := range []string{"wait", "watch"} {
		t.Run(during, func(t *testing.T) {
			e := newTestEnv(t)
			e.server.cfg.NewWindowGrace = 500 * time.Millisecond
			e.window("0xa1", "1a", 320, 200)
			e.screenshot(`{"window":"0xa1"}`)
			e.fake.with(func() {
				waits := 0
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					if w.Address != "0xa1" {
						return ""
					}
					if waits++; waits == map[string]int{"wait": 1, "watch": 2}[during] {
						e.openedBy("0xd1", "0xa1", "", 4242)
						<-cancel
						return jsonReply(map[string]any{"ok": true, "ended": "cancelled", "commits": w.Commits, "socketId": w.socketID()})
					}
					return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": true, "commitsSince": 1, "quietMs": 200, "elapsedMs": 300})
				}
				// It closes once the call takes the target's shot for the result.
				e.fake.onPlugin = func(words []string) (string, bool) {
					if words[0] == "screenshot" && words[1] == "0xa1" && e.senderLogged("exit") {
						e.fake.removeWindow("0xd1")
					}
					return "", false
				}
			})
			start := time.Now()
			res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5]],"expect":["window"],"capture":"window"}`)
			if took := time.Since(start); res.IsError || took > 2*time.Second || get(t, res, "shot.id") == nil || len(get(t, res, "expected.met").([]any)) != 0 ||
				!strings.Contains(text(res), "expected a new window, one came and closed again") || strings.Contains(text(res), "came as expected") {
				t.Errorf("took %v: %s", took, text(res))
			}
			e.lateWindow("0xd2", "d2", "Sent", &hypr.Source{Window: "0xa1", StableID: "1a", Placed: true})
			if res := e.screenshot(`{"window":"0xa1"}`); get(t, res, "late_windows.0.window") != "0xd2" {
				t.Errorf("late window: %s", text(res))
			}
		})
	}
}

// Keys after a click wait at least 300 ms in most apps, also when the window has settled long before. What the click
// still draws in that time is not the keys' answer.
func TestExpectedRedrawAfterTheLeastTimeOfASync(t *testing.T) {
	for _, late := range []bool{true, false} {
		t.Run(fmt.Sprint(late), func(t *testing.T) {
			e := newTestEnv(t)
			e.server.cfg.NewWindowGrace = 400 * time.Millisecond
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Commits = 10 })
			e.screenshot(`{"window":"0xa1"}`)
			watched := false
			e.fake.with(func() {
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					var commits int64
					e.fake.with(func() {
						switch {
						case args["quiet"] == strconv.Itoa(answerQuietMs):
							if late {
								time.AfterFunc(100*time.Millisecond, func() { e.fake.with(func() { w.Commits += 2 }) })
							}
						case args["ignore"] == "animations":
							watched = true
						}
						w.Commits += 3
						commits = w.Commits
					})
					return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": commits, "socketId": w.socketID(), "redrawObserved": true, "commitsSince": 3, "quietMs": 200, "elapsedMs": 300})
				}
			})
			res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5],["key","enter"]],"expect":["here"],"capture":"none"}`)
			if res.IsError || watched != late {
				t.Errorf("watched %v: %s", watched, text(res))
			}
		})
	}
}

func TestExpectedResult(t *testing.T) {
	quiet, redrew := &waitOut{Ended: "quiet"}, &waitOut{Ended: "quiet", RedrawObserved: true}
	opened := []newWindowOut{{Window: "0xd1", StableID: "d1", opened: true}}
	for _, c := range []struct {
		name   string
		expect expected
		out    actOut
		met    []string
	}{
		{"nothing drawn", expected{"nothing"}, actOut{Wait: quiet}, []string{"nothing"}},
		{"a redraw", expected{"nothing"}, actOut{Wait: redrew}, nil},
		{"a window without a redraw", expected{"nothing"}, actOut{Wait: quiet, NewWindows: opened}, nil},
		{"a wait that failed", expected{"nothing"}, actOut{}, nil},
		{"a wait that was skipped", expected{"nothing"}, actOut{Wait: &waitOut{Ended: "timeout", skipped: true}}, nil},
		{"an edit before a scroll that drew", expected{"nothing"}, actOut{Wait: quiet, BeforeScroll: &beforeScrollOut{Wait: redrew}}, nil},
		{"an edit before a scroll that drew, as expected", expected{"here"}, actOut{Wait: &waitOut{Ended: "no_redraw"}, BeforeScroll: &beforeScrollOut{Wait: redrew}}, []string{"here"}},
		{"a page scroll whose last step drew nothing", expected{"here"}, actOut{Wait: &waitOut{Ended: "no_redraw"}, Scroll: &pageScrollOut{redrew: true}}, []string{"here"}},
		{"no redraw", expected{"here"}, actOut{Wait: &waitOut{Ended: "no_redraw"}}, nil},
	} {
		if got := c.expect.result(&c.out, nil, true).Met; !slices.Equal(got, c.met) {
			t.Errorf("%s: met %v", c.name, got)
		}
	}
	came := func() *outcomeWatch {
		o := &outcomeWatch{}
		o.ctx, o.stop = context.WithCancelCause(t.Context())
		o.stop(errOutcome)
		return o
	}
	// A window that came and closed again is not nothing either. Without a list at the end, nobody knows.
	both := expected{"window", "nothing"}
	if e := both.result(&actOut{Wait: quiet}, came(), true); len(e.Met) != 0 || e.text() != "expected a new window, one came and closed again" {
		t.Errorf("met %v, %q", e.Met, e.text())
	}
	if e := both.result(&actOut{Wait: quiet}, came(), false); e.gone || len(e.Met) != 0 {
		t.Errorf("without a list: gone %v, met %v", e.gone, e.Met)
	}
	// One that was there before the input went out is none of this call's.
	if e := both.result(&actOut{Wait: quiet, NewWindows: opened}, &outcomeWatch{before: []hypr.Window{{Address: "0xd1", StableID: "d1"}}}, true); !slices.Equal(e.Met, []string{"nothing"}) {
		t.Errorf("met %v", e.Met)
	}
}

// With a tight deadline, the wait for an expected window leaves the time for its shot, and comes with it.
func TestExpectedWindowLeavesTheTimeForItsShot(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.opensOn(func(int) {})
	start := time.Now()
	res := e.act(`{"window":"0xa1","actions":[["key","a"]],"expect":["window"],"deadline_ms":3000,"capture":"none"}`)
	if took := time.Since(start); res.IsError || took > 2300*time.Millisecond || took < 1500*time.Millisecond {
		t.Errorf("took %v: %s", took, text(res))
	}
}

// An outcome that came while the batch went out ends the call without a wait for the target.
func TestExpectedWindowDuringTheBatch(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Commits = 10 })
	e.screenshot(`{"window":"0xa1"}`)
	e.opensOn(func(n int) {
		// The wait for the answer to the first click.
		if n == 1 {
			e.openedBy("0xd1", "0xa1", "", 4242)
			time.Sleep(200 * time.Millisecond)
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5],[50,50]],"expect":["window"]}`)
	if waits := e.fake.requestsMatching("j/hyprmasq wait 0xa1"); len(waits) != 1 || get(t, res, "wait.ended") != "outcome" || get(t, res, "expected.met.0") != "window" {
		t.Errorf("%q: %s", waits, text(res))
	}
}

// Why a scroll is held back after an outcome: the window that came has closed again, or the target has closed.
func TestScrollHeldBackAfterAnOutcome(t *testing.T) {
	e := newTestEnv(t)
	w := e.window("0xa1", "1a", 320, 200)
	st := hypr.State{StableID: w.StableID}
	r := &actRequest{window: "0xa1"}
	before := []hypr.Window{w.Window}
	if got := e.server.holdsScrollBack(t.Context(), r, &waitOut{Ended: "outcome"}, st, before); got != "a window that the actions before it opened has closed again" {
		t.Errorf("window: %q", got)
	}
	e.fake.removeWindow("0xa1")
	if got := e.server.holdsScrollBack(t.Context(), r, &waitOut{Ended: "outcome"}, st, before); got != "the window closed after the actions before it" {
		t.Errorf("target: %q", got)
	}
}

// A click that loads a browser engine brings back the time that its app's keys otherwise go without. What the click
// draws in that time is not the keys' answer either.
func TestExpectedRedrawAfterTheClickLoadsAnEngine(t *testing.T) {
	e := newTestEnv(t)
	e.server.cfg.NewWindowGrace = 400 * time.Millisecond
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Commits = 10 })
	e.screenshot(`{"window":"0xa1"}`)
	maps, watched := "7f00-7f01 r-xp 00000000 00:01 1 /usr/lib/libgtk-4.so.1\n", false
	e.fake.with(func() {
		e.fake.maps[4242] = func() string { return maps }
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			var commits int64
			e.fake.with(func() {
				switch {
				case args["quiet"] == strconv.Itoa(answerQuietMs):
					maps += "7f02-7f03 r-xp 00000000 00:01 2 /usr/lib/libwebkitgtk-6.0.so.4\n"
					time.AfterFunc(100*time.Millisecond, func() { e.fake.with(func() { w.Commits += 2 }) })
				case args["ignore"] == "animations":
					watched = true
				}
				w.Commits += 3
				commits = w.Commits
			})
			return jsonReply(map[string]any{"ok": true, "ended": "quiet", "commits": commits, "socketId": w.socketID(), "redrawObserved": true, "commitsSince": 3, "quietMs": 200, "elapsedMs": 300})
		}
	})
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[[5,5],["key","enter"]],"expect":["here"],"capture":"none"}`)
	if inputs := e.inputs(); res.IsError || !watched || !strings.Contains(strings.Join(inputs[0], " "), "sync 0 ") {
		t.Errorf("watched %v, inputs %q: %s", watched, inputs, text(res))
	}
}

// A window that maps after the windows were listed for the result, as while it takes the shot of another new window, is
// the next result's. The result does not take it for one that closed again.
func TestExpectedWindowAfterTheLastList(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.PID = 777 })
	e.window("0xb1", "1b", 320, 200, func(w *fakeWindow) { w.PID = 777 })
	e.server.tokens["t0k3n"] = 777
	e.setLaunched(777, "t0k3n")
	e.opensOn(func(n int) {
		// Of the same launch, but from another window: the result shows it, and it is not the one expected.
		if n == 1 {
			e.openedBy("0xd1", "0xb1", "", 777)
		}
	})
	opened := false
	e.fake.with(func() {
		e.fake.onPlugin = func(words []string) (string, bool) {
			if words[0] == "screenshot" && words[1] == "0xd1" && !opened {
				opened = true
				e.openedBy("0xd2", "0xa1", "", 777)
				time.Sleep(300 * time.Millisecond)
			}
			return "", false
		}
	})
	res := e.act(`{"window":"0xa1","actions":[["key","a"]],"expect":["window"]}`)
	if res.IsError || !opened || !strings.Contains(text(res), "expected a new window, none came") {
		t.Errorf("opened %v: %s", opened, text(res))
	}
}
