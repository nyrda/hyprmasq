package server

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

func (e *testEnv) macro(args string) *mcp.CallToolResult {
	return mirrored(e.t, e.server.macroTool(context.Background(), &call{args: []byte(args)}))
}

// streamLines are the lines that the fake stream senders read, in order.
func (e *testEnv) streamLines() []string {
	var lines []string
	for _, run := range readInputLog(e.t, e.inputLog) {
		if line, ok := strings.CutPrefix(run.Event, "line "); ok {
			lines = append(lines, line)
		}
	}
	return lines
}

// streams counts the stream senders that started and those that have exited.
func (e *testEnv) streams() (started, exited int) {
	for _, run := range readInputLog(e.t, e.inputLog) {
		isStream := false
		for _, arg := range run.Argv {
			isStream = isStream || arg == "--stream"
		}
		if !isStream {
			continue
		}
		switch run.Event {
		case "start":
			started++
		case "exit":
			exited++
		}
	}
	return started, exited
}

func TestMacroEvents(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	for _, c := range []struct{ events, message string }{
		{`[5]`, "events[0] must be an array"},
		{`[[0]]`, "events[0] must be an array"},
		{`[[-1,"key_down","a"]]`, "events[0].t_ms must be a whole number from 0"},
		{`[[0,"tap","a"]]`, "events[0] has no kind of event"},
		{`[[0,"key_down"]]`, "events[0] needs its keys"},
		{`[[0,"key_down",5]]`, "events[0].keys must be a key name"},
		{`[[0,"mouse_down","side"]]`, "events[0].button must be left, right or middle"},
		{`[[0,"move",5]]`, "events[0] needs a number as y"},
		{`[[0,"look",0,0]]`, "a look turns by up to"},
		{`[[0,"scroll",0]]`, "a scroll of no notches"},
		{`[[0,"scroll",1.5]]`, "events[0].dy must be a whole number"},
		{`[[0,"mouse_up","left",3]]`, "events[0] has more elements"},
		{`[[0,"left_mouse_down","left"]]`, "events[0] has more elements"},
		{`[[700000,"key_up","a"]]`, "events[0].t_ms must be a whole number from 0 to 600000"},
	} {
		res := e.macro(`{"window":"0xa1","events":` + c.events + `}`)
		if code := errorCode(t, res); code != "invalid_arguments" || !strings.Contains(text(res), c.message) {
			t.Errorf("%s: %s", c.events, text(res))
		}
	}
	// A move names a point of a shot, and of that shot.
	if res := e.macro(`{"window":"0xa1","events":[[0,"move",10,10]]}`); errorCode(t, res) != "invalid_arguments" || !strings.Contains(text(res), "needs shot") {
		t.Error(text(res))
	}
	shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
	if res := e.macro(`{"shot":"` + shot + `","events":[[0,"move",700,10]]}`); errorCode(t, res) != "out_of_bounds" {
		t.Error(text(res))
	}
	// Events that take longer than the call waits need detach.
	res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"],[20000,"key_up","w"]]}`)
	if errorCode(t, res) != "invalid_arguments" || !strings.Contains(text(res), "detach true") {
		t.Error(text(res))
	}
	// A window without the hold capability holds nothing down.
	e.window("0xb2", "2b", 320, 200, func(w *fakeWindow) { w.Caps.Hold = false; w.PID = 77 })
	if res := e.macro(`{"window":"0xb2","events":[[0,"key_down","w"],[100,"key_up","w"]]}`); errorCode(t, res) != "unsupported" {
		t.Error(text(res))
	}
	if started, _ := e.streams(); started != 0 {
		t.Errorf("%d senders started for events that were refused", started)
	}
}

func TestMacroRunsToItsEnd(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
	begin := time.Now()
	res := e.macro(`{"shot":"` + shot + `","events":[[0,"move",20,30],[0,"left_mouse_down"],[150,"move",120,90,100],[300,"mouse_up"],[0,"look",40,-10,50],[300,"scroll",-2,1]]}`)
	if res.IsError || time.Since(begin) < 300*time.Millisecond {
		t.Fatalf("%v: %s", time.Since(begin), text(res))
	}
	lines := e.streamLines()
	// The points of the shot, which has two pixels for each logical one, as the sender takes them.
	want := `run 1 - at 0 move 10 15 in 320 200 at 0 down left at 150 move 60 45 100 in 320 200 at 300 up left at 0 look 40 -10 50 at 300 wheel 1 -2`
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("%q", lines)
	}
	// The macro that ran to its end and holds nothing needs no word, and its sender ends.
	if strings.Contains(text(res), "macro") || get(t, res, "shot.id") == nil {
		t.Error(text(res))
	}
	if !e.waitFor(func() bool { _, exited := e.streams(); return exited == 1 }) {
		t.Fatal("the macro's sender did not end")
	}
	if e.server.macroOn("0xa1", "1a") != nil {
		t.Error("the macro is still the window's when its call has returned")
	}
	// The next call has a sender of its own again.
	if res := e.act(`{"window":"0xa1","actions":[{"action":"key","keys":["a"]}]}`); res.IsError || strings.Contains(text(res), "macro") {
		t.Error(text(res))
	}
}

func TestMacroHoldsAcrossCalls(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.window("0xb2", "2b", 320, 200)
	e.window("0xc3", "3c", 320, 200, func(w *fakeWindow) { w.PID = 77 })
	shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
	res := e.macro(`{"shot":"` + shot + `","events":[[0,"move",20,30],[0,"mouse_down"],[0,"key_down",["shift"]]]}`)
	// The result says how long the hold lasts without a further call, the lease's 60 s, and that the wait's time
	// counts from the last event.
	if res.IsError || !strings.Contains(summaryOf(t, res), "macro holds left button, shift for 60 s after this call") || get(t, res, "macro.state") != "holding" ||
		get(t, res, "macro.hold_s") != float64(60) || !strings.Contains(summaryOf(t, res), " ms after the last event") {
		t.Fatal(text(res))
	}
	// A shot of the window names the macro, and act runs beside it through the macro's sender: its click while the
	// macro holds the button sent no press. The wait of act counts from its own input, as ever.
	if shown := e.screenshot(`{"window":"0xa1"}`); !strings.Contains(text(shown), "macro holds left button, shift for 60 s after this call") {
		t.Error(text(shown))
	}
	res = e.act(`{"shot":"` + shot + `","actions":[[30,40],["key","a"]]}`)
	if res.IsError || !strings.Contains(summaryOf(t, res), "macro holds left button, shift for 60 s after this call, 1 press of this call not sent as the macro held it") ||
		strings.Contains(summaryOf(t, res), "after the last event") {
		t.Fatal(text(res))
	}
	if started, _ := e.streams(); started != 1 || len(e.inputs()) != 1 {
		t.Fatalf("%d streams, among the senders %v", started, e.inputs())
	}
	if lines := e.streamLines(); len(lines) != 2 || !strings.HasPrefix(lines[1], "run 2 ") || !strings.Contains(lines[1], " click ") || !strings.Contains(lines[1], " keys a") {
		t.Fatalf("%q", lines)
	}
	// Input to another window of the app is refused at once, and names the macro. Another app is free.
	begin := time.Now()
	res = e.act(`{"window":"0xb2","actions":[["key","a"]]}`)
	if errorCode(t, res) != "busy" || !strings.Contains(text(res), "a macro on window 0xa1 of the same app holds left button, shift") || time.Since(begin) > 5*time.Second {
		t.Fatalf("%v: %s", time.Since(begin), text(res))
	}
	if res := e.macro(`{"window":"0xb2","events":[[0,"key_down","w"]]}`); errorCode(t, res) != "busy" {
		t.Fatal(text(res))
	}
	if res := e.act(`{"window":"0xc3","actions":[["key","a"]]}`); res.IsError {
		t.Fatal(text(res))
	}
	// So is a call of another session, which reads the macro from the window's lock.
	other := e.newServer()
	begin = time.Now()
	res = mirrored(t, callTool(other, context.Background(), actOn, `{"window":"0xa1","actions":[["key","a"]]}`))
	if errorCode(t, res) != "busy" || !strings.Contains(text(res), "a macro of another session holds something down on window 0xa1") || time.Since(begin) > 5*time.Second {
		t.Fatalf("%v: %s", time.Since(begin), text(res))
	}
	res = mirrored(t, callTool(other, context.Background(), actOn, `{"window":"0xb2","actions":[["key","a"]]}`))
	if errorCode(t, res) != "busy" {
		t.Fatal(text(res))
	}
	// A further call adds events, here the releases, after which the macro ends by itself.
	res = e.macro(`{"shot":"` + shot + `","events":[[0,"move",60,70,50],[60,"mouse_up"],[60,"key_up","shift"]]}`)
	if res.IsError || strings.Contains(text(res), "macro") {
		t.Fatal(text(res))
	}
	if !e.waitFor(func() bool { _, exited := e.streams(); return exited == 1 }) {
		t.Fatal("the macro's sender did not end")
	}
	if res := mirrored(t, callTool(other, context.Background(), actOn, `{"window":"0xa1","actions":[["key","a"]]}`)); res.IsError {
		t.Fatal(text(res))
	}
}

func TestMacroDetachedAndJoined(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	begin := time.Now()
	res := e.macro(`{"window":"0xa1","detach":true,"events":[[0,"key_down","w"],[900,"key_up","w"]]}`)
	if res.IsError || time.Since(begin) > 700*time.Millisecond || get(t, res, "macro.state") != "running" || !strings.Contains(summaryOf(t, res), "macro running, 0.") {
		t.Fatalf("%v: %s", time.Since(begin), text(res))
	}
	// It does not wait for the window, which a game that keeps drawing would hold back.
	if strings.Contains(summaryOf(t, res), "quiet") || strings.Contains(summaryOf(t, res), "redraw") || !strings.Contains(summaryOf(t, res), "shot s") {
		t.Fatal(text(res))
	}
	// A call without events waits for the macro's last event.
	res = e.macro(`{"window":"0xa1"}`)
	if res.IsError || time.Since(begin) < 900*time.Millisecond || strings.Contains(text(res), "macro") {
		t.Fatalf("%v: %s", time.Since(begin), text(res))
	}
	if !e.waitFor(func() bool { _, exited := e.streams(); return exited == 1 }) {
		t.Fatal("the macro's sender did not end")
	}
	// Without a macro, such a call is an act without actions.
	if res := e.macro(`{"window":"0xa1"}`); res.IsError {
		t.Fatal(text(res))
	}
}

func TestMacroReleaseAndExpiry(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	if res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"]]}`); res.IsError || get(t, res, "macro.state") != "holding" {
		t.Fatal(text(res))
	}
	// release ends the macro, whose sender lets go of what it holds as its input ends.
	res := e.release(`{"window":"0xa1"}`)
	if res.IsError || get(t, res, "macro") != true || !strings.Contains(text(res), "macro ended, and what it held was let go") {
		t.Fatal(text(res))
	}
	if _, exited := e.streams(); exited != 1 || e.server.macroOn("0xa1", "1a") != nil {
		t.Fatal("the macro's sender did not end with the release")
	}
	if res := e.act(`{"window":"0xa1"}`); res.IsError || strings.Contains(text(res), "macro") {
		t.Fatal(text(res))
	}
	// A macro that only holds something ends lease-ms after the session's last call on the window, and the next result
	// of the window says so, once.
	e.server.cfg.LeaseMs = 300
	if res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"]]}`); res.IsError {
		t.Fatal(text(res))
	}
	if !e.waitFor(func() bool { _, exited := e.streams(); return exited == 2 }) {
		t.Fatal("the macro did not expire")
	}
	if !e.waitFor(func() bool { return e.server.macroOn("0xa1", "1a") == nil }) {
		t.Fatal("the macro is still the window's")
	}
	res = e.act(`{"window":"0xa1"}`)
	if res.IsError || !strings.Contains(summaryOf(t, res), "macro ended: its hold ran out and was released") || get(t, res, "macro.ended") != "expired" {
		t.Fatal(text(res))
	}
	if res := e.act(`{"window":"0xa1"}`); strings.Contains(text(res), "macro") {
		t.Fatal(text(res))
	}
	// The session's end ends its macros.
	e.server.cfg.LeaseMs = 60000
	if res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"]]}`); res.IsError {
		t.Fatal(text(res))
	}
	e.server.Shutdown(context.Background())
	if _, exited := e.streams(); exited != 3 {
		t.Fatal("the session's end left a macro's sender running")
	}
}

func TestMacroSenderFailures(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	// Events that fail the sender's checks are not scheduled, and the macro that has nothing else to do ends.
	t.Setenv("FAKE_INPUT_MODE", "streamfail:invalid_arguments:1")
	res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"],[50,"key_up","nosuchkey"]]}`)
	if errorCode(t, res) != "invalid_arguments" || !strings.Contains(text(res), "events[1]: fake invalid_arguments") {
		t.Fatal(text(res))
	}
	if !e.waitFor(func() bool { _, exited := e.streams(); return exited == 1 }) {
		t.Fatal("the macro's sender did not end")
	}
	// A stream that the connection ends tells why, which the next result of the window passes on.
	t.Setenv("FAKE_INPUT_MODE", "streamend:input_paused")
	started := e.macro(`{"window":"0xa1","detach":true,"events":[[0,"key_down","w"]]}`)
	if !e.waitFor(func() bool { return e.server.macroOn("0xa1", "1a") == nil }) {
		t.Fatal("the macro is still the window's")
	}
	t.Setenv("FAKE_INPUT_MODE", "ok")
	// The first result of the window after the macro's end tells of it, which is that of the call itself when the
	// stream ended before it returned, and no result after it does.
	res = e.act(`{"window":"0xa1"}`)
	const paused = "macro ended: the plugin paused input to the window"
	if res.IsError || strings.Contains(text(started), paused) == strings.Contains(summaryOf(t, res), paused) {
		t.Fatalf("%s | %s", text(started), text(res))
	}
	if res := e.act(`{"window":"0xa1"}`); strings.Contains(text(res), "macro") {
		t.Fatal(text(res))
	}
	// A sender that does not start with --stream fails the call.
	e.server.cfg.Input = "/nonexistent/hyprmasq-input"
	if res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"]]}`); errorCode(t, res) != "internal" {
		t.Fatal(text(res))
	}
	// The call that failed gave the window's lock back.
	e.server.cfg.Input = os.Args[0]
	if res := e.act(`{"window":"0xa1","actions":[["key","a"]]}`); res.IsError {
		t.Fatal(text(res))
	}
}

func TestMacroShortWaitForAGame(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	whole := []hypr.IntRect{{X: 0, Y: 0, Width: 640, Height: 400}}
	e.window("0xa1", "1a", 640, 400, func(w *fakeWindow) { w.Socket, w.Commits, w.PointerLock, w.Animated = true, 10, "locked", whole })
	// The plugin's answer to the short wait, whose quiet is longer than its deadline: the window drew five frames.
	e.fake.with(func() {
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
			quiet, _ := strconv.Atoi(args["quiet"])
			deadline, _ := strconv.Atoi(args["deadline"])
			if quiet <= deadline {
				return ""
			}
			e.fake.mu.Lock()
			defer e.fake.mu.Unlock()
			w.Commits += 5
			return jsonReply(map[string]any{"ok": true, "ended": "timeout", "commits": w.Commits, "socketId": w.socketID(), "redrawObserved": true, "commitsSince": 5,
				"quietMs": 0, "elapsedMs": deadline, "resizing": false, "animated": []hypr.IntRect{}})
		}
	})
	// The usual wait of the first call tells that the window redraws whole.
	if res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"],[50,"key_up","w"]]}`); res.IsError || get(t, res, "wait.ended") != "quiet" {
		t.Fatal(text(res))
	}
	// A macro's events are input as a batch's are, so the call that sends them gets the short wait after the last of
	// them, and so does the call that waits for the last event of a macro that runs.
	if res := e.macro(`{"window":"0xa1","events":[[0,"key_down","w"],[50,"key_up","w"]]}`); res.IsError || get(t, res, "wait.ended") != "steady" {
		t.Fatal(text(res))
	}
	if res := e.macro(`{"window":"0xa1","detach":true,"events":[[0,"key_down","w"],[300,"key_up","w"]]}`); res.IsError || get(t, res, "macro.state") != "running" {
		t.Fatal(text(res))
	}
	if res := e.macro(`{"window":"0xa1"}`); res.IsError || get(t, res, "wait.ended") != "steady" {
		t.Fatal(text(res))
	}
}
