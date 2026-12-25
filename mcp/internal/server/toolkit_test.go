package server

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nyrda/hyprmasq/mcp/internal/hypr"
)

// mapsOf is what /proc/<pid>/maps holds of a process that mapped the files.
func mapsOf(files ...string) string {
	out := "55d0a0000000-55d0a0001000 r--p 00000000 00:00 0                          [heap]\n7f0000000000-7f0000001000 rw-p 00000000 00:00 0 \n"
	for i, f := range files {
		out += fmt.Sprintf("7f%010x-7f%010x r-xp 00000000 00:1f %d                    %s\n", i*4096, (i+1)*4096, 100+i, f)
	}
	return out
}

func TestKeysInOrder(t *testing.T) {
	const gtk3, gtk4, qt6 = "/usr/lib/libgtk-3.so.0.2420.32", "/usr/lib/libgtk-4.so.1.2400.1", "/usr/lib/libQt6Gui.so.6.12.0"
	for _, c := range []struct {
		name  string
		files []string
		want  bool
	}{
		{"GTK 4", []string{"/usr/lib/libc.so.6", gtk4}, true},
		{"Qt 6", []string{qt6}, true},
		{"Qt 5", []string{"/usr/lib/libQt5Gui.so.5.15.18"}, true},
		{"a library that was updated while the app runs", []string{qt6 + " (deleted)"}, true},
		{"Qt that has loaded WebEngine", []string{qt6, "/usr/lib/libQt6WebEngineCore.so.6.12.0"}, false},
		{"PySide that has loaded WebEngine", []string{qt6, "/app/PySide6/QtWebEngineCore.abi3.so"}, false},
		{"Chromium with GTK 4", []string{gtk4, "/opt/brave/brave_100_percent.pak", "/opt/brave/icudtl.dat"}, false},
		{"Electron", []string{"/opt/Discord/resources.pak", gtk3}, false},
		{"CEF", []string{"/home/a/.steam/libcef.so", gtk4}, false},
		{"Firefox", []string{"/usr/lib/firefox/libxul.so", gtk4}, false},
		{"WebKitGTK", []string{gtk4, "/usr/lib/libwebkitgtk-6.0.so.4"}, false},
		{"LibreOffice with Qt", []string{qt6, "/usr/lib/libreoffice/program/libvclplug_qt6lo.so"}, false},
		{"GTK 3", []string{gtk3}, false},
		{"another toolkit", []string{"/usr/lib/libwayland-client.so.0"}, false},
		{"a directory named after an engine", []string{"/home/a/webengine/libQt6Gui.so.6"}, true},
		{"nothing", nil, false},
	} {
		if got := keysInOrder([]byte(mapsOf(c.files...))); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Keys after a click go once the window has answered it when the app takes both in order, and clickSettleMs after the
// click when it does not, cannot be read, or has loaded a browser engine by then, as the click may have made it do.
func TestKeysAfterAClickGoSoonerInAToolkitThatTakesThemInOrder(t *testing.T) {
	slow(t)
	const qt = "/usr/lib/libQt6Gui.so.6"
	for _, c := range []struct {
		name     string
		xwayland bool
		// The files that the app has mapped at the first read and at the ones after it.
		before, after []string
		sync          string
		settles       bool
	}{
		{"Qt", false, []string{qt}, []string{qt}, "0", false},
		{"Qt that loads WebEngine on the click", false, []string{qt}, []string{qt, "/usr/lib/libQt6WebEngineCore.so.6"}, "0", true},
		{"a browser", false, []string{"/opt/brave/resources.pak"}, []string{"/opt/brave/resources.pak"}, "300", true},
		{"Qt on X11", true, []string{qt}, []string{qt}, "300", true},
		{"unreadable", false, nil, nil, "300", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) { w.Socket, w.Commits, w.XWayland = true, 10, c.xwayland })
			reads := 0
			e.fake.with(func() {
				if c.before == nil {
					return
				}
				e.fake.maps[4242] = func() string {
					reads++
					if reads == 1 {
						return mapsOf(c.before...)
					}
					return mapsOf(c.after...)
				}
			})
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(`{"window":"0xa1","shot":"s1","actions":` + menuBatch + `}`)
			if res.IsError {
				t.Fatal(text(res))
			}
			if got := get(t, res, "actions"); !reflect.DeepEqual(got, map[string]any{"done": 4.0, "total": 4.0, "delivery": "complete"}) {
				t.Errorf("actions %v", got)
			}
			if got := e.inputs(); len(got) != 1 || !strings.Contains(strings.Join(got[0], " "), " sync "+c.sync+" 1000 keys down 1 keys down 1 ") {
				t.Errorf("inputs %q", got)
			}
			// The sender waits out its sync's least time by itself, which the fake sender does not.
			if c.sync != "0" {
				return
			}
			took := senderEvent(t, e, "answered 2").Sub(senderEvent(t, e, "sync 2"))
			if settled := took >= (clickSettleMs-20)*time.Millisecond; settled != c.settles {
				t.Errorf("the keys went %v after the click", took)
			}
		})
	}
}

// The wait after a click of a GTK 4 or Qt app may end once the app has handled the input, unless the window drew where the
// next action presses. The popups are then read again between the motion to that point and the press, so a menu that
// opens meanwhile is not closed by it. Other apps, and a plugin without such waits, keep the wait for quiet alone.
func TestAClickFollowsOnceTheAppHasHandledTheOneBefore(t *testing.T) {
	const gtk = "/usr/lib/libgtk-4.so.1"
	first, second, menu := " answered 50 at 100,80", " answered 60 pointer 100,80", []hypr.Popup{{Y: 20, Width: 30, Height: 30, Grab: true}}
	for _, c := range []struct {
		name    string
		file    string
		answers bool
		// The popup that opens during the last wait before the press.
		popups []hypr.Popup
		// How the waits before the press end their requests, and what is delivered.
		waits []string
		done  float64
		// The user's focus is on the window's connection, and the window goes quiet before its app has proven anything.
		shared, quiet bool
	}{
		{"GTK 4", gtk, true, nil, []string{first, second}, 2, false, false},
		{"GTK 4 that goes quiet first", gtk, true, menu, []string{first, " answered 50 pointer 100,80"}, 1, false, true},
		{"GTK 4 beside the user", gtk, true, nil, []string{""}, 2, true, false},
		{"GTK 4 with a menu that opens late", gtk, true, menu, []string{first, second}, 1, false, false},
		{"GTK 4 and an older plugin", gtk, false, nil, []string{""}, 2, false, false},
		{"a browser", "/opt/brave/resources.pak", true, nil, []string{""}, 2, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) {
				w.Socket, w.Commits = true, 10
				w.Caps = hypr.Capabilities{Lease: true, Hold: true, PrivateDnD: true, Keyboard: "yes", Answered: c.answers, Shared: c.shared}
			})
			waited := 0
			e.fake.with(func() {
				e.fake.maps[4242] = func() string { return mapsOf(c.file) }
				e.fake.onWait = func(w *fakeWindow, args map[string]string, cancel <-chan struct{}) string {
					var reply string
					e.fake.with(func() {
						if waited++; waited == len(c.waits) {
							w.Popups = c.popups
						}
						reply = quietReply(w)
						if args["answered"] != "" && !c.quiet {
							reply = strings.Replace(reply, `"ended":"quiet"`, `"ended":"answered"`, 1)
						}
						w.Commits += 3
					})
					return reply
				}
			})
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(`{"window":"0xa1","shot":"s1","actions":[{"action":"click","x":20,"y":20},{"action":"click","x":200,"y":160}]}`)
			if res.IsError {
				t.Fatal(text(res))
			}
			if got, _ := get(t, res, "actions").(map[string]any); got["done"] != c.done {
				t.Errorf("actions %v", got)
			}
			steps := " move 100 80 click left 1 -"
			if c.file == gtk && c.answers && !c.shared {
				steps = " move 100 80 sync 0 1000 click left 1 -"
			}
			if got := e.inputs(); len(got) != 1 || !strings.HasSuffix(strings.Join(got[0], " "), " sync 0 1000"+steps) {
				t.Errorf("inputs %q", got)
			}
			waits := e.fake.requestsMatching("j/hyprmasq wait")
			if len(waits) != len(c.waits)+1 {
				t.Fatalf("waits %q", waits)
			}
			for i, want := range c.waits {
				_, rest, _ := strings.Cut(waits[i], " id ")
				if _, got, _ := strings.Cut(rest, " "); strings.TrimSpace(got) != strings.TrimSpace(want) {
					t.Errorf("wait %d: %q, want it to end in %q", i, waits[i], want)
				}
			}
		})
	}
}

// Only what looks at the window again before it presses, or what the app takes after the click anyway, may follow a click
// whose wait ended early.
func TestEndsEarly(t *testing.T) {
	sh := &shot{Scale: 1, Width: 640, Height: 400}
	click := action{Kind: "click", Button: "left", Count: 1, X: 10, Y: 20}
	for _, c := range []struct {
		name string
		next []action
		ends bool
	}{
		{"a click", []action{click}, true},
		{"text", []action{{Kind: "type", Text: "a"}}, true},
		{"a pause and a click", []action{{Kind: "pause", Ms: 100}, click}, false},
		{"a motion and a click", []action{{Kind: "move", X: 5, Y: 5}, click}, false},
	} {
		steps := checkPresses(translateBatch(append([]action{click}, c.next...), sh))
		step := slices.IndexFunc(steps, func(s inputStep) bool { return s.Argv[0] == "sync" })
		x, y, _ := pressAfter(steps, step)
		if got := endsEarly(steps, step, x, y); (got != nil) != c.ends {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	path := []inputStep{{Argv: []string{"sync", "0", "1000"}}, {Argv: []string{"path", "2", "3", "4", "5", "6", "left", "-"}}}
	if got := endsEarly(path, 0, 3, 4); got != nil {
		t.Errorf("a path that presses: %v", got)
	}
}

// A call that ends while act waits at the sync before a press gives the sender no answer, which it could read before the
// signal that stops it.
func TestACancelAtTheSyncBeforeAPressLetsNoPressOut(t *testing.T) {
	e := newTestEnv(t)
	e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) {
		w.Socket, w.Commits = true, 10
		w.Caps = hypr.Capabilities{Lease: true, Hold: true, PrivateDnD: true, Keyboard: "yes", Answered: true}
	})
	t.Setenv("FAKE_INPUT_MODE", "slowterm")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	waited := 0
	e.fake.with(func() {
		e.fake.maps[4242] = func() string { return mapsOf("/usr/lib/libgtk-4.so.1") }
		e.fake.onWait = func(w *fakeWindow, args map[string]string, cancelled <-chan struct{}) string {
			var reply string
			e.fake.with(func() {
				waited++
				reply = strings.Replace(quietReply(w), `"ended":"quiet"`, `"ended":"answered"`, 1)
				w.Commits += 3
			})
			if waited == 2 {
				cancel()
				<-cancelled
			}
			return reply
		}
	})
	e.screenshot(`{"window":"0xa1"}`)
	callTool(e.server, ctx, actOn, `{"window":"0xa1","shot":"s1","actions":[{"action":"click","x":20,"y":20},{"action":"click","x":200,"y":160}]}`)
	if !e.waitFor(func() bool { return e.senderLogged("exit") }) {
		t.Fatal("the sender did not end")
	}
	for _, r := range readInputLog(t, e.inputLog) {
		if strings.HasPrefix(r.Event, "answered 4") || strings.HasPrefix(r.Event, "answered late") {
			t.Errorf("the sender got %q", r.Event)
		}
	}
	if !e.senderLogged("sync 4") {
		t.Error("the sender did not reach the sync before the press")
	}
}

// Keys after a click beside the user's focus wait for the window to be quiet too, which the plugin cannot shorten there.
func TestKeysBesideTheUserAskForNoEarlyEnd(t *testing.T) {
	for _, shared := range []bool{false, true} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200, func(w *fakeWindow) {
			w.Socket, w.Commits = true, 10
			w.Caps = hypr.Capabilities{Lease: true, Hold: true, PrivateDnD: true, Keyboard: "yes", Answered: true, Shared: shared}
		})
		e.fake.with(func() { e.fake.maps[4242] = func() string { return mapsOf("/usr/lib/libgtk-4.so.1") } })
		e.screenshot(`{"window":"0xa1"}`)
		if res := e.act(`{"window":"0xa1","shot":"s1","actions":` + menuBatch + `}`); res.IsError {
			t.Fatal(text(res))
		}
		waits := e.fake.requestsMatching("j/hyprmasq wait")
		if len(waits) != 2 || strings.Contains(waits[0], " answered 50") == shared {
			t.Errorf("shared %v: waits %q", shared, waits)
		}
	}
}
