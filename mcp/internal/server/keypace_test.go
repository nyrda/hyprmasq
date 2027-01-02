package server

import (
	"slices"
	"strings"
	"testing"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// The actions that the last sender got, from the first key or text on.
func sentKeys(t *testing.T, e *testEnv) string {
	t.Helper()
	runs := e.inputs()
	sent := runs[len(runs)-1]
	first := slices.IndexFunc(sent, func(arg string) bool { return arg == "keys" || arg == "text" })
	return strings.Join(sent[first:], " ")
}

func TestKeysAreHeldOverAFrameInGames(t *testing.T) {
	const batch = `"actions":[["key","esc"],["key","w",2],["key",["ctrl","s"]],["type","hi"],["hold","d",20]]`
	const usual = "keys esc 1 keys w 2 keys ctrl+s 1 text hi hold d 20"
	const held = "keys esc 1 50 keys w 2 50 keys ctrl+s 1 50 text hi hold d 20"
	for _, c := range []struct {
		name string
		set  func(e *testEnv, w *fakeWindow)
		want string
	}{
		{"another app", func(e *testEnv, w *fakeWindow) {}, usual},
		{"a game on Steam or Proton", func(e *testEnv, w *fakeWindow) { e.fake.environ[4242] = "HOME=/home/a\x00SteamAppId=3950020\x00" }, held},
		{"a program that Steam names no game to", func(e *testEnv, w *fakeWindow) { e.fake.environ[4242] = "SteamAppId=\x00" }, usual},
		{"Proton's tag", func(e *testEnv, w *fakeWindow) { w.XDGTag = "proton-game" }, held},
		{"the content type game", func(e *testEnv, w *fakeWindow) { w.ContentType = "game" }, held},
		{"the content type video", func(e *testEnv, w *fakeWindow) { w.ContentType = "video" }, usual},
		{"a pointer lock", func(e *testEnv, w *fakeWindow) { w.PointerLock = "locked" }, held},
		{"a pointer lock that the app let go of", func(e *testEnv, w *fakeWindow) { w.PointerLocks = 1 }, held},
		{"a pointer that is confined", func(e *testEnv, w *fakeWindow) { w.PointerLock = "confined" }, usual},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			w := e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket = true })
			e.fake.with(func() {
				w.PID = 4242
				c.set(e, w)
			})
			if res := e.act(`{"window":"0xa1",` + batch + `}`); res.IsError {
				t.Fatal(text(res))
			}
			if got := sentKeys(t, e); got != c.want {
				t.Errorf("sent %q, want %q", got, c.want)
			}
		})
	}
}

// A key that ends the lock, as Escape does for a game's menu, leaves the window one of a game, also when the plugin did
// not count the lock.
func TestKeysInAGameThatLetThePointerGo(t *testing.T) {
	e := newTestEnv(t)
	w := e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.PointerLock = true, "locked" })
	for range 2 {
		if res := e.act(`{"window":"0xa1","actions":[["key","esc"]]}`); res.IsError {
			t.Fatal(text(res))
		}
		if got := sentKeys(t, e); got != "keys esc 1 50" {
			t.Errorf("sent %q", got)
		}
		e.fake.with(func() { w.PointerLock = "" })
	}
}

// A call that waits for another one's turn goes by what the window is then, as when that one made the app lock the pointer.
func TestKeyPaceOfTheWindowRightBeforeTheInput(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket = true })
	states := 0
	e.fake.with(func() {
		e.fake.onState = func(w *fakeWindow) {
			if states++; states > 1 {
				w.PointerLock = "locked"
			}
		}
	})
	if res := e.act(`{"window":"0xa1","actions":[["key","w"]]}`); res.IsError || sentKeys(t, e) != "keys w 1 50" {
		t.Errorf("sent %q: %s", sentKeys(t, e), text(res))
	}
}

// key_ms stays with its window until the agent changes it, in a game too, and 0 ends it.
func TestKeyMsStaysWithTheWindow(t *testing.T) {
	e := newTestEnv(t)
	w := e.window("0xa1", "1a", 320, 200)
	e.window("0xa2", "1b", 320, 200)
	for _, step := range []struct{ window, keyMs, want string }{
		{"0xa1", "", "keys a 3 text hi"},
		{"0xa1", `,"key_ms":1`, "keys a 3 1 text hi 1"},
		{"0xa1", "", "keys a 3 1 text hi 1"},
		{"0xa2", "", "keys a 3 text hi"},
		{"0xa1", `,"key_ms":0`, "keys a 3 text hi"},
		{"game", "", "keys a 3 50 text hi"},
		{"0xa1", `,"key_ms":20`, "keys a 3 20 text hi 20"},
		// Another window at the address.
		{"new", "", "keys a 3 text hi"},
	} {
		switch step.window {
		case "game":
			e.fake.with(func() { w.ContentType = "game" })
			step.window = "0xa1"
		case "new":
			e.fake.with(func() { w.ContentType, w.StableID = "none", "1c" })
			step.window = "0xa1"
		}
		if res := e.act(`{"window":"` + step.window + `","actions":[["key","a",3],["type","hi"]]` + step.keyMs + `}`); res.IsError {
			t.Fatalf("%+v: %s", step, text(res))
		}
		var keys []string
		sent := e.inputs()[len(e.inputs())-1]
		for i := 0; i < len(sent); i++ {
			if sent[i] == "sync" {
				i += 2
				continue
			}
			keys = append(keys, sent[i])
		}
		if got := strings.Join(keys, " "); got != step.want {
			t.Errorf("%+v: sent %q", step, got)
		}
	}
	for _, bad := range []string{"-1", "81"} {
		if res := e.act(`{"window":"0xa1","actions":[["key","a"]],"key_ms":` + bad + `}`); errorCode(t, res) != "invalid_arguments" || !strings.Contains(text(res), "key_ms must be 0 to 80") {
			t.Errorf("key_ms %s: %s", bad, text(res))
		}
	}
}

// A call that is refused sets no pace for the calls after it.
func TestRefusedCallKeepsTheKeyPace(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	if res := e.act(`{"window":"0xa1","actions":[["key","w",500]],"key_ms":50}`); errorCode(t, res) != "invalid_arguments" {
		t.Fatal(text(res))
	}
	if res := e.act(`{"window":"0xa1","actions":[["key","w"]]}`); res.IsError || sentKeys(t, e) != "keys w 1" {
		t.Errorf("sent %q: %s", sentKeys(t, e), text(res))
	}
}

// The sender counts the keys that text resolves to, and its refusal names the pace of key_ms too.
func TestResolvedKeysAtTheKeyPace(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200)
	t.Setenv("FAKE_INPUT_MODE", "toolong:40000")
	res := e.act(`{"window":"0xa1","actions":[["type","^^"]],"key_ms":50}`)
	if hint, _ := get(t, res, "hint").(string); !strings.Contains(hint, "planned with 100 ms a key") || !strings.Contains(hint, "since key_ms is 50") {
		t.Errorf("hint %q", hint)
	}
	// Nothing was sent, so the next call goes at the usual pace.
	t.Setenv("FAKE_INPUT_MODE", "ok")
	if res := e.act(`{"window":"0xa1","actions":[["type","hi"]]}`); res.IsError || sentKeys(t, e) != "text hi" {
		t.Errorf("sent %q: %s", sentKeys(t, e), text(res))
	}
}

// Shift+Insert keeps the time that its modifier needs, whatever key_ms says.
func TestKeyMsLeavesPastesAlone(t *testing.T) {
	batch := []action{{Kind: "paste", Text: "x"}}
	steps := pacedSteps(translateBatch(batch, nil), batch, keyPace{keys: 1, text: 1, given: true})
	if at := slices.IndexFunc(steps, func(s inputStep) bool { return s.Argv[0] == "keys" }); at < 0 || len(steps[at].Argv) != 3 {
		t.Errorf("steps %v", steps)
	}
}

// The deadline is planned with the pace that the keys go at.
func TestDeadlineCountsTheKeyPace(t *testing.T) {
	long := strings.Repeat("a", 2000)
	for _, c := range []struct {
		name, args string
		game       bool
		want       []string // parts of the refusal, or none for a batch that is sent
	}{
		{"200 repeats in a game", `"actions":[["key","w",200]]`, true, []string{"at least 19950 ms to send", "Each press of key takes at least 100 ms here", "smaller key_ms"}},
		{"200 repeats in a game at 10 ms", `"actions":[["key","w",200]],"key_ms":10`, true, nil},
		{"200 repeats in another app", `"actions":[["key","w",200]]`, false, nil},
		{"2000 characters", `"actions":[["type","` + long + `"]]`, false, []string{"at least 29990 ms to send"}},
		{"2000 characters at 1 ms", `"actions":[["type","` + long + `"]],"key_ms":1`, false, nil},
		{"200 characters at 50 ms", `"actions":[["type","` + long[:200] + `"]],"key_ms":50`, false, []string{"at least 19950 ms to send", "Each key takes at least 100 ms here, since key_ms is 50"}},
		{"2000 characters at 50 ms", `"actions":[["type","` + long + `"]],"key_ms":50`, false, []string{"planned with 100 ms a character, so one call types up to about 200 characters"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			w := e.window("0xa1", "1a", 320, 200)
			if c.game {
				e.fake.with(func() { w.ContentType = "game" })
			}
			res := e.act(`{"window":"0xa1",` + c.args + `}`)
			if res.IsError != (c.want != nil) {
				t.Fatal(text(res))
			}
			for _, part := range c.want {
				if !strings.Contains(text(res), part) {
					t.Errorf("no %q in %s", part, text(res))
				}
			}
		})
	}
}

// A window that redraws all the time and is not known for a game tells once why a key may have done nothing.
func TestMissedKeyHint(t *testing.T) {
	for _, c := range []struct {
		name, action string
		set          func(w *fakeWindow)
		want         []bool
	}{
		{"a window that redraws all the time", `["key","a"]`, func(w *fakeWindow) {}, []bool{true, false}},
		{"without a key", `["type","a"]`, func(w *fakeWindow) {}, []bool{false}},
		{"a game", `["key","a"]`, func(w *fakeWindow) { w.ContentType = "game" }, []bool{false}},
		{"a window that settles", `["key","a"]`, func(w *fakeWindow) { w.Animated = nil }, []bool{false}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			w := e.window("0xa1", "1a", 640, 400, func(w *fakeWindow) {
				w.Socket, w.Commits, w.Animated = true, 10, []hypr.IntRect{{X: 0, Y: 0, Width: 640, Height: 400}}
			})
			e.fake.with(func() { c.set(w) })
			for i, want := range c.want {
				res := e.act(`{"window":"0xa1","actions":[` + c.action + `]}`)
				if got := strings.Contains(text(res), hintMissedKey); res.IsError || got != want {
					t.Errorf("call %d: hint %v, want %v: %s", i, got, want, text(res))
				}
			}
		})
	}
}
