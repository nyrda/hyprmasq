package server

import (
	"cmp"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// fakeClipboard is the plugin's agent clipboard for paste tests: clipboard set makes a text with the next serial, or
// fails from the refuseFrom-th text on, and clipboard reports a paste of the text as ended once readAfter queries have
// asked for it, or never with readAfter < 0, and as cut off before its end with truncated.
type fakeClipboard struct {
	mu         sync.Mutex
	readAfter  int
	truncated  bool
	refuseFrom int
	refusal    string // the error code of a refused text, internal without one
	serial     uint64
	queries    int
	texts      []string
	windows    []string // the window that each text was set for, or ""
	staged     string   // the parts of a text that did not fit one request
	events     []string
}

func (c *fakeClipboard) plugin(words []string) (string, bool) {
	if words[0] != "clipboard" {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(words) == 4 && words[1] == "stage" {
		if words[2] != strconv.Itoa(len(c.staged)) {
			return pluginError("invalid_arguments", "not where the staged text ends"), true
		}
		part, _ := hex.DecodeString(words[3])
		c.staged += string(part)
		return jsonReply(map[string]any{"ok": true, "staged": len(c.staged)}), true
	}
	if len(words) >= 3 && words[1] == "set" {
		if c.refuseFrom > 0 && int(c.serial)+1 >= c.refuseFrom {
			return pluginError(cmp.Or(c.refusal, "internal"), "refused"), true
		}
		text, _ := hex.DecodeString(words[2])
		window := words[3:]
		if words[2] == "staged" {
			text, window, c.staged = []byte(c.staged), words[4:], ""
			if words[3] != strconv.Itoa(len(text)) {
				return pluginError("invalid_arguments", "another length is staged"), true
			}
		}
		c.serial, c.queries = c.serial+1, 0
		c.texts, c.windows = append(c.texts, string(text)), append(c.windows, strings.Join(window, " "))
		c.events = append(c.events, fmt.Sprintf("set %d", c.serial))
		return jsonReply(map[string]any{"ok": true, "serial": c.serial}), true
	}
	c.queries++
	read := c.readAfter >= 0 && c.queries > c.readAfter
	if read {
		c.events = append(c.events, fmt.Sprintf("read %d", c.serial))
	}
	n, complete := 0, 0
	if read {
		n = 1
		if !c.truncated {
			complete = 1
		}
	}
	return jsonReply(map[string]any{"ok": true, "serial": c.serial, "held": c.serial > 0, "asked": n, "ended": n, "complete": complete}), true
}

func pasteEnv(t *testing.T, c *fakeClipboard) *testEnv {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits = true, 10 })
	e.fake.onPlugin = c.plugin
	pastes := true
	e.fake.with(func() { e.fake.find("0xa1").Caps.Paste = &pastes })
	return e
}

// x11PasteEnv is pasteEnv with an X11 window, which takes pastes unless the user's clipboard is a copy in an X11 app.
func x11PasteEnv(t *testing.T, c *fakeClipboard, pastes bool) *testEnv {
	e := pasteEnv(t, c)
	e.fake.with(func() {
		w := e.fake.find("0xa1")
		w.XWayland, w.Caps = true, hypr.Capabilities{Hold: true, Paste: &pastes, Keyboard: "x11-focus"}
	})
	return e
}

// A paste whose text the plugin did not take sends no Shift+Insert, which would paste what the agent clipboard held
// before: the sync before it gets no answer, the sender stops there, and the result says that nothing was pasted.
func TestAPasteWhoseTextThePluginRefusesSendsNothing(t *testing.T) {
	// The plugin's reason keeps its code, such as a hook that another plugin holds.
	for _, reason := range []string{"internal", "hook_held", "unsupported"} {
		t.Run(reason, func(t *testing.T) {
			e := pasteEnv(t, &fakeClipboard{refuseFrom: 1, refusal: reason})
			res := e.act(`{"window":"0xa1","actions":[["paste","secret"]]}`)
			if code := errorCode(t, res); code != reason || !strings.Contains(text(res), "nothing was pasted") {
				t.Fatalf("code %q: %s", code, text(res))
			}
			runs := readInputLog(t, e.inputLog)
			answered := slices.ContainsFunc(runs, func(r inputRun) bool { return strings.HasPrefix(r.Event, "answered") })
			stopped := slices.ContainsFunc(runs, func(r inputRun) bool { return r.Event == "sigterm" })
			if answered || !stopped {
				t.Errorf("answered %v, sigterm %v: %v", answered, stopped, runs)
			}
		})
	}
}

// X11 and Wine apps paste the agent's text only when the plugin is told their window, also for a text in parts. A plugin
// that does not report the capability takes no window.
func TestAPasteNamesItsWindowToThePlugin(t *testing.T) {
	long, _ := json.Marshal(strings.Repeat("a\n", 10000))
	yes := true
	for _, c := range []struct {
		name, text, window string
		pastes             *bool
	}{
		{"a short text", `"hello"`, "0xa1", &yes},
		{"a long text", string(long), "0xa1", &yes},
		{"an older plugin", `"hello"`, "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			clip := &fakeClipboard{}
			e := pasteEnv(t, clip)
			e.fake.with(func() { e.fake.find("0xa1").Caps.Paste = c.pastes })
			if res := e.act(`{"window":"0xa1","actions":[["paste",` + c.text + `]]}`); res.IsError || !slices.Equal(clip.windows, []string{c.window}) {
				t.Errorf("windows %v: %s", clip.windows, text(res))
			}
		})
	}
}

// While an X11 window takes no paste, as a paste would end the user's copy in an X11 app, act types a paste that comes out
// the same as typing, and says so. One with control characters would press keys such as Enter, Tab and BackSpace, so it is
// refused before any input, also of the actions before it.
func TestAPasteThatAnX11WindowDoesNotTakeIsTypedOrRefused(t *testing.T) {
	c := &fakeClipboard{}
	e := x11PasteEnv(t, c, false)
	res := e.act(`{"window":"0xa1","actions":[["key","a"],["paste","one line"]]}`)
	if res.IsError || !strings.Contains(text(res), "types the text of the paste at actions [1] key by key") {
		t.Errorf("error %v: %s", res.IsError, text(res))
	}
	if inputs := fmt.Sprint(e.inputs()); !strings.Contains(inputs, "text one line") || strings.Contains(inputs, "Insert") || len(c.texts) != 0 {
		t.Errorf("sent %v, set %v", inputs, c.texts)
	}

	// Also beside a paste whose typing takes longer than the deadline, which is not what the agent has to change first.
	for _, pasted := range []string{`two\nlines`, `two\tcells`, `ab\bcd`, `ab\u001bcd`, `ab\u007fcd`, strings.Repeat("x", 5000) + `"],["paste","two\nlines`} {
		e := x11PasteEnv(t, c, false)
		res := e.act(`{"window":"0xa1","actions":[["key","a"],["paste","` + pasted + `"]]}`)
		if code := errorCode(t, res); code != "unsupported" {
			t.Fatalf("%s: code %q: %s", pasted, code, text(res))
		}
		if inputs := e.inputs(); len(inputs) != 0 || len(c.texts) != 0 {
			t.Errorf("%s: sent %v, set %v", pasted, inputs, c.texts)
		}
	}
}

// The user can copy in an X11 app while act waits for its locks. Their copy stays, and the error does not blame line
// breaks that the text lacks, since a retry types it.
func TestAPasteThatAnX11WindowStopsTakingMeanwhileAsksForARetry(t *testing.T) {
	c := &fakeClipboard{}
	e := x11PasteEnv(t, c, true)
	states := 0
	e.fake.with(func() {
		e.fake.onState = func(w *fakeWindow) {
			// The first state is the one that act plans with.
			states++
			pastes := states == 1
			w.Caps.Paste = &pastes
		}
	})
	res := e.act(`{"window":"0xa1","actions":[["paste","one line"]],"capture":"none"}`)
	if code := errorCode(t, res); code != "unsupported" || !strings.Contains(text(res), "Retry") || strings.Contains(text(res), "line breaks") {
		t.Errorf("code %q: %s", code, text(res))
	}
	if inputs := e.inputs(); len(inputs) != 0 || len(c.texts) != 0 {
		t.Errorf("sent %v, set %v", inputs, c.texts)
	}
}

// A plugin from before long texts went in parts pastes a text in one request only. The error names the limit, so that the
// agent can paste such a text in several actions.
func TestALongTextForAnOlderPluginNamesItsLimit(t *testing.T) {
	c := &fakeClipboard{}
	e := pasteEnv(t, c)
	e.fake.with(func() { e.fake.find("0xa1").Caps.Paste = nil })
	res := e.act(`{"window":"0xa1","actions":[["paste","` + strings.Repeat("x", 16001) + `"]]}`)
	if code := errorCode(t, res); code != "unsupported" || !strings.Contains(text(res), "16000 bytes") || c.staged != "" || len(c.texts) != 0 {
		t.Errorf("code %q, staged %d, set %d: %s", code, len(c.staged), len(c.texts), text(res))
	}
}

// A text longer than one request goes to the plugin in parts, and the app pastes it whole, at once: an app that still works
// on the paste of one part, as in Wine, would miss the next.
func TestALongTextIsPastedOnce(t *testing.T) {
	c := &fakeClipboard{readAfter: 3}
	e := pasteEnv(t, c)
	long := strings.Repeat("é", 20000) // 40000 bytes
	quoted, _ := json.Marshal(long)
	res := e.act(`{"window":"0xa1","actions":[["paste",` + string(quoted) + `]]}`)
	if res.IsError || get(t, res, "actions.unread_pastes") != nil {
		t.Fatalf("error %s", text(res))
	}
	if len(c.texts) != 1 || c.texts[0] != long {
		t.Fatalf("%d texts", len(c.texts))
	}
	if n := strings.Count(fmt.Sprint(e.inputs()), "Insert"); n != 1 {
		t.Errorf("pasted %d times", n)
	}
}

// When no app reads a paste, as in a terminal, which pastes the primary selection on Shift+Insert, or the app closes
// its pipe before the end of the text, the batch goes on, and the result names the paste so that the agent can type the
// text instead.
func TestAPasteThatNoAppReadsWhollyIsReported(t *testing.T) {
	for _, c := range []struct {
		name string
		clip func() *fakeClipboard
	}{
		{"no app asked", func() *fakeClipboard { return &fakeClipboard{readAfter: -1} }},
		{"the app closed its pipe early", func() *fakeClipboard { return &fakeClipboard{truncated: true} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := pasteEnv(t, c.clip())
			res := e.act(`{"window":"0xa1","actions":[["paste","hello"],["key","enter"]]}`)
			if res.IsError {
				t.Fatalf("error %s", text(res))
			}
			if got := get(t, res, "actions.delivery"); got != "complete" {
				t.Errorf("delivery %v", got)
			}
			if got := get(t, res, "actions.unread_pastes"); fmt.Sprint(got) != "[0]" {
				t.Errorf("unread %v", got)
			}
			if !strings.Contains(text(res), "No app read all of the text of the paste") {
				t.Errorf("no hint: %s", text(res))
			}
		})
	}
}

// A paste that a scroll at the end of the batch follows runs in a part of its own, and the result of the batch, which
// is the scroll's, still names the paste that no app read.
func TestAnUnreadPasteBeforeAScrollIsReported(t *testing.T) {
	e := pasteEnv(t, &fakeClipboard{readAfter: -1})
	e.screenshot(`{"window":"0xa1"}`)
	paintOnWaits(e, nil, block(hypr.Rect{X: 100, Y: 50, Width: 20, Height: 10}), stripes)
	res := e.act(`{"window":"0xa1","shot":"s1","actions":[["paste","hello"],["scroll",10,10,3]]}`)
	if res.IsError {
		t.Fatalf("error %s", text(res))
	}
	if get(t, res, "before_scroll") == nil {
		t.Fatalf("not split: %s", text(res))
	}
	if got := get(t, res, "actions.unread_pastes"); fmt.Sprint(got) != "[0]" {
		t.Errorf("unread %v: %s", got, text(res))
	}
}
