package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

func parseBatch(t *testing.T, actions string) []action {
	t.Helper()
	var raw []json.RawMessage
	if err := json.Unmarshal([]byte(actions), &raw); err != nil {
		t.Fatal(err)
	}
	batch, err := parseActions(raw)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

// A look takes dx and dy, and a button that is left, right, middle or none. Without one, its button is decided when it
// runs. Both forms parse alike.
func TestLookActions(t *testing.T) {
	for _, c := range []struct {
		action string
		want   action
	}{
		{`["look",200,-40]`, action{Kind: "look", DX: 200, DY: -40, Button: lookAuto}},
		{`["look","200",0.5,"right"]`, action{Kind: "look", DX: 200, DY: 0.5, Button: "right"}},
		{`["look",0,1,2]`, action{Kind: "look", DY: 1, Button: "middle"}},
		{`{"action":"look","dx":-3,"dy":0,"button":"none"}`, action{Kind: "look", DX: -3, Button: "none"}},
	} {
		a, err := parseAction(json.RawMessage(c.action), "actions[0]")
		if err != nil {
			t.Errorf("%s: %v", c.action, err)
			continue
		}
		if a.Kind != c.want.Kind || a.DX != c.want.DX || a.DY != c.want.DY || a.Button != c.want.Button {
			t.Errorf("%s: %+v", c.action, a)
		}
	}
	for action, want := range map[string]string{
		`["look",0,0]`:                          "actions[0]: dx and dy are both 0; positive dx turns right and positive dy down; the array is [look,dx,dy,button?]",
		`["look",100001,0]`:                     "actions[0]: dx and dy are at most 100000; the array is [look,dx,dy,button?]",
		`["look",10]`:                           "actions[0].dy is missing; the array is [look,dx,dy,button?]",
		`["look",10,10,"auto"]`:                 `actions[0].button must be left, right, middle or none, not "auto"; the array is [look,dx,dy,button?]`,
		`["look",10,10,4]`:                      "actions[0].button must be left, right, middle or none, not 4; the array is [look,dx,dy,button?]",
		`["look",10,10,"left",1]`:               "actions[0] has 5 items, too many for [look,dx,dy,button?]",
		`{"action":"look","dx":1,"dy":1,"x":5}`: "actions[0].x is not a field of look, which takes dx, dy, button",
	} {
		if _, err := parseAction(json.RawMessage(action), "actions[0]"); err == nil || strings.TrimPrefix(err.Error(), "invalid_arguments: ") != want {
			t.Errorf("%s: %v, want %s", action, err, want)
		}
	}
	// An unknown action names look among the forms.
	if _, err := parseAction(json.RawMessage(`["turn",1,1]`), "actions[0]"); err == nil || !strings.Contains(err.Error(), "[look,dx,dy,button?]") {
		t.Errorf("%v", err)
	}
}

// A look that names no button holds the left one from the window's centre, and none once the window's app has the
// pointer locked. The window's state before the batch decides that for a look without input before it that can change
// the lock, and otherwise the sender does, at a sync right before the look, whose answer act gives. A button that the
// look names is held either way, and none never moves the pointer to the centre.
func TestLooksOfABatch(t *testing.T) {
	sync := []string{"sync", "0", "1000"}
	for _, c := range []struct {
		name    string
		actions string
		locked  bool
		want    [][]string
	}{
		{"free", `[["look",200,-40]]`, false, [][]string{{"move", "160", "100"}, {"look", "200", "-40", "left"}}},
		{"locked", `[["look",200,-40]]`, true, [][]string{{"look", "200", "-40", "none"}}},
		{"a button while locked", `[["look",200,0,"right"]]`, true, [][]string{{"move", "160", "100"}, {"look", "200", "0", "right"}}},
		{"none while free", `[["look",0.5,3,"none"]]`, false, [][]string{{"look", "0.5", "3", "none"}}},
		// Motion, pauses, scrolling and a look without a button change no lock.
		{"after motion and a pause", `[["move",10,10],["pause",50],["scroll",10,10,1],["look",5,0]]`, true,
			[][]string{{"move", "5", "5"}, {"sleep", "50"}, {"move", "5", "5"}, {"wheel", "0", "1"}, {"look", "5", "0", "none"}}},
		{"two looks while locked", `[["look",5,0],["look",0,5]]`, true, [][]string{{"look", "5", "0", "none"}, {"look", "0", "5", "none"}}},
		// The sync after a click is the look's.
		{"after a click", `[[20,30],["look",200,0]]`, false,
			[][]string{{"move", "10", "15"}, {"click", "left", "1", "-"}, sync, {"move", "160", "100"}, {"look", "200", "0", "auto"}}},
		{"after a key", `[["key","esc"],["look",200,0]]`, true, [][]string{{"keys", "esc", "1"}, sync, {"move", "160", "100"}, {"look", "200", "0", "auto"}}},
		// A pause between them leaves the click's sync where it was, and the look gets its own.
		{"after a click and a pause", `[[20,30],["pause",50],["look",200,0]]`, false,
			[][]string{{"move", "10", "15"}, {"click", "left", "1", "-"}, sync, {"sleep", "50"}, sync, {"move", "160", "100"}, {"look", "200", "0", "auto"}}},
		// The first look may have made the app lock the pointer for as long as its button was down.
		{"after a look that held a button", `[["look",200,0],["look",0,50]]`, false,
			[][]string{{"move", "160", "100"}, {"look", "200", "0", "left"}, sync, {"move", "160", "100"}, {"look", "0", "50", "auto"}}},
	} {
		batch := parseBatch(t, c.actions)
		st := hypr.State{Size: hypr.Size{Width: 320, Height: 200}}
		if c.locked {
			st.Pointer = &hypr.Pointer{Lock: ptr("locked")}
		}
		resolveLooks(batch, st)
		var got [][]string
		for _, step := range translateBatch(batch, &shot{Scale: 2, Width: 640, Height: 400}) {
			got = append(got, step.Argv)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A look takes the steps of a path as long as it turns, 10 ms apart, and a button, also one that the sender may hold,
// its 50 ms before and after them.
func TestLookSendTime(t *testing.T) {
	for _, c := range []struct {
		argv []string
		ms   int64
	}{
		{[]string{"look", "300", "400", "none"}, 490},
		{[]string{"look", "300", "400", "left"}, 590},
		{[]string{"look", "300", "400", "auto"}, 590},
		{[]string{"look", "5", "0", "none"}, 200},
		{[]string{"look", "-30000", "0", "none"}, 19990},
	} {
		if got := minSendTime([]inputStep{{Argv: c.argv}}).Milliseconds(); got != c.ms {
			t.Errorf("%v: %d ms, want %d", c.argv, got, c.ms)
		}
	}
	if lookMoves(300, 400) != 50 || lookMoves(0, 5) != 21 || lookMoves(100000, 100000) != 2000 {
		t.Errorf("%d %d %d", lookMoves(300, 400), lookMoves(0, 5), lookMoves(100000, 100000))
	}
}

// A look needs a plugin that delivers relative motion, and with a button the hold capability.
func TestLookCapabilities(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Caps.Relative = nil })
	res := e.act(`{"window":"0xa1","actions":[["look",100,0]],"capture":"none"}`)
	if errorCode(t, res) != "unsupported" || !strings.Contains(text(res), hintLookPlugin) || len(e.inputs()) != 0 {
		t.Errorf("%s", text(res))
	}
	e.window("0xb2", "2b", 320, 200, func(w *fakeWindow) { w.Caps.Hold = false })
	for actions, button := range map[string]bool{`[["look",100,0]]`: true, `[["look",100,0,"middle"]]`: true, `[[10,10],["look",100,0]]`: true} {
		res = e.act(`{"window":"0xb2","shot":"` + shotID(t, e.screenshot(`{"window":"0xb2"}`)) + `","actions":` + actions + `,"capture":"none"}`)
		if (errorCode(t, res) == "unsupported") != button || !strings.Contains(text(res), hintLookHold) ||
			!strings.Contains(text(res), "(look) with a button held needs the hold capability, which window 0xb2 lacks") {
			t.Errorf("%s: %s", actions, text(res))
		}
	}
	res = e.act(`{"window":"0xb2","actions":[["look",100,0,"none"]],"capture":"none"}`)
	if res.IsError || !reflect.DeepEqual(e.inputs(), [][]string{{"look", "100", "0", "none"}}) || len(e.inputs()) != 1 {
		t.Errorf("%v: %s", e.inputs(), text(res))
	}
}

// The result of a batch with a look tells what became of the pointer: an app that locked it while the look's button was
// down, one that never locked it, with what to try then, and one that has it locked, which every result names from then
// on and the first one explains.
func TestLookResult(t *testing.T) {
	e := newTestEnv(t)
	w := e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits = true, 10 })
	// The app locks the pointer while the left button is down.
	e.fake.with(func() {
		e.fake.onState = func(w *fakeWindow) {
			if e.senderLogged("exit") {
				w.PointerLocks = 1
			}
		}
	})
	res := e.act(`{"window":"0xa1","actions":[["look",200,0]],"capture":"none"}`)
	if res.IsError || !reflect.DeepEqual(get(t, res, "actions.look"), map[string]any{"pointer": "held", "button": "left"}) || get(t, res, "pointer") != nil ||
		!strings.Contains(summaryOf(t, res), "1/1 delivered · ") || !strings.HasSuffix(summaryOf(t, res), " · pointer locked during the look") || get(t, res, "hint") != nil {
		t.Errorf("%s", text(res))
	}
	if !reflect.DeepEqual(e.inputs(), [][]string{{"move", "160", "100", "look", "200", "0", "left"}}) {
		t.Errorf("%v", e.inputs())
	}
	// It never locks it: the look was a drag.
	e.fake.with(func() { e.fake.onState = nil })
	res = e.act(`{"window":"0xa1","actions":[["look",200,0,"right"]],"capture":"none"}`)
	hint, _ := get(t, res, "hint").(string)
	if res.IsError || !reflect.DeepEqual(get(t, res, "actions.look"), map[string]any{"pointer": "free", "button": "right"}) ||
		!strings.HasSuffix(summaryOf(t, res), " · look without a pointer lock") || !strings.Contains(hint, "a drag from the window's centre with the right button held") {
		t.Errorf("%s", text(res))
	}
	res = e.act(`{"window":"0xa1","actions":[["look",200,0,"none"]],"capture":"none"}`)
	if hint, _ := get(t, res, "hint").(string); res.IsError || hint != hintLookFree {
		t.Errorf("%s", text(res))
	}
	// It has it locked: the look goes out alone, the result names the lock, and the first one explains it, also the
	// result of a batch without a look, whose shot read the window.
	e.fake.with(func() { w.PointerLock = "locked" })
	before := len(e.inputs())
	res = e.act(`{"window":"0xa1","actions":[["look",200,0]],"capture":"none"}`)
	if res.IsError || !reflect.DeepEqual(get(t, res, "actions.look"), map[string]any{"pointer": "locked", "button": "none"}) || get(t, res, "pointer") != "locked" ||
		!strings.HasSuffix(summaryOf(t, res), " · pointer locked") || get(t, res, "hint") != hintPointerLocked+" "+hintLockedMacro {
		t.Errorf("%s", text(res))
	}
	if got := e.inputs()[before:]; !reflect.DeepEqual(got, [][]string{{"look", "200", "0", "none"}}) {
		t.Errorf("%v", got)
	}
	res = e.act(`{"window":"0xa1","actions":[["key","w"]]}`)
	if res.IsError || get(t, res, "pointer") != "locked" || get(t, res, "actions.look") != nil || !strings.Contains(summaryOf(t, res), " · pointer locked") ||
		strings.Contains(text(res), hintPointerLocked) {
		t.Errorf("%s", text(res))
	}
	// windows lists it.
	if listing := text(e.windows()); !strings.Contains(listing, " · pointer locked") {
		t.Errorf("%s", listing)
	}
	// Another window's first result with a lock explains it too, also without a look.
	e.window("0xb2", "2b", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits, w.PointerLock = true, 10, "locked" })
	res = e.act(`{"window":"0xb2","actions":[["key","w"]]}`)
	if hint, _ := get(t, res, "hint").(string); res.IsError || !strings.Contains(hint, hintPointerLocked) {
		t.Errorf("%s", text(res))
	}
}

// A look after input that can make the app lock the pointer holds the left button only when the pointer is not locked by
// then: act answers the sync before it with what the window says.
func TestLookAfterAClickThatLocks(t *testing.T) {
	for _, locks := range []bool{true, false} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits = true, 10 })
		shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
		e.fake.with(func() {
			e.fake.onState = func(w *fakeWindow) {
				if locks && e.senderLogged("sync 2") {
					w.PointerLock, w.PointerLocks = "locked", 1
				}
			}
		})
		res := e.act(`{"shot":"` + shot + `","actions":[[20,30],["look",200,0]]}`)
		if res.IsError || get(t, res, "actions.delivery") != "complete" {
			t.Fatalf("%s", text(res))
		}
		want := `"event":"answered 2"`
		if locks {
			want = `"event":"answered 2 locked"`
		}
		answered := false
		for _, r := range readInputLog(t, e.inputLog) {
			answered = answered || strings.Contains(`"event":"`+r.Event+`"`, want)
		}
		if !answered {
			t.Errorf("locks %v: %v", locks, readInputLog(t, e.inputLog))
		}
		pointer := "free"
		if locks {
			pointer = "locked"
		}
		if got, _ := get(t, res, "actions.look.pointer").(string); got != pointer {
			t.Errorf("locks %v: %s", locks, text(res))
		}
	}
}

// The result of a look whose button the sender decided names the button that it held: none where a click before it
// locked the pointer, also when the app lets the pointer go after the look, and the left one where keys before it freed
// the pointer, which the look then moved without a lock.
func TestLookButtonTheSenderHeld(t *testing.T) {
	e := newTestEnv(t)
	w := e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits = true, 10 })
	shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
	e.fake.with(func() {
		e.fake.onState = func(w *fakeWindow) {
			switch {
			case e.senderLogged("exit"):
				w.PointerLock = ""
			case e.senderLogged("sync 2"):
				w.PointerLock, w.PointerLocks = "locked", 1
			}
		}
	})
	res := e.act(`{"shot":"` + shot + `","actions":[[20,30],["look",200,0]],"capture":"none"}`)
	if res.IsError || !reflect.DeepEqual(get(t, res, "actions.look"), map[string]any{"pointer": "held", "button": "none"}) {
		t.Errorf("%s", text(res))
	}
	e.fake.with(func() {
		w.PointerLock = "locked"
		e.fake.onState = func(w *fakeWindow) {
			if e.senderLogged("sync 1") {
				w.PointerLock = ""
			}
		}
	})
	res = e.act(`{"window":"0xa1","actions":[["key","esc"],["look",200,0]],"capture":"none"}`)
	if res.IsError || !reflect.DeepEqual(get(t, res, "actions.look"), map[string]any{"pointer": "free", "button": "left"}) ||
		!strings.HasSuffix(summaryOf(t, res), " · look without a pointer lock") {
		t.Errorf("%s", text(res))
	}
}

// A click presses where the pointer is locked, whatever the window shows at its point, so a window that has drawn there
// since the shot does not refuse it.
func TestClickWhileThePointerIsLocked(t *testing.T) {
	slow(t)
	for _, locked := range []bool{false, true} {
		e := newTestEnv(t)
		f := &form{blocks: []hypr.Rect{button}}
		w := formWindow(e, f)
		shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
		e.redraw(w, f, moved(button, 60))
		if locked {
			e.fake.with(func() { w.PointerLock = "locked" })
		}
		res := e.act(`{"shot":"` + shot + `","actions":[[240,190]]}`)
		if stale := errorCode(t, res) == "stale_shot"; stale == locked {
			t.Errorf("locked %v: %s", locked, text(res))
		}
	}
}
