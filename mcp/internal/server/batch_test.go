package server

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

func TestPointsLeftOfOrAboveTheWindow(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.PopupBox = &hypr.Rect{X: -20, Y: -10, Width: 340, Height: 210} })
	e.screenshot(`{"window":"0xa1"}`)
	for _, c := range []struct{ actions, mention string }{
		{`[{"action":"click","x":10,"y":30}]`, "actions[0] (click): 10,30 of shot s1"},
		{`[{"action":"type","text":"a"},{"action":"scroll","x":50,"y":10,"dy":1}]`, "actions[1] (scroll): 50,10 of shot s1"},
		{`[{"action":"path","points":[[50,30],[30,30]]}]`, "actions[0] (path): points[1] 30,30 of shot s1"},
	} {
		res := e.act(fmt.Sprintf(`{"window":"0xa1","shot":"s1","actions":%s}`, c.actions))
		if code := errorCode(t, res); code != "out_of_bounds" || !strings.Contains(text(res), c.mention) {
			t.Fatalf("code %q: %s", code, text(res))
		}
		if hint := get(t, res, "hint"); hint != joinHints(hintUnreachable, hintNothingSent) {
			t.Errorf("hint %q", hint)
		}
		if get(t, res, "actions.delivery") != "none" || !hasImage(res) {
			t.Errorf("result %s", text(res))
		}
	}
	if got := e.inputs(); got != nil {
		t.Errorf("sent %q", got)
	}
	// The window's own left edge is reachable.
	if res := e.act(`{"window":"0xa1","shot":"s1","actions":[{"action":"click","x":40,"y":20}],"capture":"none"}`); res.IsError {
		t.Fatal(text(res))
	}
	if got := e.inputs(); !reflect.DeepEqual(got, [][]string{{"move", "0", "0", "click", "left", "1", "-"}}) {
		t.Errorf("inputs %q", got)
	}
}

func TestValidationSendsNothing(t *testing.T) {
	var corners []string
	for i := range maxPathPoints {
		corners = append(corners, [2]string{"[0,0]", "[319,199]"}[i%2])
	}
	zigzag := "[" + strings.Join(corners, ",") + "]"
	cases := []struct {
		name, actions, code, mention string
		noHold                       bool
	}{
		{"unknown action", `[{"action":"tap","x":1,"y":1}]`, "invalid_arguments", "actions[0].action", false},
		{"unknown field", `[{"action":"click","x":1,"y":1,"z":3}]`, "invalid_arguments", "actions[0].z", false},
		{"wrong type", `[{"action":"click","x":"one","y":1}]`, "invalid_arguments", "actions[0].x", false},
		{"count", `[{"action":"click","x":1,"y":1,"count":4}]`, "invalid_arguments", "actions[0].count", false},
		{"count of an alias", `[{"action":"triple_click","x":1,"y":1,"count":2}]`, "invalid_arguments", "actions[0].count is not a field of triple_click", false},
		{"alias without a point", `[{"action":"double_click"}]`, "invalid_arguments", "actions[0].x is missing", false},
		{"modifier", `[{"action":"click","x":1,"y":1,"modifiers":["hyper"]}]`, "invalid_arguments", "hyper", false},
		{"repeat", `[{"action":"key","keys":["a"],"repeat":501}]`, "invalid_arguments", "actions[0].repeat", false},
		{"empty key", `[{"action":"key","keys":["ctrl+"]}]`, "invalid_arguments", "plus", false},
		{"pause too long", `[{"action":"pause","ms":24001}]`, "invalid_arguments", "actions[0].ms must be 0 to 24000, the longest that one call has time for, not 24001", false},
		{"hold too long", `[{"action":"hold","keys":["a"],"ms":24001}]`, "invalid_arguments", "actions[0].ms must be 0 to 24000", false},
		{"hold without a time", `[{"action":"hold","keys":["a"]}]`, "invalid_arguments", "actions[0].ms is missing", false},
		{"hold without keys", `[{"action":"hold","ms":100}]`, "invalid_arguments", "actions[0].keys is missing", false},
		{"repeat of a hold", `[{"action":"hold","keys":["a"],"ms":100,"repeat":2}]`, "invalid_arguments", "actions[0].repeat is not a field of hold", false},
		{"hold_key too long", `[{"action":"hold_key","text":"a","duration":24.5}]`, "invalid_arguments", "actions[0].ms must be 0 to 24000, the longest that one call has time for, not 24500", false},
		{"hold_key without a duration", `[{"action":"hold_key","text":"a"}]`, "invalid_arguments", "actions[0].ms is missing", false},
		{"hold_key with a duration that is no number", `[{"action":"hold_key","text":"a","duration":"one"}]`, "invalid_arguments", "actions[0].duration is not a field of hold", false},
		{"hold_key with a null duration", `[{"action":"hold_key","text":"enter","duration":null}]`, "invalid_arguments", "actions[0].duration is not a field of hold", false},
		{"hold_key with a null text", `[{"action":"hold_key","text":null,"duration":1}]`, "invalid_arguments", "actions[0].text is not a field of hold", false},
		{"hold without hold", `[{"action":"key","keys":["enter"]},{"action":"hold","keys":["shift"],"ms":100}]`, "unsupported",
			"actions[1] (hold) keeping shift pressed needs the hold capability, which window 0xa1 lacks", true},
		{"notch", `[{"action":"scroll","x":1,"y":1,"dy":1.5}]`, "invalid_arguments", "notch", false},
		{"later action", `[{"action":"type","text":"a"},{"action":"click","x":700,"y":1}]`, "out_of_bounds", "actions[1] (click)", false},
		{"bottom edge", `[{"action":"click","x":1,"y":400}]`, "out_of_bounds", "1,400", false},
		{"path of one point", `[{"action":"path","points":[[1,1]]}]`, "invalid_arguments", "actions[0].points must have 2 to 500 points", false},
		{"path point", `[{"action":"path","points":[[1,1],[2]]}]`, "invalid_arguments", "actions[0].points[1] must be [x, y]", false},
		{"path curve", `[{"action":"path","points":[[1,1],[2,2]],"curve":"bezier"}]`, "invalid_arguments", "actions[0].curve must be line or spline", false},
		{"click without a button", `[{"action":"click","x":1,"y":1,"button":"none"}]`, "invalid_arguments", "actions[0].button must be left, right or middle", false},
		{"path target", `[{"action":"path","points":[[1,1],[5,5],[1,-1]]}]`, "out_of_bounds", "points[2] 1,-1", false},
		{"path without hold", `[{"action":"path","points":[[1,1],[5,5]]}]`, "unsupported", "actions[0] (path) needs the hold capability", true},
		{"hover path with modifiers without hold", `[{"action":"path","points":[[1,1],[5,5]],"button":"none","modifiers":["shift"]}]`, "unsupported",
			"actions[0] (path) with modifiers needs the hold capability", true},
		// 499 segments across the window are more than 2000 samples of a spline each, and 500 points of a line.
		{"spline samples", `[{"action":"path","points":` + zigzag + `},{"action":"path","curve":"spline","points":` + zigzag + `},{"action":"path","curve":"spline","points":` + zigzag + `}]`,
			"invalid_arguments", "actions[2] (path): the paths of the batch move through more than 4000 points", false},
		{"modifiers without hold", `[{"action":"click","x":1,"y":1},{"action":"click","x":1,"y":1,"modifiers":["ctrl"]}]`, "unsupported", "actions[1] (click) with modifiers needs the hold capability", true},
		{"chord without hold", `[{"action":"key","keys":["a","b"]}]`, "unsupported", "actions[0] (key) holding a while it presses b needs the hold capability, which window 0xa1 lacks", true},
		{"held key after a modifier", `[{"action":"key","keys":["enter"]},{"action":"key","keys":["ctrl+Shift_L","space","x"]}]`, "unsupported",
			"actions[1] (key) holding space while it presses x needs the hold capability", true},
		{"nul in text", `[{"action":"type","text":"a\u0000b"}]`, "invalid_arguments", "actions[0].text", false},
		{"nul in key", `[{"action":"key","keys":["a\u0000"]}]`, "invalid_arguments", "actions[0].keys", false},
		{"notches", `[{"action":"scroll","x":1,"y":1,"dy":-101}]`, "invalid_arguments", "at most 100 wheel notches", false},
		{"chord", `[{"action":"key","keys":["ctrl+alt+shift+super+a+b+c+d+e+f"]}]`, "invalid_arguments", "at most 9 keys", false},
		{"key name", `[{"action":"key","keys":["` + strings.Repeat("x", 64) + `"]}]`, "invalid_arguments", "longer than 63 bytes", false},
		{"text", `[{"action":"type","text":"` + strings.Repeat("x", 40000) + `"},{"action":"type","text":"` + strings.Repeat("y", 30000) + `"}]`,
			"invalid_arguments", "actions[1].text", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Caps.Hold = !c.noHold })
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(fmt.Sprintf(`{"window":"0xa1","shot":"s1","actions":%s}`, c.actions))
			if code := errorCode(t, res); code != c.code {
				t.Fatalf("code %q, want %q: %s", code, c.code, text(res))
			}
			if !strings.Contains(text(res), c.mention) {
				t.Errorf("%q does not mention %q", text(res), c.mention)
			}
			if got := get(t, res, "actions.delivery"); got != "none" {
				t.Errorf("delivery %v", got)
			}
			if got := e.inputs(); got != nil {
				t.Errorf("sent %q", got)
			}
			if got := e.fake.requestsMatching("j/hyprmasq wait"); got != nil {
				t.Errorf("waited: %q", got)
			}
			if got := e.fake.requestsMatching("j/hyprmasq lease"); got != nil {
				t.Errorf("leased: %q", got)
			}
		})
	}
}

// Without hold, the user's own input to the app may take the keyboard back between the frames of a chord, after which
// the plugin enters the window again with no keys held, but with the modifier state. So chords that hold only modifiers
// before their last key need no hold.
func TestChordsOfModifiersNeedNoHold(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Caps.Hold = false })
	for _, keys := range []string{`["ctrl","shift","t"]`, `["Shift_L","a"]`, `["iso_level3_shift","q"]`, `["ctrl","shift"]`, `["ctrl+plus"]`, `["a"]`} {
		res := e.act(`{"window":"0xa1","actions":[{"action":"key","keys":` + keys + `,"repeat":2}],"capture":"none"}`)
		if res.IsError {
			t.Errorf("%s: %s", keys, text(res))
		}
	}
	if got := len(e.inputs()); got != 6 {
		t.Errorf("%d senders", got)
	}
	res := e.act(`{"window":"0xa1","actions":[{"action":"key","keys":["ctrl","a","c"]}]}`)
	if code := errorCode(t, res); code != "unsupported" || get(t, res, "hint") != joinHints(hintChordHoldMissing, hintNothingSent) {
		t.Errorf("code %q: %s", code, text(res))
	}
}

// A path of two points replaced the drag action, which models still reach for by name, as do those that know
// Anthropic's computer use tool by left_click_drag. act refuses it in either form, sends nothing, and says how to send
// the same input as a path.
func TestDragIsAPath(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	e.screenshot(`{"window":"0xa1"}`)
	for _, c := range []struct {
		actions, name string
		index         int
	}{
		{`[{"action":"drag","from":[10,10],"to":[100,50]}]`, "drag", 0},
		{`[["drag",[10,10],[100,50]]]`, "drag", 0},
		{`[{"action":"click","x":5,"y":5},{"action":"left_click_drag","x":100,"y":50}]`, "left_click_drag", 1},
	} {
		res := e.act(`{"window":"0xa1","shot":"s1","actions":` + c.actions + `}`)
		message := fmt.Sprintf(`actions[%d]: %s is a path of two points: ["path",[from,to]]`, c.index, c.name)
		if code := errorCode(t, res); code != "invalid_arguments" || get(t, res, "error.message") != message || get(t, res, "hint") != hintDragIsPath {
			t.Errorf("%s: code %q: %s", c.actions, code, text(res))
		}
		if get(t, res, "actions.delivery") != "none" {
			t.Errorf("%s: delivery %v", c.actions, get(t, res, "actions.delivery"))
		}
	}
	if got := e.inputs(); got != nil {
		t.Errorf("sent %q", got)
	}
}

// A path without a button only moves the pointer, which needs no hold, as a move does not.
func TestHoverPathNeedsNoHold(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Caps.Hold = false })
	e.screenshot(`{"window":"0xa1"}`)
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[{"action":"path","points":[[10,10],[100,10],[100,100]],"button":"none"}],"capture":"none"}`)
	if res.IsError || get(t, res, "actions.delivery") != "complete" {
		t.Fatal(text(res))
	}
	if got := e.inputs(); !reflect.DeepEqual(got, [][]string{{"path", "3", "5", "5", "50", "5", "50", "50", "none", "-"}}) {
		t.Errorf("inputs %q", got)
	}
}

func TestTranslate(t *testing.T) {
	identity := func(x, y float64) (float64, float64) { return x/2 - 1, y/2 + 0.25 }
	cases := []struct {
		action string
		want   [][]string
	}{
		{`{"action":"click","x":10,"y":20}`, [][]string{{"move", "4", "10.25"}, {"click", "left", "1", "-"}}},
		{`{"action":"click","x":10,"y":20,"button":"right","count":2,"modifiers":["control","shift"]}`, [][]string{{"move", "4", "10.25"}, {"click", "right", "2", "ctrl+shift"}}},
		{`{"action":"click","x":1,"y":1,"modifiers":["ctrl+alt"]}`, [][]string{{"move", "-0.5", "0.75"}, {"click", "left", "1", "ctrl+alt"}}},
		{`{"action":"triple_click","x":10,"y":20}`, [][]string{{"move", "4", "10.25"}, {"click", "left", "3", "-"}}},
		{`{"action":"double_click","x":10,"y":20,"modifiers":["shift"]}`, [][]string{{"move", "4", "10.25"}, {"click", "left", "2", "shift"}}},
		{`{"action":"left_click","x":10,"y":20}`, [][]string{{"move", "4", "10.25"}, {"click", "left", "1", "-"}}},
		{`{"action":"right_click","x":10,"y":20}`, [][]string{{"move", "4", "10.25"}, {"click", "right", "1", "-"}}},
		{`{"action":"middle_click","x":10,"y":20}`, [][]string{{"move", "4", "10.25"}, {"click", "middle", "1", "-"}}},
		{`{"action":"move","x":3,"y":5}`, [][]string{{"move", "0.5", "2.75"}}},
		{`{"action":"path","points":[[0,0],[10,10],[20,0]],"button":"right","modifiers":["shift"]}`, [][]string{{"path", "3", "-1", "0.25", "4", "5.25", "9", "0.25", "right", "shift"}}},
		{`{"action":"path","points":[[0,0],[10,10]],"button":"none"}`, [][]string{{"path", "2", "-1", "0.25", "4", "5.25", "none", "-"}}},
		// A spline that does not move still sends the two points that hyprmasq-input needs at least.
		{`{"action":"path","points":[[0,0],[0,0],[0,0]],"curve":"spline"}`, [][]string{{"path", "2", "-1", "0.25", "-1", "0.25", "left", "-"}}},
		{`{"action":"scroll","x":2,"y":2,"dy":3}`, [][]string{{"move", "0", "1.25"}, {"wheel", "0", "3"}}},
		{`{"action":"scroll","x":2,"y":2,"dx":-40.5,"unit":"px"}`, [][]string{{"move", "0", "1.25"}, {"scroll", "-40.5", "0"}}},
		{`{"action":"key","keys":["Ctrl+Shift","T"],"repeat":3}`, [][]string{{"keys", "ctrl+shift+T", "3"}}},
		{`{"action":"key","keys":["Return"]}`, [][]string{{"keys", "enter", "1"}}},
		{`{"action":"key","keys":["ctrl","+"]}`, [][]string{{"keys", "ctrl+plus", "1"}}},
		{`{"action":"key","keys":["F12","XF86AudioMute","del","cmd"]}`, [][]string{{"keys", "f12+XF86AudioMute+delete+super", "1"}}},
		{`{"action":"hold","keys":["Shift","Right"],"ms":1500}`, [][]string{{"hold", "shift+right", "1500"}}},
		{`{"action":"hold","keys":["w"],"ms":0}`, [][]string{{"hold", "w", "0"}}},
		// Anthropic's hold_key: its text is the chord, and its duration the seconds.
		{`{"action":"hold_key","text":"shift+Right","duration":1.5}`, [][]string{{"hold", "shift+right", "1500"}}},
		{`{"action":"hold_key","text":"w","duration":2}`, [][]string{{"hold", "w", "2000"}}},
		{`{"action":"hold_key","keys":["w"],"ms":250}`, [][]string{{"hold", "w", "250"}}},
		{`{"action":"type","text":"<enter> \\n literal"}`, [][]string{{"text", "<enter> \\n literal"}}},
		{`{"action":"pause","ms":250}`, [][]string{{"sleep", "250"}}},
	}
	for _, c := range cases {
		a, err := parseAction(json.RawMessage(c.action), "actions[0]")
		if err != nil {
			t.Errorf("%s: %v", c.action, err)
			continue
		}
		var got [][]string
		for _, step := range translate(0, a, identity) {
			got = append(got, step.Argv)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.action, got, c.want)
		}
	}
}

// A click or drag that more actions follow gets a sync after it, which belongs to the next action. It lasts until keys
// and text after the click come 300 ms after its end, counted with the sender's 50 ms between actions, whose first one
// the sync replaces, and only for the first keys after each click. A click or drag after keys or text gets one before it.
func TestClickSettle(t *testing.T) {
	const click, typed, key = `{"action":"click","x":1,"y":1}`, `{"action":"type","text":"a b"}`, `{"action":"key","keys":["enter"]}`
	for _, c := range []struct {
		batch string
		want  []string
	}{
		{click + "," + typed, []string{"0 move", "0 click", "1 sync 300 1000", "1 text"}},
		{click + `,{"action":"pause","ms":100},` + typed, []string{"0 move", "0 click", "1 sync 150 1000", "1 sleep 100", "2 text"}},
		{click + `,{"action":"pause","ms":200},` + typed, []string{"0 move", "0 click", "1 sync 50 1000", "1 sleep 200", "2 text"}},
		{click + `,{"action":"pause","ms":300},` + typed, []string{"0 move", "0 click", "1 sync 0 1000", "1 sleep 300", "2 text"}},
		{click + `,{"action":"move","x":2,"y":2},` + key, []string{"0 move", "0 click", "1 sync 250 1000", "1 move", "2 keys"}},
		// A scroll is two sender actions, each with its gap.
		{click + `,{"action":"scroll","x":1,"y":1,"dy":1},{"action":"pause","ms":100},` + key, []string{"0 move", "0 click", "1 sync 50 1000", "1 move", "1 wheel", "2 sleep 100", "3 keys"}},
		{click + "," + typed + "," + key, []string{"0 move", "0 click", "1 sync 300 1000", "1 text", "2 keys"}},
		{click + "," + click + "," + key, []string{"0 move", "0 click", "1 sync 0 1000", "1 move", "1 click", "2 sync 300 1000", "2 keys"}},
		{`{"action":"path","points":[[1,1],[5,5],[9,1]]},` + key, []string{"0 path", "1 sync 300 1000", "1 keys"}},
		// A path without a button is motion, as a move is.
		{`{"action":"path","points":[[1,1],[5,5]],"button":"none"},` + key, []string{"0 path", "1 keys"}},
		{`{"action":"click","x":1,"y":1,"count":2},{"action":"scroll","x":1,"y":1,"dy":1}`, []string{"0 move", "0 click", "1 sync 0 1000", "1 move", "1 wheel"}},
		{`{"action":"scroll","x":1,"y":1,"dy":1},` + key, []string{"0 move", "0 wheel", "1 keys"}},
		{key + "," + typed, []string{"0 keys", "1 text"}},
		// A click or a path with a button after keys or text waits for the window's answer to them too, see closingPopup.
		{typed + "," + click, []string{"0 text", "1 sync 0 1000", "1 move", "1 click"}},
		{key + `,{"action":"pause","ms":100},` + click, []string{"0 keys", "1 sleep 100", "2 sync 0 1000", "2 move", "2 click"}},
		{click + "," + key + "," + click, []string{"0 move", "0 click", "1 sync 300 1000", "1 keys", "2 sync 0 1000", "2 move", "2 click"}},
		{key + `,{"action":"path","points":[[1,1],[5,5]]}`, []string{"0 keys", "1 sync 0 1000", "1 path"}},
		{key + `,{"action":"path","points":[[1,1],[5,5]],"button":"none"}`, []string{"0 keys", "1 path"}},
		{key + `,{"action":"scroll","x":1,"y":1,"dy":1}`, []string{"0 keys", "1 move", "1 wheel"}},
	} {
		var raw []json.RawMessage
		if err := json.Unmarshal([]byte("["+c.batch+"]"), &raw); err != nil {
			t.Fatal(err)
		}
		batch, err := parseActions(raw)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, step := range translateBatch(batch, &shot{Scale: 1}) {
			got = append(got, strconv.Itoa(step.Batch)+" "+step.Argv[0])
			if step.Argv[0] == "sleep" || step.Argv[0] == "sync" {
				got[len(got)-1] += " " + strings.Join(step.Argv[1:], " ")
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("[%s]: %q, want %q", c.batch, got, c.want)
		}
	}
}

func TestMinSendTime(t *testing.T) {
	steps := func(argvs ...[]string) []inputStep {
		var out []inputStep
		for _, argv := range argvs {
			out = append(out, inputStep{Argv: argv})
		}
		return out
	}
	for _, c := range []struct {
		steps []inputStep
		ms    int64
	}{
		{steps([]string{"move", "1", "2"}, []string{"click", "left", "1", "-"}), 100},
		{steps([]string{"click", "left", "2", "ctrl"}), 190},
		// A path of two points takes 25 steps of 20 px, or 21 for a short one, with the modifiers' 10 ms.
		{steps([]string{"path", "2", "0", "0", "300", "400", "left", "-"}), 370},
		{steps([]string{"path", "2", "0", "0", "5", "0", "left", "shift"}), 340},
		// 15 and 20 steps of 20 px, as two drags would take, between one press and release.
		{steps([]string{"path", "3", "0", "0", "300", "0", "300", "400", "left", "-"}), 470},
		// 21 steps as for a short drag, and one for the segment that does not move.
		{steps([]string{"path", "3", "0", "0", "100", "0", "100", "0", "left", "-"}), 340},
		// Without a button, 21 steps 10 ms apart, the first one 10 ms after the first point, and the modifiers' 10 ms.
		{steps([]string{"path", "2", "0", "0", "5", "0", "none", "shift"}), 220},
		// At most 2000 steps, as for a drag, and a step for each segment that does not move.
		{steps([]string{"path", "2", "0", "0", "60000", "0", "left", "-"}), 20120},
		{steps([]string{"path", "3", "0", "0", "0", "0", "0", "0", "left", "-"}), 140},
		// Five notches, 20 ms apart and 20 ms after the last, which XWayland needs before the sender's end leaves.
		{steps([]string{"wheel", "2", "-3"}), 100},
		// A smooth scroll gets a wheel's gap after it.
		{steps([]string{"scroll", "0", "-40.5"}), 20},
		// A chord with modifiers presses its key 10 ms after them, holds it 15 ms and repeats 15 ms apart. A key alone
		// is held 5 ms once, or repeated with 1 ms gaps, also through keymap Shift.
		{steps([]string{"keys", "ctrl+l", "3"}), 105},
		{steps([]string{"keys", "right", "100"}), 99},
		{steps([]string{"keys", "A", "2"}), 1},
		// A hold lasts its time, after the 10 ms of its modifiers.
		{steps([]string{"hold", "right", "1500"}), 1500},
		{steps([]string{"hold", "shift+right", "1500"}, []string{"hold", "left", "0"}), 1560},
		{steps([]string{"text", "aé\r\nc"}), 50},
		{steps([]string{"sleep", "250"}, []string{"keys", "enter", "1"}), 305},
		// A sync takes the place of the gap after the action before it, and lasts at least its MIN.
		{steps([]string{"click", "left", "1", "-"}, []string{"sync", "300", "1000"}, []string{"keys", "enter", "1"}), 355},
		{steps([]string{"click", "left", "1", "-"}, []string{"sync", "100", "1000"}, []string{"keys", "enter", "1"}), 155},
		{steps([]string{"click", "left", "1", "-"}, []string{"sync", "20", "1000"}, []string{"keys", "enter", "1"}), 105},
		{steps([]string{"click", "left", "1", "-"}, []string{"sync", "0", "1000"}, []string{"keys", "enter", "1"}), 105},
	} {
		if got := minSendTime(c.steps).Milliseconds(); got != c.ms {
			t.Errorf("%v: %d ms, want %d", c.steps, got, c.ms)
		}
	}
	// At the largest deadline, the hint for input that the deadline cut off no longer suggests a larger one; see TestWording.
	if hint := asToolError(deadlineWhileSending("partial", maxDeadline)).Hint; hint == asToolError(deadlineWhileSending("partial", maxDeadline-time.Millisecond)).Hint {
		t.Errorf("at the largest deadline: %q", hint)
	}
}

// A batch that cannot be sent within the deadline is refused before anything is sent, instead of being cut off.
func TestBatchesThatTheDeadlineCannotFit(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	for _, c := range []struct{ args, message, hint string }{
		{`"actions":[{"action":"key","keys":["a"]}],"deadline_ms":1000`,
			"at least 5 ms to send, about 5 ms with round trips; deadline_ms 1000 leaves 0 ms for it, since its last 2250 ms are kept for stopping input in time and for the capture",
			"Give a deadline_ms of at least 4000"},
		// The most presses of a chord with modifiers fit the longest deadline, and of keys alone four times as many do not.
		{`"actions":[{"action":"key","keys":["ctrl","right"],"repeat":500}]`, "at least 19985 ms to send, about 21983 ms with round trips; deadline_ms 15000 leaves 12750 ms for it",
			"Give a deadline_ms of at least 29000"},
		{`"actions":[` + strings.Repeat(`{"action":"key","keys":["right"],"repeat":500},`, 54) + `{"action":"key","keys":["left"],"repeat":500}],"deadline_ms":30000`,
			"at least 30145 ms to send", "Split it over several calls: one call has time for about 24000 ms of input. Repeated plain keys have 1 ms gaps, and chords with modifiers 40 ms."},
		// Input ends early enough for a sender that the deadline stops to report before the capture.
		{`"actions":[{"action":"key","keys":["a"]}],"deadline_ms":2000`, "deadline_ms 2000 leaves 0 ms for it", "Give a deadline_ms of at least 4000"},
		// Three holds of five seconds, with the gaps between them.
		{`"actions":[["hold","right",5000],["hold","right",5000],["hold","right",5000]]`, "at least 15100 ms to send, about 16610 ms with round trips; deadline_ms 15000 leaves 12750 ms for it",
			"Give a deadline_ms of at least 23000"},
		{`"actions":[{"action":"type","text":"` + strings.Repeat("x", 1000) + `"}]`, "at least 14990 ms to send, about 16489 ms with round trips; deadline_ms 15000 leaves 12750 ms for it",
			"Give a deadline_ms of at least 22000"},
		// A pause is as long as the deadline leaves time for: one that the default does not fit names the deadline that
		// does, the longest pause the longest deadline, and two of them fit no call.
		{`"actions":[["pause",12000]]`, "at least 12000 ms to send, about 13200 ms with round trips; deadline_ms 15000 leaves 12750 ms for it", "Give a deadline_ms of at least 19000"},
		{`"actions":[["pause",24000]]`, "at least 24000 ms to send", "Give deadline_ms 30000, the longest, or split the batch over several calls."},
		{`"actions":[["hold","right",24000]]`, "deadline_ms 15000 leaves 12750 ms for it", "Give deadline_ms 30000, the longest"},
		{`"actions":[["pause",24000],["pause",24000]],"deadline_ms":30000`, "at least 48", "Split it over several calls: one call has time for about 24000 ms of input."},
		// The longest deadline is named only where it leaves a second before the input starts: keys that would leave
		// 8 ms are to be split, and so is text beyond what the description says one call types.
		{`"actions":[["key",["ctrl","right"],500],["key",["ctrl","right"],130]]`, "at least 25", "Split it over several calls: one call has time for about 24000 ms of input."},
		{`"actions":[{"action":"type","text":"` + strings.Repeat("x", 1682) + `"}]`, "at least 25", "one call types up to about 1400 characters"},
		// Text that fits at 15 ms a character, but not with the round trips, which took about 15.5 ms a character in the VM.
		{`"actions":[{"action":"type","text":"` + strings.Repeat("x", 800) + `"}]`, "at least 11990 ms to send, about 13189 ms with round trips; deadline_ms 15000 leaves 12750 ms for it",
			"Give a deadline_ms of at least 19000"},
		{`"actions":[{"action":"type","text":"` + strings.Repeat("x", 2000) + `"}],"deadline_ms":30000`, "at least 29990 ms", "one call types up to about 1400 characters"},
	} {
		res := e.act(`{"window":"0xa1",` + c.args + `}`)
		if code := errorCode(t, res); code != "invalid_arguments" || !strings.Contains(text(res), c.message) || !strings.Contains(get(t, res, "hint").(string), c.hint) {
			t.Errorf("code %q: %s", code, text(res))
		}
		if get(t, res, "actions.delivery") != "none" || hasImage(res) {
			t.Errorf("%s", text(res))
		}
	}

	// Waiting for another window's input left too little time.
	sendLock, err := acquireLock(context.Background(), e.server.sendLockPath(4242, false))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(2*time.Second, sendLock.release)
	res := e.act(`{"window":"0xa1","actions":[{"action":"type","text":"` + strings.Repeat("x", 100) + `"}],"deadline_ms":5000}`)
	if code := errorCode(t, res); code != "deadline" || !strings.Contains(text(res), "takes about 1639 ms to send") || get(t, res, "actions.delivery") != "none" {
		t.Errorf("code %q: %s", code, text(res))
	}
	if e.inputs() != nil || e.fake.requestsMatching("j/hyprmasq lease") != nil {
		t.Errorf("sent %q", e.inputs())
	}
}

// The deadlines that hints suggest, and the character counts of the act description, pass the check.
func TestSuggestedDeadlinesFit(t *testing.T) {
	typing := func(n int) []inputStep { return []inputStep{{Argv: []string{"text", strings.Repeat("x", n)}}} }
	for _, deadline := range []time.Duration{defaultDeadline, maxDeadline} {
		if n := typedWithin(deadline, typeHoldMs+typeGapMs); fitsDeadline(typing(n), deadline, nil, keyPace{}) != nil {
			t.Errorf("%d characters do not fit in %v", n, deadline)
		}
	}
	for _, steps := range [][]inputStep{{{Argv: []string{"keys", "a", "1"}}}, typing(1000), typing(1300), {{Argv: []string{"sleep", "5000"}}}} {
		if enough := deadlineFor(minSendTime(steps)); fitsDeadline(steps, enough, nil, keyPace{}) != nil {
			t.Errorf("%v does not fit in the deadline_ms %d suggested for it", steps[0].Argv[0], enough.Milliseconds())
		}
	}
	// The longest pause and hold that the description names for each deadline fit it with the margin for what comes
	// before the input, and a second more does not.
	for _, c := range []struct {
		ms       int
		deadline time.Duration
	}{{defaultPauseMs, defaultDeadline}, {maxPauseMs, maxDeadline}} {
		for _, kind := range []string{"pause", "hold"} {
			batch := func(ms int) []inputStep {
				a := action{Kind: kind, Ms: ms}
				if kind == "hold" {
					a.Keys = []string{"ctrl", "right"}
				}
				return translate(0, a, func(x, y float64) (float64, float64) { return x, y })
			}
			if need := sendTime(batch(c.ms)) + sendMargin; need > inputTime(c.deadline) {
				t.Errorf("a %s of %d ms and the margin take %v, which %v does not leave", kind, c.ms, need, c.deadline)
			}
			if need := sendTime(batch(c.ms+1000)) + sendMargin; need <= inputTime(c.deadline) {
				t.Errorf("a %s of %d ms fits in %v with the margin, so the description could name a longer one", kind, c.ms+1000, c.deadline)
			}
		}
	}
}

// Text without a line break opens no window, so the act does not wait for one after its wait.
func TestTypingWaitsForNoNewWindow(t *testing.T) {
	e := newTestEnv(t)
	e.server.cfg.NewWindowGrace = 3 * time.Second
	e.window("0xa1", "1a", 320, 200)
	start := time.Now()
	if res := e.act(`{"window":"0xa1","actions":[{"action":"type","text":"hello"},{"action":"pause","ms":10}]}`); res.IsError {
		t.Fatal(text(res))
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("typing took %v, as if it waited for new windows", took)
	}
	if !opensWindows([]action{{Kind: "type", Text: "hello\n"}}) || !opensWindows([]action{{Kind: "click"}}) || !opensWindows([]action{{Kind: "key"}}) ||
		opensWindows([]action{{Kind: "type", Text: "a\tb"}, {Kind: "scroll"}, {Kind: "move"}, {Kind: "pause"}}) {
		t.Error("opensWindows")
	}
}
