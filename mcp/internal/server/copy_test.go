package server

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// fakeCopy is the plugin's record of the last copy that an app made the agent clipboard: copyAt makes a copy of text by
// pid, with the next serial, when clipboard is queried that many times, and later copies come from copy().
type fakeCopy struct {
	mu      sync.Mutex
	serial  uint64
	pid     int
	text    string
	types   []string
	copyAt  int
	queries int
	reads   int
	// Reads that fail before one succeeds, as when the plugin does not answer in time.
	failReads int
	// The user's input ends the copy while its app writes, and ended is whether it did.
	endOnRead, ended bool
	// The next copy's app, text and types.
	nextPID   int
	nextText  string
	nextTypes []string
}

func (c *fakeCopy) copy() {
	c.serial++
	c.pid, c.text, c.types = c.nextPID, c.nextText, c.nextTypes
	if c.types == nil {
		c.types = []string{"text/plain;charset=utf-8", "text/plain"}
	}
}

func (c *fakeCopy) plugin(words []string) (string, bool) {
	if words[0] != "clipboard" {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(words) == 1 {
		c.queries++
		if c.queries == c.copyAt {
			c.copy()
		}
		return jsonReply(map[string]any{"ok": true, "serial": 0, "held": false, "asked": 0, "ended": 0, "complete": 0,
			"copy": map[string]any{"serial": c.serial, "held": c.serial > 0 && !c.ended, "pid": c.pid, "types": c.types}}), true
	}
	if len(words) != 4 || words[1] != "read" {
		return pluginError("invalid_arguments", "usage"), true
	}
	c.reads++
	if c.reads <= c.failReads {
		return pluginError("internal", "no answer"), true
	}
	if words[2] != strconv.FormatUint(c.serial, 10) {
		return pluginError("invalid_arguments", "not that copy"), true
	}
	if !strings.HasPrefix(strings.Join(c.types, " "), "text/") {
		return pluginError("unsupported", "no text"), true
	}
	c.ended = c.endOnRead
	max, _ := strconv.Atoi(words[3])
	text, truncated := c.text, false
	if len(text) > max {
		text, truncated = text[:max], true
	}
	return jsonReply(map[string]any{"ok": true, "serial": c.serial, "type": c.types[0], "hex": hex.EncodeToString([]byte(text)), "bytes": len(text),
		"truncated": truncated, "complete": !truncated}), true
}

func copyEnv(t *testing.T, c *fakeCopy) *testEnv {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits = true, 10 })
	e.fake.onPlugin = c.plugin
	return e
}

// An app's copy through act's input goes to the agent clipboard, which no program outside can read, so act returns its
// text in the summary and in actions.copied, and the hint says where the copy is.
func TestActReturnsTheTextThatItsInputCopied(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: "AQ.key\nline two"}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	if res.IsError {
		t.Fatalf("error %s", text(res))
	}
	if got := get(t, res, "actions.copied.text"); got != "AQ.key\nline two" {
		t.Errorf("text %v", got)
	}
	if !strings.Contains(text(res), `copied to the agent clipboard, 15 bytes: "AQ.key\nline two"`) || !strings.Contains(text(res), "wl-paste does not see it") {
		t.Errorf("text %s", text(res))
	}
	// The next act reports it no more.
	res = e.act(`{"window":"0xa1","actions":[["key","a"]]}`)
	if got := get(t, res, "actions.copied"); got != nil || strings.Contains(text(res), "copied") {
		t.Errorf("reported again: %v %s", got, text(res))
	}
}

// The agent clipboard is one for all windows and agents: a copy that another app made is not this act's, and is not
// read.
func TestActIgnoresACopyOfAnotherApp(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 999, nextText: "other"}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	if got := get(t, res, "actions.copied"); got != nil || c.reads != 0 {
		t.Errorf("copied %v, reads %d", got, c.reads)
	}
}

// A copy that was there before the session's first act on the window, as one of another agent, is not reported.
func TestActIgnoresACopyFromBeforeIt(t *testing.T) {
	c := &fakeCopy{nextPID: 4242, nextText: "earlier"}
	c.copy()
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","a"]]}`)
	if got := get(t, res, "actions.copied"); got != nil || c.reads != 0 {
		t.Errorf("copied %v, reads %d", got, c.reads)
	}
}

// An app such as Chromium writes the clipboard of a copy button a moment after the click, which can be after act has
// returned: the next act on the window reports it, also one without input.
func TestACopyAfterActReturnedComesWithTheNextAct(t *testing.T) {
	c := &fakeCopy{nextPID: 4242, nextText: "late"}
	e := copyEnv(t, c)
	if res := e.act(`{"window":"0xa1","actions":[["key","enter"]]}`); res.IsError || get(t, res, "actions.copied") != nil {
		t.Fatalf("copied before the copy: %s", text(res))
	}
	c.mu.Lock()
	c.copy()
	c.mu.Unlock()
	res := e.act(`{"window":"0xa1","actions":[]}`)
	if got := get(t, res, "actions.copied.text"); got != "late" {
		t.Errorf("text %v: %s", got, text(res))
	}
}

// A copy without text, such as an image, is reported with its types.
func TestACopyWithoutTextNamesItsTypes(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextTypes: []string{"image/png"}}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	if got := get(t, res, "actions.copied.types"); fmt.Sprint(got) != "[image/png]" || get(t, res, "actions.copied.text") != nil {
		t.Errorf("types %v: %s", got, text(res))
	}
	if !strings.Contains(text(res), "copied to the agent clipboard, no text but image/png") {
		t.Errorf("text %s", text(res))
	}
}

// A long copy is returned up to maxCopiedBytes, cut at a character boundary.
func TestALongCopyIsCutAtACharacter(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: "a" + strings.Repeat("é", maxCopiedBytes)}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	got, _ := get(t, res, "actions.copied.text").(string)
	if want := "a" + strings.Repeat("é", maxCopiedBytes/2-1); got != want || get(t, res, "actions.copied.truncated") != true {
		t.Errorf("%d bytes, truncated %v", len(got), get(t, res, "actions.copied.truncated"))
	}
	if !strings.Contains(text(res), fmt.Sprintf("its first %d bytes", maxCopiedBytes-1)) {
		t.Errorf("summary %.200s", text(res))
	}
}

// A copy whose text act could not read, as when the plugin did not answer in time, comes with the next act on the
// window, not never.
func TestACopyThatActCouldNotReadComesWithTheNextAct(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: "slow", failReads: 1}
	e := copyEnv(t, c)
	if res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`); res.IsError || get(t, res, "actions.copied") != nil {
		t.Fatalf("copied without a read: %s", text(res))
	}
	res := e.act(`{"window":"0xa1","actions":[]}`)
	if got := get(t, res, "actions.copied.text"); got != "slow" {
		t.Errorf("text %v: %s", got, text(res))
	}
}

// A long copy that is not UTF-8 throughout, as one in Latin-1, loses no more at its end than the limit needs.
func TestALongCopyWithInvalidTextKeepsItsEnd(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: "caf\xe9 " + strings.Repeat("a", maxCopiedBytes)}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	got, _ := get(t, res, "actions.copied.text").(string)
	if want := "caf\uFFFD " + strings.Repeat("a", maxCopiedBytes-len("caf\uFFFD ")); got != want {
		t.Errorf("%d bytes, ends %q", len(got), got[max(0, len(got)-8):])
	}
}

// Replacing a byte that is not UTF-8 makes the text longer, which the limit holds to all the same.
func TestACopyThatGrowsAsUTF8StaysWithinTheLimit(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: strings.Repeat("a\xe9", maxCopiedBytes)}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	got, _ := get(t, res, "actions.copied.text").(string)
	if len(got) > maxCopiedBytes || !utf8.ValidString(got) || get(t, res, "actions.copied.truncated") != true {
		t.Errorf("%d bytes, truncated %v", len(got), get(t, res, "actions.copied.truncated"))
	}
}

// A copy that the user's input ended while its app wrote is not reported, as its text may lack its end.
func TestACopyThatEndedWhileItsAppWroteIsNotReported(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: "half", endOnRead: true}
	e := copyEnv(t, c)
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	if got := get(t, res, "actions.copied"); got != nil || c.reads != 1 {
		t.Errorf("copied %v, reads %d", got, c.reads)
	}
}

// A plugin that was loaded again numbers its copies anew, and its copies are reported all the same.
func TestACopyAfterThePluginWasLoadedAgainIsReported(t *testing.T) {
	c := &fakeCopy{copyAt: 2, nextPID: 4242, nextText: "first"}
	e := copyEnv(t, c)
	if res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`); get(t, res, "actions.copied.text") != "first" {
		t.Fatalf("first copy: %s", text(res))
	}
	c.mu.Lock()
	c.serial, c.queries, c.nextText = 0, 0, "second"
	c.mu.Unlock()
	res := e.act(`{"window":"0xa1","actions":[["key","ctrl+c"]]}`)
	if got := get(t, res, "actions.copied.text"); got != "second" {
		t.Errorf("text %v: %s", got, text(res))
	}
}
