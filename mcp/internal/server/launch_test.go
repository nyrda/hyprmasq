package server

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

func TestLaunch(t *testing.T) {
	e := newTestEnv(t)
	// A window of another launch whose process carries a foreign token.
	e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xc0", StableID: "c0", Class: "decoy", PID: 5001}, Width: 50, Height: 50})
	e.setLaunched(5001, "0123456789abcdef")
	var line, workspace, token string
	e.fake.with(func() {
		e.fake.onLaunch = func(w, k, l string) {
			workspace, token, line = w, k, l
			time.AfterFunc(250*time.Millisecond, func() {
				e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "foot", Title: "it's", PID: 5000,
					Workspace: hypr.Workspace{ID: -98, Name: "name:tests"}}, Width: 320, Height: 200})
			})
		}
	})
	res := e.launch(`{"command":["foot","-T","it's"],"workspace":"tests"}`)
	if res.IsError {
		t.Fatal(text(res))
	}
	if line != `exec 'foot' '-T' 'it'\''s'` || workspace != "tests" || !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(token) {
		t.Errorf("command line %q on %q as %q", line, workspace, token)
	}
	if got := get(t, res, "window.window"); got != "0xe1" {
		t.Errorf("window %v", got)
	}
	if !hasImage(res) || get(t, res, "shot.id") == nil || get(t, res, "wait.ended") != "quiet" {
		t.Errorf("result %s", text(res))
	}
	if args := waitArgsOf(t, e.fake.requestsMatching("j/hyprmasq wait 0xe1")[0]); args["expect"] != "" || args["quiet"] != "300" {
		t.Errorf("settle wait %v", args)
	}
	if !strings.HasPrefix(text(res), `launched 0xe1 foot "it's" · pid 5000`) || get(t, res, "hint") != firstViewHint {
		t.Errorf("text %q", text(res))
	}

	res = e.server.windowsTool(context.Background(), &call{})
	launched := map[string]bool{}
	for _, w := range get(t, res, "windows").([]any) {
		w := w.(map[string]any)
		launched[w["window"].(string)] = w["launched"].(bool)
	}
	if !reflect.DeepEqual(launched, map[string]bool{"0xc0": false, "0xe1": true}) {
		t.Errorf("launched %v", launched)
	}
}

// The window of a child process of the launched one counts, as a browser's that its launcher script starts without exec.
func TestLaunchFindsTheWindowOfAChild(t *testing.T) {
	e := newTestEnv(t)
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			time.AfterFunc(100*time.Millisecond, func() {
				e.setParent(5001, 5000)
				e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe2", StableID: "e2", Class: "brave", PID: 5001,
					Workspace: hypr.Workspace{ID: -98, Name: "name:tests"}}, Width: 320, Height: 200})
			})
		}
	})
	res := e.launch(`{"command":["brave"],"workspace":"tests"}`)
	if res.IsError || get(t, res, "window.window") != "0xe2" || get(t, res, "window.pid") != 5001.0 {
		t.Fatal(text(res))
	}
	res = e.server.windowsTool(context.Background(), &call{})
	if w := get(t, res, "windows").([]any)[0].(map[string]any); w["window"] != "0xe2" || w["launched"] != true {
		t.Errorf("windows %v", w)
	}
}

// A launched window that closed between the plugin's list and the window list may have left its address to another
// window, which is not the launch's.
func TestLaunchIgnoresAWindowAtAReusedAddress(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	var token string
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, k, line string) {
			token = k
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "bb", Class: "other", PID: 7000}, Width: 320, Height: 200})
		}
		e.fake.onPlugin = func(words []string) (string, bool) {
			if words[0] != "launched" || token == "" {
				return "", false
			}
			return jsonReply(map[string]any{"ok": true, "windows": []map[string]string{{"address": "0xe1", "stableId": "aa", "token": token}}}), true
		}
	})
	if code := errorCode(t, e.launch(`{"command":["foot"],"timeout_ms":1000}`)); code != "deadline" {
		t.Errorf("code %q", code)
	}
	res := e.server.windowsTool(context.Background(), &call{})
	if w := get(t, res, "windows").([]any)[0].(map[string]any); w["window"] != "0xe1" || w["launched"] != false {
		t.Errorf("windows %v", w)
	}
}

// A launched tiled window takes space from the windows on its workspace, whose earlier shots are then stale.
func TestLaunchNamesResizedWindows(t *testing.T) {
	e := newTestEnv(t)
	tests := hypr.Workspace{ID: -98, Name: "name:tests"}
	left := e.window("0xa1", "1a", 640, 480, func(w *fakeWindow) { w.Workspace = tests })
	e.window("0xb2", "2b", 640, 480, func(w *fakeWindow) { w.Workspace = tests })
	other := e.window("0xc3", "3c", 640, 480)
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "foot", PID: 5000, Workspace: tests}, Width: 320, Height: 480})
			// Only the size counts: 0xb2 keeps its own, and 0xc3 on another workspace is resized by something else.
			e.fake.with(func() { left.Width, other.Width = 320, 320 })
		}
	})
	res := e.launch(`{"command":["foot"],"workspace":"tests"}`)
	if res.IsError {
		t.Fatal(text(res))
	}
	if hint := get(t, res, "hint"); hint != joinHints("The new window resized the windows on its workspace (0xa1), so their earlier shots are stale: take a new screenshot before clicking in one.", firstViewHint) {
		t.Errorf("hint %v", hint)
	}
}

func TestLaunchTimeout(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	start := time.Now()
	res := e.launch(`{"command":["footclient"],"timeout_ms":1000}`)
	if code := errorCode(t, res); code != "deadline" || !strings.Contains(text(res), "already running") {
		t.Fatalf("code %q: %s", code, text(res))
	}
	// The window's settling and capture add up to 6 seconds to a launch that found its window.
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("took %v", elapsed)
	}
	for _, args := range []string{`{"command":[]}`, `{"command":["a"],"workspace":"x y"}`, `{"command":["a"],"timeout_ms":999}`, `{"cmd":["a"]}`} {
		if code := errorCode(t, e.launch(args)); code != "invalid_arguments" {
			t.Errorf("%s: code %q", args, code)
		}
	}
}

// exit ends the launched process, with the status that the plugin knows, if any.
func (e *testEnv) exit(status *int) {
	e.fake.with(func() {
		e.fake.exited[5000] = true
		if status != nil {
			e.fake.statuses[5000] = *status
		}
	})
}

// A launch whose command has ended opens no window any more, so the call ends long before its timeout, and says what
// the exit status tells. A window can still come from a running instance unless the command failed.
func TestLaunchEndsWithItsCommand(t *testing.T) {
	for _, c := range []struct {
		status        *int
		message, hint string
		lingers       bool
	}{
		{ptr(127), "app exited with status 127 without opening a window", "Hyprland's PATH", false},
		{ptr(1), "app exited with status 1 without opening a window", "in your shell", false},
		{ptr(0), "app exited with status 0 without opening a window", "already running", true},
		{nil, "app exited without opening a window", "already running", true},
	} {
		e := newTestEnv(t)
		e.fake.with(func() { e.fake.onLaunch = func(workspace, token, line string) { e.exit(c.status) } })
		start := time.Now()
		res := e.launch(`{"command":["app"]}`)
		elapsed := time.Since(start)
		if code := errorCode(t, res); code != "exited" || !strings.Contains(text(res), c.message) || !strings.Contains(text(res), c.hint) {
			t.Errorf("code %q: %s", code, text(res))
		}
		if lingered := elapsed >= launchLinger; lingered != c.lingers || elapsed > 10*time.Second {
			t.Errorf("%s: took %v", c.message, elapsed)
		}
	}
}

// A window that opens around the exit of a command that handed over is named, but not as the launch's, and one of
// another launch is not named.
func TestLaunchNamesAPossibleHandover(t *testing.T) {
	for _, before := range []bool{true, false} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 640, 480)
		e.setLaunched(6000, "0123456789abcdef")
		browser := &fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "firefox", Title: "News", PID: 7000}, Width: 320, Height: 200}
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) {
				e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xf1", StableID: "f1", Class: "foot", PID: 6000}, Width: 320, Height: 200})
				if before {
					e.fake.addWindow(browser)
				} else {
					time.AfterFunc(launchLinger/3, func() { e.fake.addWindow(browser) })
				}
				e.exit(ptr(0))
			}
		})
		start := time.Now()
		res := e.launch(`{"command":["firefox","https://example.org"]}`)
		if elapsed := time.Since(start); elapsed >= launchLinger {
			t.Errorf("before the exit %v: waited on after the window opened, for %v", before, elapsed)
		}
		windows, _ := get(t, res, "new_windows").([]any)
		if code := errorCode(t, res); code != "exited" || len(windows) != 1 || windows[0].(map[string]any)["window"] != "0xe1" || windows[0].(map[string]any)["launched"] != false {
			t.Errorf("before the exit %v: code %q, windows %v", before, code, windows)
		}
		if !strings.Contains(text(res), `Opened meanwhile: new window 0xe1 (firefox "News")`) || !strings.Contains(text(res), "may have") || strings.Contains(text(res), "0xf1") {
			t.Errorf("before the exit %v: %s", before, text(res))
		}
	}
}

// A window of another launch that maps between the two requests of a look is not taken for a hand-over.
func TestLaunchLeavesOutAWindowOfAnotherLaunchThatMapsMeanwhile(t *testing.T) {
	e := newTestEnv(t)
	e.setLaunched(6000, "0123456789abcdef")
	var launch string
	mapped := false
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) { launch = token; e.exit(ptr(0)) }
		e.fake.onPlugin = func(words []string) (string, bool) {
			if words[0] != "launched" || mapped || launch == "" {
				return "", false
			}
			mapped = true
			reply := jsonReply(map[string]any{"ok": true, "windows": []any{}, "ended": []any{map[string]any{"token": launch, "status": 0}}})
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xf1", StableID: "f1", Class: "foot", PID: 6000}, Width: 320, Height: 200})
			return reply, true
		}
	})
	if res := e.launch(`{"command":["app"]}`); errorCode(t, res) != "exited" || get(t, res, "new_windows") != nil {
		t.Error(text(res))
	}
}

// Nor is one that closes between the two requests, with which the plugin no longer names it.
func TestLaunchLeavesOutAWindowOfAnotherLaunchThatClosesMeanwhile(t *testing.T) {
	e := newTestEnv(t)
	e.setLaunched(6000, "0123456789abcdef")
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xf1", StableID: "f1", Class: "foot", PID: 6000}, Width: 320, Height: 200})
			e.exit(ptr(0))
		}
		e.fake.onPlugin = func(words []string) (string, bool) {
			if words[0] == "launched" {
				e.fake.with(func() {
					e.fake.windows = slices.DeleteFunc(e.fake.windows, func(w *fakeWindow) bool { return w.Address == "0xf1" })
				})
			}
			return "", false
		}
	})
	if res := e.launch(`{"command":["app"]}`); errorCode(t, res) != "exited" || get(t, res, "new_windows") != nil {
		t.Error(text(res))
	}
}

// launchedWindow is a window of the launched process.
func launchedWindow(address, title string, splash bool) *fakeWindow {
	return &fakeWindow{Window: hypr.Window{Address: address, StableID: address[2:], Class: "app", Title: title, PID: 5000}, Width: 320, Height: 200, Splash: splash}
}

// closesWhileSettling ends the wait on the window with its closing, and calls then.
func closesWhileSettling(e *testEnv, address string, then func()) func(*fakeWindow, map[string]string, <-chan struct{}) string {
	return func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
		if w.Address != address {
			return ""
		}
		e.fake.removeWindow(address)
		then()
		return jsonReply(map[string]any{"ok": true, "ended": "window_closed", "commits": 0, "redrawObserved": false, "commitsSince": 0, "quietMs": 0, "elapsedMs": 600})
	}
}

// LibreOffice's splash screen has the X11 type of one, and can stay open beside the app's window. Inkscape's is a Wayland
// window like any other that closes before the document's opens.
func TestLaunchReturnsTheWindowAfterASplashScreen(t *testing.T) {
	for _, typed := range []bool{true, false} {
		e := newTestEnv(t)
		document := func() { e.fake.addWindow(launchedWindow("0xe2", "Document", false)) }
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) {
				e.fake.addWindow(launchedWindow("0xe1", "Splash", typed))
				if typed {
					time.AfterFunc(300*time.Millisecond, document)
				}
			}
			e.fake.onWait = closesWhileSettling(e, "0xe1", func() { time.AfterFunc(300*time.Millisecond, document) })
		})
		res := e.launch(`{"command":["app"]}`)
		if res.IsError || get(t, res, "window.window") != "0xe2" {
			t.Errorf("typed %v: %s", typed, text(res))
			continue
		}
		if windows := get(t, res, "new_windows").([]any); len(windows) != 0 || strings.Contains(text(res), "0xe1") || strings.Contains(text(res), "splash") {
			t.Errorf("typed %v: the splash screen is reported: %s", typed, text(res))
		}
	}
}

// The splash screen and the app's window may both be there at the first look, in either order.
func TestLaunchLeavesOutASplashScreenThatOpensWithTheWindow(t *testing.T) {
	for _, first := range []bool{true, false} {
		e := newTestEnv(t)
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) {
				windows := []*fakeWindow{launchedWindow("0xe1", "Splash", true), launchedWindow("0xe2", "Document", false)}
				if !first {
					slices.Reverse(windows)
				}
				e.fake.addWindow(windows[0])
				e.fake.addWindow(windows[1])
			}
		})
		res := e.launch(`{"command":["app"]}`)
		if res.IsError || get(t, res, "window.window") != "0xe2" || len(get(t, res, "new_windows").([]any)) != 0 {
			t.Errorf("splash first %v: %s", first, text(res))
		}
	}
}

// The timeout may end a request to the plugin instead of the wait between two.
func TestLaunchReturnsALoneSplashScreenWhenTheTimeoutEndsARequest(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	var looks atomic.Int32
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) { e.fake.addWindow(launchedWindow("0xe1", "Panel", true)) }
		e.fake.onPlugin = func(words []string) (string, bool) {
			if words[0] == "launched" && looks.Add(1) == 2 {
				time.Sleep(1200 * time.Millisecond)
			}
			return "", false
		}
	})
	if res := e.launch(`{"command":["app"],"timeout_ms":1000}`); res.IsError || get(t, res, "window.window") != "0xe1" {
		t.Error(text(res))
	}
}

// A command may show its splash screen before it hands over to a running instance, whose window is then named, also when
// the command exits right before the wait for the next window ends.
func TestLaunchThatHandsOverAfterItsSplashScreen(t *testing.T) {
	for _, after := range []time.Duration{0, launchNext - launchLinger/4} {
		if after > 0 {
			slow(t)
		}
		e := newTestEnv(t)
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) {
				e.fake.addWindow(launchedWindow("0xe1", "Splash", true))
				time.AfterFunc(300*time.Millisecond, func() {
					if after == 0 {
						e.exit(ptr(0))
					}
					e.fake.removeWindow("0xe1")
					time.AfterFunc(after, func() {
						e.exit(ptr(0))
						time.AfterFunc(launchLinger/2, func() {
							e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xf1", StableID: "f1", Class: "app", Title: "Running", PID: 7000}, Width: 320, Height: 200})
						})
					})
				})
			}
		})
		res := e.launch(`{"command":["app"]}`)
		windows, _ := get(t, res, "new_windows").([]any)
		if code := errorCode(t, res); code != "window_gone" || len(windows) != 1 || windows[0].(map[string]any)["window"] != "0xf1" || !strings.Contains(text(res), "Opened meanwhile") {
			t.Errorf("exit %v after the splash screen: code %q: %s", after, code, text(res))
		}
	}
}

// An app may have nothing but a window with the type of a splash screen, as Qt's frameless SplashScreen windows.
func TestLaunchReturnsALoneSplashScreen(t *testing.T) {
	slow(t)
	for _, c := range []struct {
		args string
		at   time.Duration
	}{
		{`{"command":["app"]}`, launchSplash},
		{`{"command":["app"],"timeout_ms":1000}`, time.Second},
	} {
		e := newTestEnv(t)
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) { e.fake.addWindow(launchedWindow("0xe1", "Panel", true)) }
		})
		start := time.Now()
		res := e.launch(c.args)
		if elapsed := time.Since(start); elapsed < c.at || elapsed > c.at+3*time.Second {
			t.Errorf("%s: took %v", c.args, elapsed)
		}
		if res.IsError || get(t, res, "window.window") != "0xe1" || !hasImage(res) || !strings.Contains(text(res), "calls this window a splash screen") {
			t.Errorf("%s: %s", c.args, text(res))
		}
	}
}

// A launch whose window closed for good ends at once with its command, and long before its timeout while the command
// goes on. Either way it says that there was a window.
func TestLaunchWhoseWindowClosesForGood(t *testing.T) {
	slow(t)
	for _, c := range []struct {
		typed, exits bool
		message      string
	}{
		{false, true, "window 0xe1 of app closed right after it appeared, and the command exited with status 3"},
		{true, true, "window 0xe1 of app closed right after it appeared, and the command exited with status 3"},
		{false, false, "window 0xe1 of app closed right after it appeared, and no other opened within"},
	} {
		e := newTestEnv(t)
		gone := func() {
			if c.exits {
				e.exit(ptr(3))
			}
		}
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) {
				e.fake.addWindow(launchedWindow("0xe1", "Splash", c.typed))
				if c.typed {
					time.AfterFunc(300*time.Millisecond, func() { gone(); e.fake.removeWindow("0xe1") })
				}
			}
			e.fake.onWait = closesWhileSettling(e, "0xe1", gone)
		})
		start := time.Now()
		res := e.launch(`{"command":["app"]}`)
		elapsed := time.Since(start)
		if code := errorCode(t, res); code != "window_gone" || !strings.Contains(text(res), c.message) {
			t.Errorf("%+v: code %q: %s", c, code, text(res))
		}
		if c.exits && elapsed > launchNext/2 || !c.exits && (elapsed < launchNext || elapsed > launchNext+3*time.Second) {
			t.Errorf("%+v: took %v", c, elapsed)
		}
	}
}

// Without Hyprland's events, a window that maps right before the linger ends is still named.
func TestLaunchLooksOnceMoreAsTheLingerEnds(t *testing.T) {
	e := newTestEnv(t)
	e.fake.events.Close()
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			e.exit(ptr(0))
			time.AfterFunc(launchLinger-20*time.Millisecond, func() {
				e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "firefox", PID: 7000}, Width: 320, Height: 200})
			})
		}
	})
	if res := e.launch(`{"command":["firefox"]}`); errorCode(t, res) != "exited" || !strings.Contains(text(res), "0xe1") {
		t.Error(text(res))
	}
}

// A window that maps right before the launch ends comes in the same reply as the end, and is the launch's.
func TestLaunchTakesAWindowFromBeforeTheEnd(t *testing.T) {
	e := newTestEnv(t)
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "foot", PID: 5000}, Width: 320, Height: 200})
			e.exit(ptr(1))
		}
	})
	if res := e.launch(`{"command":["foot"]}`); res.IsError || get(t, res, "window.window") != "0xe1" {
		t.Error(text(res))
	}
}

// A plugin from before the ended launches says nothing about them, so the launch waits for its timeout.
func TestLaunchWithAnOlderPluginWaits(t *testing.T) {
	slow(t)
	e := newTestEnv(t)
	e.fake.with(func() {
		e.fake.onPlugin = func(words []string) (string, bool) {
			return jsonReply(map[string]any{"ok": true, "windows": []any{}}), words[0] == "launched"
		}
		e.fake.onLaunch = func(workspace, token, line string) { e.exit(ptr(1)) }
	})
	if code := errorCode(t, e.launch(`{"command":["app"],"timeout_ms":1000}`)); code != "deadline" {
		t.Errorf("code %q", code)
	}
}

// The server forgets the token of a launch once its process has exited and none of its windows is left, and the token
// of a launch that the plugin refused at once.
func TestLaunchTokensEndWithTheLaunch(t *testing.T) {
	e := newTestEnv(t)
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "foot", PID: 5000}, Width: 320, Height: 200})
		}
	})
	if res := e.launch(`{"command":["foot"]}`); res.IsError {
		t.Fatal(text(res))
	}
	tokens := func() int {
		e.server.launchedWindows(context.Background())
		e.server.mu.Lock()
		defer e.server.mu.Unlock()
		return len(e.server.tokens)
	}
	// The process may open more windows while it runs, and its window keeps the token after it exited.
	e.fake.removeWindow("0xe1")
	if n := tokens(); n != 1 {
		t.Errorf("tokens while the process runs: %d", n)
	}
	e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe2", StableID: "e2", Class: "foot", PID: 5000}, Width: 320, Height: 200})
	e.fake.with(func() { e.fake.exited[5000] = true })
	if n := tokens(); n != 1 {
		t.Errorf("tokens while a window is left: %d", n)
	}
	e.fake.removeWindow("0xe2")
	if n := tokens(); n != 0 {
		t.Errorf("tokens after the launch ended: %d", n)
	}

	e.fake.with(func() {
		e.fake.onPlugin = func(words []string) (string, bool) {
			if words[0] == "launch" {
				return pluginError("invalid_arguments", "no"), true
			}
			return "", false
		}
	})
	if code := errorCode(t, e.launch(`{"command":["foot"]}`)); code != "invalid_arguments" {
		t.Errorf("code %q", code)
	}
	// Nor does a request that never reached Hyprland: the socket is gone after the window list that comes before it.
	gone := e.fake.socket + ".gone"
	e.fake.with(func() {
		e.fake.onPlugin = nil
		e.fake.onClients = func() { os.Rename(e.fake.socket, gone) }
	})
	if res := e.launch(`{"command":["foot"]}`); !res.IsError {
		t.Errorf("launched without Hyprland: %s", text(res))
	}
	os.Rename(gone, e.fake.socket)
	e.server.mu.Lock()
	defer e.server.mu.Unlock()
	if len(e.server.tokens) != 0 {
		t.Errorf("tokens after launches that started nothing: %v", e.server.tokens)
	}
}

// A launched window that does not settle in time is still drawing, or, when input from elsewhere kept it from counting
// as quiet, drew nothing.
func TestLaunchedWindowThatDoesNotSettle(t *testing.T) {
	for _, c := range []struct {
		redrawn, resizing bool
		summary, text     string
	}{
		{true, false, "busy", "still drawing after 5000 ms"},
		{false, false, "no_change", "not settled after 5000 ms, no redraw"},
		// It never drew at the size it was given.
		{false, true, "resizing", "still resizing after 5000 ms"},
	} {
		e := newTestEnv(t)
		e.fake.with(func() {
			e.fake.onLaunch = func(workspace, token, line string) {
				e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "foot", PID: 5000}, Width: 320, Height: 200, Resizing: c.resizing})
			}
			e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
				return jsonReply(map[string]any{"ok": true, "ended": "timeout", "commits": 0, "redrawObserved": c.redrawn, "commitsSince": 0, "quietMs": 0, "elapsedMs": 5000, "resizing": c.resizing})
			}
		})
		res := e.launch(`{"command":["foot"]}`)
		if res.IsError || get(t, res, "wait.summary") != c.summary || (get(t, res, "wait.resizing") == true) != c.resizing || !strings.Contains(text(res), " · "+c.text+" · shot ") {
			t.Errorf("redrawn %v: %s, %v", c.redrawn, text(res), get(t, res, "wait"))
		}
		// Only a shot that shows an older frame comes with a hint, which says so.
		id, _ := get(t, res, "shot.id").(string)
		want := ""
		if c.resizing {
			want = resizingHint(&shotOut{ID: id, Resizing: true})
		}
		if hint, _ := get(t, res, "hint").(string); (get(t, res, "shot.resizing") == true) != c.resizing || hint != want {
			t.Errorf("resizing %v: %s", c.resizing, text(res))
		}
	}
}

func TestLaunchCancelledWhileSettling(t *testing.T) {
	e := newTestEnv(t)
	e.fake.with(func() {
		e.fake.onLaunch = func(workspace, token, line string) {
			e.fake.addWindow(&fakeWindow{Window: hypr.Window{Address: "0xe1", StableID: "e1", Class: "foot", PID: 5000}, Width: 320, Height: 200})
		}
		e.fake.onWait = blockingWait(make(chan struct{}))
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		e.waitFor(func() bool { return e.fake.requestsMatching("j/hyprmasq wait") != nil })
		cancel()
	}()
	res := e.server.launchTool(ctx, &call{args: json.RawMessage(`{"command":["foot"]}`)})
	if code := errorCode(t, res); code != "cancelled" || !strings.Contains(text(res), "0xe1") {
		t.Errorf("code %q: %s", code, text(res))
	}
	if got := e.fake.requestsMatching("j/hyprmasq screenshot"); got != nil {
		t.Errorf("captured after the cancellation: %q", got)
	}
}

func TestLaunchRejectsOverlongCommands(t *testing.T) {
	e := newTestEnv(t)
	args, _ := json.Marshal(map[string]any{"command": []string{"sh", "-c", strings.Repeat("x", hypr.MaxRequest)}})
	res := e.server.launchTool(context.Background(), &call{args: args})
	if code := errorCode(t, res); code != "invalid_arguments" || !strings.Contains(text(res), "too long") {
		t.Errorf("code %q: %s", code, text(res))
	}
	if got := e.fake.requestsMatching("j/hyprmasq launch"); got != nil {
		t.Errorf("sent %d launch requests", len(got))
	}
}
