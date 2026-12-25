package server

import (
	"encoding/json"
	"slices"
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
